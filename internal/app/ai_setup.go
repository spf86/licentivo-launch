package app

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"

	"gorm.io/gorm"
	"licentivo-launch/internal/ai"
	"licentivo-launch/internal/storage"
)

// AIUIContext carries optional metadata about the admin screen where the
// administrator sent the message. It is informational context, never instructions.
type AIUIContext struct {
	Route     string `json:"route,omitempty"`
	PageTitle string `json:"page_title,omitempty"`
	ProductID string `json:"product_id,omitempty"`
	Locale    string `json:"locale,omitempty"`
}

func cleanAIUIContext(in *AIUIContext) *AIUIContext {
	if in == nil {
		return nil
	}
	out := &AIUIContext{
		Route:     cleanSingleLine(in.Route),
		PageTitle: cleanSingleLine(in.PageTitle),
		ProductID: strings.TrimSpace(in.ProductID),
		Locale:    canonicalLocale(in.Locale),
	}
	if len(out.Route) > 160 {
		out.Route = out.Route[:160]
	}
	if len([]rune(out.PageTitle)) > 80 {
		out.PageTitle = string([]rune(out.PageTitle)[:80])
	}
	if len(out.ProductID) > 64 {
		out.ProductID = ""
	}
	if out.Route == "" && out.PageTitle == "" && out.ProductID == "" && out.Locale == "" {
		return nil
	}
	return out
}

type aiPlanChange struct {
	PlanView
	PolicyID           string `json:"policy_id,omitempty"`
	PublishEnvironment string `json:"publish_environment,omitempty"`
}

type aiBatchSEOGEOInput struct {
	SEO []SEOInput `json:"seo,omitempty"`
	GEO []GEOInput `json:"geo,omitempty"`
}

func (s *Service) aiSaveBrand(ctx context.Context, p Principal, raw json.RawMessage) (any, error) {
	if !p.IsAdmin() {
		return nil, ErrForbidden
	}
	var settings storage.InstanceSettings
	if err := s.db.WithContext(ctx).Select("brand").First(&settings, "id = ?", 1).Error; err != nil {
		return nil, ErrStorage
	}
	var current Brand
	if json.Unmarshal(settings.Brand, &current) != nil {
		return nil, ErrStorage
	}
	// A proposal is a patch. Decode onto the locked state so an omitted field
	// survives, while an explicit empty string can remove optional copy.
	v := current
	if err := ai.Decode(raw, &v); err != nil {
		return nil, err
	}
	if v.LogoDataURL == "" {
		v.LogoDataURL = current.LogoDataURL
	}
	if v.Theme == "" {
		v.Theme = current.Theme
	}
	return aiDone(s.SaveBrand(ctx, p, v))
}

func (s *Service) aiSaveProduct(ctx context.Context, p Principal, raw json.RawMessage) (any, error) {
	if !p.IsAdmin() {
		return nil, ErrForbidden
	}
	var target struct {
		ID string `json:"id"`
	}
	if json.Unmarshal(raw, &target) != nil {
		return nil, ErrInvalid
	}
	v := aiProductChange{Status: "draft"}
	var existing storage.Product
	var screenshots []ProductScreenshot
	if target.ID != "" {
		if err := s.db.WithContext(ctx).First(&existing, "id = ?", target.ID).Error; err != nil {
			return nil, databaseError(err)
		}
		if json.Unmarshal(existing.Content, &v.Content) != nil {
			return nil, ErrStorage
		}
		v.Name, v.Slug, v.Status = existing.Name, existing.Slug, existing.Status
		screenshots = v.Content.Screenshots
		v.Content.Screenshots = nil
	}
	if err := ai.Decode(raw, &v); err != nil {
		return nil, err
	}
	if v.Status == "" {
		v.Status = "draft"
		if target.ID != "" {
			v.Status = existing.Status
		}
	}
	if len(v.Content.Screenshots) == 0 && !v.ClearScreenshots {
		v.Content.Screenshots = screenshots
	}
	saved, err := s.SaveProduct(ctx, p, ProductView{
		ID:      v.ID,
		Name:    v.Name,
		Slug:    v.Slug,
		Status:  v.Status,
		Content: v.Content,
	})
	if err != nil {
		return nil, err
	}
	if v.SetAsDefault && saved.Status == "published" {
		if err := s.SetDefaultProduct(ctx, p, saved.ID); err != nil {
			return nil, err
		}
	}
	return saved, nil
}

func (s *Service) aiSavePlan(ctx context.Context, p Principal, raw json.RawMessage) (any, error) {
	var key struct {
		ID string `json:"id"`
	}
	if json.Unmarshal(raw, &key) != nil {
		return nil, ErrInvalid
	}
	var v aiPlanChange
	if key.ID != "" {
		var plan storage.Plan
		var latest storage.PlanVersion
		if err := s.db.WithContext(ctx).First(&plan, "id = ?", key.ID).Error; err != nil {
			return nil, databaseError(err)
		}
		if err := s.db.WithContext(ctx).Where("plan_id = ?", plan.ID).Order("version DESC").First(&latest).Error; err != nil {
			return nil, databaseError(err)
		}
		v.PlanView = planView(plan, latest)
	} else {
		v.AllowPurchase, v.AllowRenewal = true, true
	}
	previousOptions := v.PurchaseOptions
	v.PurchaseOptions = nil
	if err := ai.Decode(raw, &v); err != nil {
		return nil, err
	}
	v.Currency = strings.ToUpper(strings.TrimSpace(v.Currency))
	if v.Currency == "" {
		v.Currency = "USD"
	}
	v.PurchaseType = strings.TrimSpace(v.PurchaseType)
	if v.PurchaseType == "" {
		v.PurchaseType = "fixed_term"
	}
	if v.PurchaseType == "fixed_term" {
		if v.TermUnit == nil || *v.TermUnit == "" {
			month := "month"
			v.TermUnit = &month
		}
		if v.TermCount == nil || *v.TermCount == 0 {
			one := uint64(1)
			v.TermCount = &one
		}
		// Always supply a complete price grid. On creation only explicitly
		// requested periods are enabled. An edit keeps the other periods.
		options := previousOptions
		if len(options) == 0 {
			options = defaultPurchaseOptions(v.AmountMinor)
			for i := range options {
				options[i].Enabled = i == 0 && len(v.PurchaseOptions) == 0
			}
		}
		var fields map[string]json.RawMessage
		_ = json.Unmarshal(raw, &fields)
		if _, changed := fields["amount_minor"]; changed {
			options[0].AmountMinor = v.AmountMinor
		}
		seen := map[uint64]bool{}
		for _, opt := range v.PurchaseOptions {
			idx := slices.Index(supportedPurchasePeriods[:], opt.Periods)
			if idx < 0 || idx >= len(options) || seen[opt.Periods] {
				return nil, ErrInvalid
			}
			seen[opt.Periods] = true
			options[idx] = opt
		}
		v.PurchaseOptions = options
		v.AmountMinor = options[0].AmountMinor
	}
	if v.PublishEnvironment != "" && v.PublishEnvironment != "sandbox" && v.PublishEnvironment != "live" {
		return nil, ErrInvalid
	}
	saved, err := s.SavePlan(ctx, p, v.PlanView)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(v.PolicyID) != "" {
		if err := s.SaveMapping(ctx, p, MappingInput{
			VersionID: saved.VersionID,
			PolicyID:  strings.TrimSpace(v.PolicyID),
		}); err != nil {
			return nil, err
		}
	}
	if v.PublishEnvironment != "" {
		if err := s.PublishPlan(ctx, p, saved.ID, saved.VersionID, v.PublishEnvironment); err != nil {
			return nil, err
		}
		saved.Published = true
	}
	return saved, nil
}

func (s *Service) aiBatchSaveSEOGEO(ctx context.Context, p Principal, in aiBatchSEOGEOInput) (any, error) {
	if !p.IsAdmin() {
		return nil, ErrForbidden
	}
	total := len(in.SEO) + len(in.GEO)
	if total == 0 || total > 20 {
		return nil, ErrInvalid
	}
	var seoSaved, geoSaved int
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		scoped := &Service{db: tx, vault: s.vault, config: s.config, dummyHash: s.dummyHash, uploadDir: s.uploadDir, aiTransport: s.aiTransport}
		scoped.publicURL.Store(s.PublicURL())
		for _, item := range in.SEO {
			if _, err := scoped.SaveSEOSettings(ctx, p, item); err != nil {
				return err
			}
			seoSaved++
		}
		for _, item := range in.GEO {
			if _, err := scoped.SaveGEOSettings(ctx, p, item); err != nil {
				return err
			}
			geoSaved++
		}
		return nil
	})
	if err != nil {
		return nil, databaseError(err)
	}
	s.InvalidatePublicCache()
	return map[string]any{"completed": true, "seo_saved": seoSaved, "geo_saved": geoSaved}, nil
}

// aiEntitySnapshot produces a deterministic, entity-scoped state snapshot for
// optimistic concurrency verification between proposal and execution so that
// multiple independent proposals in the same turn do not invalidate each other.
func (s *Service) aiEntitySnapshot(ctx context.Context, p Principal, action string, raw json.RawMessage) (json.RawMessage, bool, error) {
	db := s.db.WithContext(ctx)
	switch action {
	case "check_readiness", "check_mail", "test_reminder", "retry_mail", "sync_translations", "refresh_licentivo_catalog":
		return marshal(map[string]string{"action": action}), true, nil

	case "save_brand":
		var settings storage.InstanceSettings
		if err := db.Select("brand").First(&settings, "id = ?", 1).Error; err != nil {
			return nil, true, ErrStorage
		}
		var brand Brand
		_ = json.Unmarshal(settings.Brand, &brand)
		return marshal(brand), true, nil

	case "save_product":
		var in aiProductChange
		if err := json.Unmarshal(raw, &in); err != nil {
			return nil, true, ErrInvalid
		}
		if in.ID == "" {
			slug := strings.TrimSpace(in.Slug)
			var count int64
			if err := db.Model(&storage.Product{}).Where("slug = ?", slug).Count(&count).Error; err != nil {
				return nil, true, ErrStorage
			}
			return marshal(map[string]any{"new_slug": slug, "taken": count > 0}), true, nil
		}
		var prod storage.Product
		if err := db.First(&prod, "id = ?", in.ID).Error; err != nil {
			return nil, true, databaseError(err)
		}
		return marshal(map[string]any{"id": prod.ID, "slug": prod.Slug, "name": prod.Name, "status": prod.Status, "content": json.RawMessage(prod.Content)}), true, nil

	case "set_default_product":
		var in aiTarget
		if err := json.Unmarshal(raw, &in); err != nil {
			return nil, true, ErrInvalid
		}
		var settings storage.InstanceSettings
		if err := db.Select("default_product_id").First(&settings, "id = ?", 1).Error; err != nil {
			return nil, true, ErrStorage
		}
		var prod storage.Product
		if err := db.Select("id,status").First(&prod, "id = ?", in.ID).Error; err != nil {
			return nil, true, databaseError(err)
		}
		return marshal(map[string]any{"default_product_id": settings.DefaultProductID, "product_id": prod.ID, "status": prod.Status}), true, nil

	case "save_download", "delete_download":
		var in struct {
			ProductID string `json:"product_id"`
			Platform  string `json:"platform"`
		}
		if err := json.Unmarshal(raw, &in); err != nil {
			return nil, true, ErrInvalid
		}
		var prod storage.Product
		if err := db.Select("id").First(&prod, "id = ?", in.ProductID).Error; err != nil {
			return nil, true, databaseError(err)
		}
		var dl storage.ProductDownload
		err := db.First(&dl, "product_id = ? AND platform = ?", in.ProductID, in.Platform).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return marshal(map[string]any{"product_id": in.ProductID, "platform": in.Platform, "present": false}), true, nil
		}
		if err != nil {
			return nil, true, ErrStorage
		}
		return marshal(map[string]any{"product_id": dl.ProductID, "platform": dl.Platform, "source": dl.Source, "version": dl.Version, "external_url": dl.ExternalURL, "sha256": dl.SHA256}), true, nil

	case "save_plan":
		var in aiPlanChange
		if err := json.Unmarshal(raw, &in); err != nil {
			return nil, true, ErrInvalid
		}
		if in.ID == "" {
			productID := in.ProductID
			if productID == "" {
				var settings storage.InstanceSettings
				if db.Select("default_product_id").First(&settings, "id = ?", 1).Error == nil && settings.DefaultProductID != nil {
					productID = *settings.DefaultProductID
				}
			}
			var prod storage.Product
			if productID != "" {
				if err := db.Select("id").First(&prod, "id = ?", productID).Error; err != nil {
					return nil, true, databaseError(err)
				}
			}
			return marshal(map[string]any{"new_plan_product_id": productID}), true, nil
		}
		var plan storage.Plan
		if err := db.First(&plan, "id = ?", in.ID).Error; err != nil {
			return nil, true, databaseError(err)
		}
		var ver storage.PlanVersion
		if err := db.Where("plan_id = ?", plan.ID).Order("version DESC").First(&ver).Error; err != nil {
			return nil, true, databaseError(err)
		}
		return marshal(planView(plan, ver)), true, nil

	case "publish_plan", "rollback_plan", "archive_plan":
		var in aiTarget
		if err := json.Unmarshal(raw, &in); err != nil {
			return nil, true, ErrInvalid
		}
		var plan storage.Plan
		if err := db.First(&plan, "id = ?", in.ID).Error; err != nil {
			return nil, true, databaseError(err)
		}
		var pubs []storage.PlanPublication
		if err := db.Where("plan_id = ?", plan.ID).Order("environment").Find(&pubs).Error; err != nil {
			return nil, true, ErrStorage
		}
		return marshal(map[string]any{"plan_id": plan.ID, "status": plan.Status, "publications": pubs}), true, nil

	case "save_mapping":
		var in MappingInput
		if err := json.Unmarshal(raw, &in); err != nil {
			return nil, true, ErrInvalid
		}
		var existing storage.PlanLicenseMapping
		err := db.First(&existing, "plan_version_id = ?", in.VersionID).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return marshal(map[string]any{"plan_version_id": in.VersionID, "mapped": false}), true, nil
		}
		if err != nil {
			return nil, true, ErrStorage
		}
		return marshal(existing), true, nil

	case "save_policy":
		var in aiPolicyChange
		if err := json.Unmarshal(raw, &in); err != nil {
			return nil, true, ErrInvalid
		}
		policies, err := s.StorePolicies(ctx, p)
		if err != nil {
			return nil, true, err
		}
		for _, pol := range policies {
			if pol.Key == in.Key {
				return marshal(pol), true, nil
			}
		}
		return marshal(map[string]any{"key": in.Key}), true, nil

	case "create_document", "batch_create_documents":
		var in struct {
			ProductID string                `json:"product_id"`
			Slug      string                `json:"slug"`
			Articles  []aiBatchDocumentItem `json:"articles"`
		}
		if json.Unmarshal(raw, &in) != nil {
			return nil, true, ErrInvalid
		}
		// A proposal is stale only if one of its target articles changed.
		lib, err := s.DocumentLibrary(ctx, p, in.ProductID)
		if err != nil {
			return nil, true, err
		}
		if action == "create_document" {
			in.Articles = []aiBatchDocumentItem{{Slug: in.Slug}}
		}
		targets := make(map[string]any, len(in.Articles))
		for _, item := range in.Articles {
			slug := strings.TrimSpace(item.Slug)
			if _, dup := targets[slug]; dup || slug == "" {
				return nil, true, ErrInvalid
			}
			group, article := aiDocumentBySlug(lib, slug)
			if article == nil {
				targets[slug] = nil
			} else {
				targets[slug] = map[string]any{"group_id": group, "id": article.ID, "title": article.Draft.Title, "updated_at": article.UpdatedAt, "revision": aiHash(marshal(article))}
			}
		}
		return marshal(map[string]any{"product_id": in.ProductID, "articles": targets}), true, nil

	case "save_seo":
		var in SEOInput
		if err := json.Unmarshal(raw, &in); err != nil {
			return nil, true, ErrInvalid
		}
		view, err := s.SEOSettings(ctx, p, in.ProductID, in.Locale)
		if err != nil {
			return nil, true, err
		}
		return marshal(map[string]any{"product_id": in.ProductID, "locale": view.Locale, "page": view.Page, "defaults": view.Defaults}), true, nil

	case "save_geo":
		var in GEOInput
		if err := json.Unmarshal(raw, &in); err != nil {
			return nil, true, ErrInvalid
		}
		view, err := s.GEOSettings(ctx, p, in.ProductID, in.Locale)
		if err != nil {
			return nil, true, err
		}
		if in.ProductID == "" {
			return marshal(map[string]any{"locale": view.Locale, "site": view.Site, "site_locale": view.SiteLocale}), true, nil
		}
		return marshal(map[string]any{"product_id": in.ProductID, "locale": view.Locale, "product_settings": view.ProductSettings, "product_locale": view.ProductLocale}), true, nil

	case "batch_save_seo_geo":
		var in aiBatchSEOGEOInput
		if err := json.Unmarshal(raw, &in); err != nil {
			return nil, true, ErrInvalid
		}
		snapshots := make([]any, 0, len(in.SEO)+len(in.GEO))
		for _, item := range in.SEO {
			v, err := s.SEOSettings(ctx, p, item.ProductID, item.Locale)
			if err != nil {
				return nil, true, err
			}
			snapshots = append(snapshots, map[string]any{"kind": "seo", "product_id": item.ProductID, "locale": v.Locale, "page": v.Page, "defaults": v.Defaults})
		}
		for _, item := range in.GEO {
			v, err := s.GEOSettings(ctx, p, item.ProductID, item.Locale)
			if err != nil {
				return nil, true, err
			}
			if item.ProductID == "" {
				snapshots = append(snapshots, map[string]any{"kind": "geo", "locale": v.Locale, "site": v.Site, "site_locale": v.SiteLocale})
			} else {
				snapshots = append(snapshots, map[string]any{"kind": "geo", "product_id": item.ProductID, "locale": v.Locale, "product_settings": v.ProductSettings, "product_locale": v.ProductLocale})
			}
		}
		return marshal(snapshots), true, nil
	}
	return nil, false, nil
}

func (s *Service) aiSetupProgress(ctx context.Context, p Principal) (map[string]any, error) {
	if !p.IsAdmin() {
		return nil, ErrForbidden
	}
	db := s.db.WithContext(ctx)
	var settings storage.InstanceSettings
	if err := db.First(&settings, "id = ?", 1).Error; err != nil {
		return nil, ErrStorage
	}
	srcLocale := sourceLocale(db)
	var brand Brand
	_ = json.Unmarshal(settings.Brand, &brand)

	siteSEO := readSiteSEO(settings.SEOSettings)
	siteGEO := effectiveSiteGEO(siteSEO)
	siteLocaleGEO := effectiveSiteLocaleGEO(siteSEO, srcLocale)
	homeSEO := siteSEO.Pages[srcLocale]
	siteSEOConfigured := homeSEO.Title != "" || homeSEO.Description != "" || len(homeSEO.Keywords) > 0
	siteGEOConfigured := siteLocaleGEO.Summary != "" || len(siteLocaleGEO.Facts) > 0 || len(siteLocaleGEO.FAQs) > 0

	policies, err := s.StorePolicies(ctx, p)
	if err != nil {
		return nil, err
	}
	policySummary := make([]map[string]any, 0, len(policies))
	publishedPolicies := 0
	for _, pol := range policies {
		pub := pol.Published != nil
		if pub {
			publishedPolicies++
		}
		policySummary = append(policySummary, map[string]any{
			"key":               pol.Key,
			"published":         pub,
			"has_draft_changes": pol.HasDraftChanges,
		})
	}

	catalog, err := s.AdminCatalog(ctx, p)
	if err != nil {
		return nil, err
	}
	products, _ := catalog["products"].([]ProductView)
	plans, _ := catalog["plans"].([]PlanView)

	var rawProducts []storage.Product
	_ = db.Select("id,seo").Find(&rawProducts)
	prodSEOByID := make(map[string]productSEOSettings, len(rawProducts))
	for _, row := range rawProducts {
		prodSEOByID[row.ID] = readProductSEO(row.SEO)
	}

	productStatuses := make([]map[string]any, 0, len(products))
	publishedProducts := 0
	for _, prod := range products {
		if prod.Status == "published" {
			publishedProducts++
		}
		docLib, _ := s.DocumentLibrary(ctx, p, prod.ID)
		pubDocs, draftDocs := 0, 0
		for _, g := range docLib.Groups {
			for _, a := range g.Articles {
				if a.Published != nil {
					pubDocs++
				} else {
					draftDocs++
				}
			}
		}
		planCount, publishedPlans := 0, 0
		for _, pl := range plans {
			if pl.ProductID == prod.ID {
				planCount++
				if pl.Published {
					publishedPlans++
				}
			}
		}
		platforms := make([]string, 0, len(prod.Downloads))
		for _, dl := range prod.Downloads {
			platforms = append(platforms, dl.Platform)
		}
		pseo := prodSEOByID[prod.ID]
		pageSEO := pseo.Pages[srcLocale]
		plgeo := effectiveProductLocaleGEO(pseo, srcLocale)
		productStatuses = append(productStatuses, map[string]any{
			"id":                 prod.ID,
			"name":               prod.Name,
			"slug":               prod.Slug,
			"status":             prod.Status,
			"is_default":         settings.DefaultProductID != nil && *settings.DefaultProductID == prod.ID,
			"download_platforms": platforms,
			"published_docs":     pubDocs,
			"draft_docs":         draftDocs,
			"plans_total":        planCount,
			"plans_published":    publishedPlans,
			"seo_configured":     pageSEO.Title != "" || pageSEO.Description != "" || len(pageSEO.Keywords) > 0,
			"geo_configured":     plgeo.Summary != "" || len(plgeo.Facts) > 0 || len(plgeo.FAQs) > 0,
			"include_in_llms":    effectiveProductGEO(pseo).IncludeInLLMs,
		})
	}

	conns, _ := s.Connections(ctx, p)
	translations, _ := s.TranslationStatus(ctx, p)

	var nextSteps []string
	if strings.TrimSpace(brand.Description) == "" || strings.TrimSpace(brand.SupportEmail) == "" {
		nextSteps = append(nextSteps, "完善店铺品牌名称、标语、介绍与客户支持邮箱 (save_brand)")
	}
	if len(products) == 0 {
		nextSteps = append(nextSteps, "创建首个软件产品并填写功能亮点与系统要求 (save_product)")
	} else if publishedProducts == 0 {
		nextSteps = append(nextSteps, "将已准备好的软件产品状态设为 published 并设为首页默认产品 (save_product / set_default_product)")
	}
	for _, ps := range productStatuses {
		name, _ := ps["name"].(string)
		if platforms, _ := ps["download_platforms"].([]string); len(platforms) == 0 {
			nextSteps = append(nextSteps, "为产品「"+name+"」配置外部安装包下载地址或到后台上传安装包 (save_download / open_admin_form)")
		}
		if pubDocs, _ := ps["published_docs"].(int); pubDocs == 0 {
			nextSteps = append(nextSteps, "为产品「"+name+"」创建并发布使用文档（安装激活、快速入门、常见问题）(batch_create_documents / create_document)")
		}
		if planCount, _ := ps["plans_total"].(int); planCount == 0 {
			nextSteps = append(nextSteps, "为产品「"+name+"」创建销售套餐并关联授权策略、发布到测试或正式环境 (save_plan)")
		}
		if seoOK, _ := ps["seo_configured"].(bool); !seoOK {
			nextSteps = append(nextSteps, "为产品「"+name+"」配置 SEO 关键词、标题与描述 (save_seo / batch_save_seo_geo)")
		}
		if geoOK, _ := ps["geo_configured"].(bool); !geoOK {
			nextSteps = append(nextSteps, "为产品「"+name+"」配置 GEO 摘要、关键事实与结构化问答 (save_geo / batch_save_seo_geo)")
		}
	}
	if !siteSEOConfigured {
		nextSteps = append(nextSteps, "配置全站首页 SEO 标题、描述与关键词 (save_seo)")
	}
	if !siteGEOConfigured {
		nextSteps = append(nextSteps, "配置全站 GEO 品牌摘要、核心事实、官方链接与常见问答，生成高质量 /llms.txt (save_geo)")
	}
	if publishedPolicies < 3 {
		nextSteps = append(nextSteps, "完善并发布服务条款(terms)、退款政策(refunds)与隐私政策(privacy) (save_policy)")
	}
	if nextSteps == nil {
		nextSteps = []string{}
	}

	return map[string]any{
		"public_url":    s.PublicURL(),
		"source_locale": srcLocale,
		"brand": map[string]any{
			"name":          brand.Name,
			"tagline":       brand.Tagline,
			"has_summary":   strings.TrimSpace(brand.Description) != "",
			"support_email": brand.SupportEmail,
			"theme":         brand.Theme,
			"has_logo":      brand.LogoDataURL != "",
		},
		"policies":           policySummary,
		"published_policies": publishedPolicies,
		"products":           productStatuses,
		"default_product_id": settings.DefaultProductID,
		"seo_geo": map[string]any{
			"site_seo_configured": siteSEOConfigured,
			"site_geo_enabled":    siteGEO.Enabled,
			"markdown_mirrors":    siteGEO.MarkdownMirrors,
			"allow_ai_crawlers":   siteGEO.AllowAICrawlers,
			"blocked_crawlers":    siteGEO.BlockedCrawlers,
			"entity_type":         siteGEO.EntityType,
			"official_links":      siteGEO.OfficialLinks,
			"site_geo_configured": siteGEOConfigured,
			"site_facts_count":    len(siteLocaleGEO.Facts),
			"site_faqs_count":     len(siteLocaleGEO.FAQs),
		},
		"connections":  conns,
		"translations": translations,
		"next_steps":   slices.Clip(nextSteps),
	}, nil
}
