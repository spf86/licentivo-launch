package app

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"unicode/utf8"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"licentivo-launch/internal/storage"
)

// KnownAICrawlers lists mainstream generative AI search & answer crawlers that
// administrators can allow or block via GEO settings and /robots.txt.
var KnownAICrawlers = []string{
	"GPTBot",
	"OAI-SearchBot",
	"ChatGPT-User",
	"ClaudeBot",
	"PerplexityBot",
	"Google-Extended",
	"Applebot-Extended",
	"CCBot",
	"Bytespider",
}

var allowedEntityTypes = []string{"Organization", "SoftwareCompany"}
var allowedApplicationCategories = []string{
	"SoftwareApplication",
	"DeveloperApplication",
	"BusinessApplication",
	"DesignApplication",
	"MultimediaApplication",
	"UtilitiesApplication",
	"SecurityApplication",
	"EducationalApplication",
}

type GEOFAQ struct {
	Question string `json:"question"`
	Answer   string `json:"answer"`
}

type SiteGEOSettings struct {
	Enabled         bool     `json:"enabled"`
	AllowAICrawlers bool     `json:"allow_ai_crawlers"`
	BlockedCrawlers []string `json:"blocked_crawlers"`
	MarkdownMirrors bool     `json:"markdown_mirrors"`
	EntityType      string   `json:"entity_type"`
	OfficialLinks   []string `json:"official_links"`
}

type SiteLocaleGEO struct {
	Summary string   `json:"summary"`
	Facts   []string `json:"facts"`
	FAQs    []GEOFAQ `json:"faqs"`
}

type ProductGEOSettings struct {
	IncludeInLLMs       bool   `json:"include_in_llms"`
	ApplicationCategory string `json:"application_category"`
}

type ProductLocaleGEO struct {
	Summary        string   `json:"summary"`
	TargetAudience string   `json:"target_audience"`
	Facts          []string `json:"facts"`
	FAQs           []GEOFAQ `json:"faqs"`
}

type GEOInput struct {
	ProductID     string              `json:"product_id,omitempty"`
	Locale        string              `json:"locale"`
	Site          *SiteGEOSettings    `json:"site,omitempty"`
	SiteLocale    *SiteLocaleGEO      `json:"site_locale,omitempty"`
	Product       *ProductGEOSettings `json:"product,omitempty"`
	ProductLocale *ProductLocaleGEO   `json:"product_locale,omitempty"`
}

type GEOCoverage struct {
	ExcludedReason string `json:"excluded_reason,omitempty"`
	ID             string `json:"id"`
	Name           string `json:"name"`
	Slug           string `json:"slug"`
	Configured     bool   `json:"configured"`
	IncludeInLLMs  bool   `json:"include_in_llms"`
}

type GEOEditorView struct {
	ExcludedReason  string             `json:"excluded_reason,omitempty"`
	PublicURL       string             `json:"public_url"`
	Locale          string             `json:"locale"`
	SourceLocale    string             `json:"source_locale"`
	Locales         []LocaleOption     `json:"locales"`
	KnownCrawlers   []string           `json:"known_crawlers"`
	Site            SiteGEOSettings    `json:"site"`
	SiteLocale      SiteLocaleGEO      `json:"site_locale"`
	ProductSettings ProductGEOSettings `json:"product_settings"`
	ProductLocale   ProductLocaleGEO   `json:"product_locale"`
	Product         *ProductView       `json:"product,omitempty"`
	Brand           Brand              `json:"brand"`
	Products        []GEOCoverage      `json:"products"`
	LLMsPreview     string             `json:"llms_preview"`
}

func defaultSiteGEO() SiteGEOSettings {
	return SiteGEOSettings{
		Enabled:         true,
		AllowAICrawlers: true,
		BlockedCrawlers: []string{},
		MarkdownMirrors: true,
		EntityType:      "Organization",
		OfficialLinks:   []string{},
	}
}

func defaultProductGEO() ProductGEOSettings {
	return ProductGEOSettings{
		IncludeInLLMs:       true,
		ApplicationCategory: "SoftwareApplication",
	}
}

func effectiveSiteGEO(v siteSEOSettings) SiteGEOSettings {
	if v.GEO == nil {
		return defaultSiteGEO()
	}
	out := *v.GEO
	if !slices.Contains(allowedEntityTypes, out.EntityType) {
		out.EntityType = "Organization"
	}
	if out.BlockedCrawlers == nil {
		out.BlockedCrawlers = []string{}
	}
	if out.OfficialLinks == nil {
		out.OfficialLinks = []string{}
	}
	return out
}

func effectiveSiteLocaleGEO(v siteSEOSettings, locale string) SiteLocaleGEO {
	out := v.LocaleGEO[locale]
	if out.Facts == nil {
		out.Facts = []string{}
	}
	if out.FAQs == nil {
		out.FAQs = []GEOFAQ{}
	}
	return out
}

func effectiveProductGEO(v productSEOSettings) ProductGEOSettings {
	if v.GEO == nil {
		return defaultProductGEO()
	}
	out := *v.GEO
	if !slices.Contains(allowedApplicationCategories, out.ApplicationCategory) {
		out.ApplicationCategory = "SoftwareApplication"
	}
	return out
}

func effectiveProductLocaleGEO(v productSEOSettings, locale string) ProductLocaleGEO {
	out := v.LocaleGEO[locale]
	if out.Facts == nil {
		out.Facts = []string{}
	}
	if out.FAQs == nil {
		out.FAQs = []GEOFAQ{}
	}
	return out
}

func cleanGEOLines(values []string, maxItems, maxRunes int) ([]string, error) {
	if len(values) > maxItems {
		return nil, ErrInvalid
	}
	out := make([]string, 0, len(values))
	seen := map[string]bool{}
	for _, raw := range values {
		line := strings.TrimSpace(raw)
		if line == "" {
			continue
		}
		if !utf8.ValidString(line) || utf8.RuneCountInString(line) > maxRunes || strings.ContainsAny(line, "\r\n\x00") {
			return nil, ErrInvalid
		}
		key := strings.ToLower(line)
		if !seen[key] {
			seen[key] = true
			out = append(out, line)
		}
	}
	return out, nil
}

func cleanGEOFAQs(items []GEOFAQ) ([]GEOFAQ, error) {
	if len(items) > 12 {
		return nil, ErrInvalid
	}
	out := make([]GEOFAQ, 0, len(items))
	for _, item := range items {
		q := strings.TrimSpace(item.Question)
		a := strings.TrimSpace(item.Answer)
		if q == "" && a == "" {
			continue
		}
		if q == "" || a == "" || !utf8.ValidString(q+a) || utf8.RuneCountInString(q) > 240 || utf8.RuneCountInString(a) > 1200 || strings.ContainsAny(q, "\r\n\x00") || strings.ContainsRune(a, '\x00') {
			return nil, ErrInvalid
		}
		out = append(out, GEOFAQ{Question: q, Answer: a})
	}
	return out, nil
}

func normalizeSiteGEO(in SiteGEOSettings) (SiteGEOSettings, error) {
	in.EntityType = strings.TrimSpace(in.EntityType)
	if in.EntityType == "" {
		in.EntityType = "Organization"
	}
	if !slices.Contains(allowedEntityTypes, in.EntityType) {
		return in, ErrInvalid
	}
	blocked := make([]string, 0, len(in.BlockedCrawlers))
	seenBots := map[string]bool{}
	for _, bot := range in.BlockedCrawlers {
		bot = strings.TrimSpace(bot)
		if bot == "" {
			continue
		}
		if !slices.Contains(KnownAICrawlers, bot) {
			return in, ErrInvalid
		}
		if !seenBots[bot] {
			seenBots[bot] = true
			blocked = append(blocked, bot)
		}
	}
	in.BlockedCrawlers = blocked
	if len(in.OfficialLinks) > 10 {
		return in, ErrInvalid
	}
	links := make([]string, 0, len(in.OfficialLinks))
	seenLinks := map[string]bool{}
	for _, raw := range in.OfficialLinks {
		link := strings.TrimSpace(raw)
		if link == "" {
			continue
		}
		u, err := url.Parse(link)
		if err != nil || len(link) > 1024 || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || strings.ContainsAny(link, "\r\n\x00") {
			return in, ErrInvalid
		}
		if !seenLinks[link] {
			seenLinks[link] = true
			links = append(links, link)
		}
	}
	in.OfficialLinks = links
	return in, nil
}

func normalizeSiteLocaleGEO(in SiteLocaleGEO) (SiteLocaleGEO, error) {
	in.Summary = strings.TrimSpace(in.Summary)
	if !utf8.ValidString(in.Summary) || utf8.RuneCountInString(in.Summary) > 600 || strings.ContainsRune(in.Summary, '\x00') {
		return in, ErrInvalid
	}
	var err error
	if in.Facts, err = cleanGEOLines(in.Facts, 15, 240); err != nil {
		return in, err
	}
	if in.FAQs, err = cleanGEOFAQs(in.FAQs); err != nil {
		return in, err
	}
	return in, nil
}

func normalizeProductGEO(in ProductGEOSettings) (ProductGEOSettings, error) {
	in.ApplicationCategory = strings.TrimSpace(in.ApplicationCategory)
	if in.ApplicationCategory == "" {
		in.ApplicationCategory = "SoftwareApplication"
	}
	if !slices.Contains(allowedApplicationCategories, in.ApplicationCategory) {
		return in, ErrInvalid
	}
	return in, nil
}

func normalizeProductLocaleGEO(in ProductLocaleGEO) (ProductLocaleGEO, error) {
	in.Summary = strings.TrimSpace(in.Summary)
	in.TargetAudience = strings.TrimSpace(in.TargetAudience)
	if !utf8.ValidString(in.Summary+in.TargetAudience) || utf8.RuneCountInString(in.Summary) > 600 || utf8.RuneCountInString(in.TargetAudience) > 240 || strings.ContainsAny(in.TargetAudience, "\r\n\x00") || strings.ContainsRune(in.Summary, '\x00') {
		return in, ErrInvalid
	}
	var err error
	if in.Facts, err = cleanGEOLines(in.Facts, 15, 240); err != nil {
		return in, err
	}
	if in.FAQs, err = cleanGEOFAQs(in.FAQs); err != nil {
		return in, err
	}
	return in, nil
}

func (s *Service) GEOSettings(ctx context.Context, p Principal, productID, locale string) (GEOEditorView, error) {
	var out GEOEditorView
	if !p.CanManage() || (productID == "" && !p.IsAdmin()) {
		return out, ErrForbidden
	}
	var settings storage.InstanceSettings
	if s.db.WithContext(ctx).First(&settings, "id = ?", 1).Error != nil {
		return out, ErrStorage
	}
	out.SourceLocale = sourceLocale(s.db.WithContext(ctx))
	if locale == "" {
		locale = out.SourceLocale
	}
	if canonicalLocale(locale) == "" {
		return out, ErrInvalid
	}
	out.Locale = canonicalLocale(locale)
	out.Locales = supportedLocales()
	out.KnownCrawlers = append([]string{}, KnownAICrawlers...)
	out.PublicURL = s.PublicURL()
	siteSEO := readSiteSEO(settings.SEOSettings)
	out.Site = effectiveSiteGEO(siteSEO)
	out.SiteLocale = effectiveSiteLocaleGEO(siteSEO, out.Locale)
	out.ProductSettings = defaultProductGEO()
	out.ProductLocale = ProductLocaleGEO{Facts: []string{}, FAQs: []GEOFAQ{}}
	out.Products = []GEOCoverage{}
	_ = json.Unmarshal(settings.Brand, &out.Brand)
	if out.Locale != out.SourceLocale {
		if translated, ok := s.localizedPayload(ctx, "brand", "1", out.Locale, brandTranslationPayload(out.Brand)); ok {
			out.Brand.Name, out.Brand.Tagline, out.Brand.Description = translated.Name, translated.Tagline, translated.Description
		}
	}
	if productID != "" {
		var product storage.Product
		if err := s.db.WithContext(ctx).First(&product, "id = ?", productID).Error; err != nil {
			return out, databaseError(err)
		}
		var content ProductContent
		_ = json.Unmarshal(product.Content, &content)
		out.Product = &ProductView{ID: product.ID, Name: product.Name, Slug: product.Slug, Status: product.Status, Content: content}
		if translated, ok := s.localizedProductView(ctx, *out.Product, out.Locale, out.SourceLocale); ok {
			out.Product = &translated
		}
		prodSEO := readProductSEO(product.SEO)
		out.ProductSettings = effectiveProductGEO(prodSEO)
		out.ProductLocale = effectiveProductLocaleGEO(prodSEO, out.Locale)
	} else {
		var products []storage.Product
		if s.db.WithContext(ctx).Select("id,name,slug,seo").Where("status = 'published'").Order("created_at,id").Find(&products).Error != nil {
			return out, ErrStorage
		}
		for _, row := range products {
			prodSEO := readProductSEO(row.SEO)
			pGeo := effectiveProductGEO(prodSEO)
			lGeo := effectiveProductLocaleGEO(prodSEO, out.Locale)
			configured := lGeo.Summary != "" || len(lGeo.Facts) > 0 || len(lGeo.FAQs) > 0
			out.Products = append(out.Products, GEOCoverage{
				ID:            row.ID,
				Name:          row.Name,
				Slug:          row.Slug,
				Configured:    configured,
				IncludeInLLMs: pGeo.IncludeInLLMs,
			})
		}
	}
	excluded := make(map[string]string)
	if out.Site.Enabled {
		preview, err := s.buildLLMsIndex(ctx, out.Locale, false, excluded)
		if err != nil {
			return out, err
		}
		out.LLMsPreview = preview
	}
	if !out.Site.Enabled {
		out.ExcludedReason = "disabled"
	} else if out.Product != nil && out.Product.Status != "published" {
		out.ExcludedReason = "unpublished"
	} else {
		out.ExcludedReason = excluded[productID]
	}
	for i, product := range out.Products {
		out.Products[i].ExcludedReason = excluded[product.ID]
		if !out.Site.Enabled {
			out.Products[i].ExcludedReason = "disabled"
		}
	}
	return out, nil
}

func (s *Service) SaveGEOSettings(ctx context.Context, p Principal, in GEOInput) (GEOEditorView, error) {
	if !p.CanManage() || (in.ProductID == "" && !p.IsAdmin()) || (in.Site != nil && !p.IsAdmin()) || (in.SiteLocale != nil && !p.IsAdmin()) {
		return GEOEditorView{}, ErrForbidden
	}
	if in.Locale == "" {
		in.Locale = sourceLocale(s.db.WithContext(ctx))
	}
	if canonicalLocale(in.Locale) == "" {
		return GEOEditorView{}, ErrInvalid
	}
	in.Locale = canonicalLocale(in.Locale)

	var normSite *SiteGEOSettings
	var normSiteLocale *SiteLocaleGEO
	var normProd *ProductGEOSettings
	var normProdLocale *ProductLocaleGEO

	if in.ProductID == "" {
		if in.Product != nil || in.ProductLocale != nil {
			return GEOEditorView{}, ErrInvalid
		}
		if in.Site != nil {
			v, err := normalizeSiteGEO(*in.Site)
			if err != nil {
				return GEOEditorView{}, err
			}
			normSite = &v
		}
		if in.SiteLocale != nil {
			v, err := normalizeSiteLocaleGEO(*in.SiteLocale)
			if err != nil {
				return GEOEditorView{}, err
			}
			normSiteLocale = &v
		}
	} else {
		if in.Site != nil || in.SiteLocale != nil {
			return GEOEditorView{}, ErrInvalid
		}
		if in.Product != nil {
			v, err := normalizeProductGEO(*in.Product)
			if err != nil {
				return GEOEditorView{}, err
			}
			normProd = &v
		}
		if in.ProductLocale != nil {
			v, err := normalizeProductLocaleGEO(*in.ProductLocale)
			if err != nil {
				return GEOEditorView{}, err
			}
			normProdLocale = &v
		}
	}

	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if in.ProductID == "" {
			var settings storage.InstanceSettings
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&settings, "id = ?", 1).Error; err != nil {
				return err
			}
			v := readSiteSEO(settings.SEOSettings)
			if normSite != nil {
				v.GEO = normSite
			} else if v.GEO == nil {
				def := defaultSiteGEO()
				v.GEO = &def
			}
			if normSiteLocale != nil {
				if v.LocaleGEO == nil {
					v.LocaleGEO = map[string]SiteLocaleGEO{}
				}
				v.LocaleGEO[in.Locale] = *normSiteLocale
			}
			if err := tx.Model(&settings).Update("seo_settings", marshal(v)).Error; err != nil {
				return err
			}
		} else {
			var product storage.Product
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&product, "id = ?", in.ProductID).Error; err != nil {
				return err
			}
			v := readProductSEO(product.SEO)
			if normProd != nil {
				v.GEO = normProd
			} else if v.GEO == nil {
				def := defaultProductGEO()
				v.GEO = &def
			}
			if normProdLocale != nil {
				if v.LocaleGEO == nil {
					v.LocaleGEO = map[string]ProductLocaleGEO{}
				}
				v.LocaleGEO[in.Locale] = *normProdLocale
			}
			if err := tx.Model(&product).Update("seo", marshal(v)).Error; err != nil {
				return err
			}
		}
		return audit(tx, p.User.ID, "geo.save", "public_page", in.ProductID, in.Locale)
	})
	if err != nil {
		return GEOEditorView{}, databaseError(err)
	}
	s.InvalidatePublicCache()
	return s.GEOSettings(ctx, p, in.ProductID, in.Locale)
}

func (s *Service) PublicGEOEnabled(ctx context.Context) bool {
	var settings storage.InstanceSettings
	if s.db.WithContext(ctx).Select("installation_completed_at,seo_settings").First(&settings, "id = ?", 1).Error != nil || settings.InstallationCompletedAt == nil {
		return false
	}
	return effectiveSiteGEO(readSiteSEO(settings.SEOSettings)).Enabled
}

func (s *Service) RobotsTXT(ctx context.Context) string {
	var b strings.Builder
	b.WriteString("User-agent: *\nDisallow: /api/\nDisallow: /admin\nDisallow: /account\nDisallow: /setup\nDisallow: /paddle-checkout\n")
	var settings storage.InstanceSettings
	if s.db.WithContext(ctx).Select("installation_completed_at,seo_settings").First(&settings, "id = ?", 1).Error == nil && settings.InstallationCompletedAt != nil {
		geo := effectiveSiteGEO(readSiteSEO(settings.SEOSettings))
		if geo.Enabled {
			b.WriteString("Allow: /llms.txt\nAllow: /llms-full.txt\n")
		}
		blocked := geo.BlockedCrawlers
		if !geo.AllowAICrawlers {
			blocked = KnownAICrawlers
		}
		for _, bot := range blocked {
			b.WriteString("\nUser-agent: " + bot + "\nDisallow: /\n")
		}
	}
	if pub := strings.TrimRight(s.PublicURL(), "/"); pub != "" {
		b.WriteString("\nSitemap: " + pub + "/sitemap.xml\n")
	}
	return b.String()
}

func cleanSingleLine(value string) string {
	return strings.Join(strings.Fields(strings.ReplaceAll(strings.ReplaceAll(value, "\r", " "), "\n", " ")), " ")
}

func formatPlanAmount(plan PlanView) string {
	amount := plan.AmountMinor
	periods := uint64(1)
	for _, option := range plan.PurchaseOptions {
		if option.Enabled {
			amount = option.AmountMinor
			periods = option.Periods
			break
		}
	}
	exp := 2
	switch plan.Currency {
	case "JPY", "KRW", "VND", "CLP", "ISK":
		exp = 0
	case "BHD", "JOD", "KWD", "OMR", "TND":
		exp = 3
	}
	div := int64(1)
	for range exp {
		div *= 10
	}
	price := fmt.Sprintf("%s %d", plan.Currency, amount/div)
	if exp > 0 {
		price += fmt.Sprintf(".%0*d", exp, amount%div)
	}
	if plan.PurchaseType == "perpetual" {
		return price + " (perpetual)"
	}
	if plan.TermUnit != nil && plan.TermCount != nil {
		return fmt.Sprintf("%s / %d %s", price, periods*uint64(*plan.TermCount), *plan.TermUnit)
	}
	return price
}

func (s *Service) PublicLLMsTXT(ctx context.Context, full bool) (string, error) {
	var settings storage.InstanceSettings
	if s.db.WithContext(ctx).First(&settings, "id = ?", 1).Error != nil || settings.InstallationCompletedAt == nil {
		return "", ErrNotFound
	}
	siteSEO := readSiteSEO(settings.SEOSettings)
	geo := effectiveSiteGEO(siteSEO)
	if !geo.Enabled {
		return "", ErrNotFound
	}
	return s.buildLLMsIndex(ctx, "", full, nil)
}

func (s *Service) buildLLMsIndex(ctx context.Context, requestedLocale string, full bool, excluded map[string]string) (string, error) {
	var settings storage.InstanceSettings
	if s.db.WithContext(ctx).First(&settings, "id = ?", 1).Error != nil {
		return "", ErrStorage
	}
	srcLocale := sourceLocale(s.db.WithContext(ctx))
	locale := srcLocale
	if requestedLocale != "" && canonicalLocale(requestedLocale) != "" {
		locale = canonicalLocale(requestedLocale)
	}
	base, err := s.Site(ctx, "live", "", locale)
	if err != nil {
		return "", err
	}
	siteSEO := readSiteSEO(settings.SEOSettings)
	geo := effectiveSiteGEO(siteSEO)
	localeGEO := effectiveSiteLocaleGEO(siteSEO, locale)
	if localeGEO.Summary == "" && locale != srcLocale {
		localeGEO = effectiveSiteLocaleGEO(siteSEO, srcLocale)
	}
	pub := strings.TrimRight(s.PublicURL(), "/")
	urlFor := func(path string) string {
		if pub == "" {
			return path
		}
		return pub + path
	}

	var products []storage.Product
	if s.db.WithContext(ctx).Where("status = 'published'").Order("created_at,id").Find(&products).Error != nil {
		return "", ErrStorage
	}
	prodSEOByID := make(map[string]productSEOSettings, len(products))
	for _, row := range products {
		prodSEOByID[row.ID] = readProductSEO(row.SEO)
	}

	var b strings.Builder
	brandName := cleanSingleLine(base.Brand.Name)
	if brandName == "" {
		brandName = "Licentivo Launch Store"
	}
	if full {
		b.WriteString("# " + brandName + " — Full Storefront & Product Reference (llms-full.txt)\n\n")
	} else {
		b.WriteString("# " + brandName + "\n\n")
	}

	summary := cleanSingleLine(localeGEO.Summary)
	if summary == "" {
		summary = cleanSingleLine(base.Brand.Description)
	}
	if summary == "" {
		summary = cleanSingleLine(base.Brand.Tagline)
	}
	if summary != "" {
		b.WriteString("> " + summary + "\n\n")
	}
	// The HTTP ETag is derived from these bytes. A request timestamp would
	// make an unchanged index appear to be new on every revalidation.
	if full {
		b.WriteString("Canonical index: " + urlFor("/llms.txt") + "\n")
		b.WriteString("Sitemap: " + urlFor("/sitemap.xml") + "\n")
	}
	if base.Brand.SupportEmail != "" {
		b.WriteString("Support: " + base.Brand.SupportEmail + "\n")
	}
	b.WriteString("\n")

	if len(localeGEO.Facts) > 0 {
		b.WriteString("## Key facts\n\n")
		for _, fact := range localeGEO.Facts {
			b.WriteString("- " + fact + "\n")
		}
		b.WriteString("\n")
	}

	localePath := PublicLocalePath(locale)
	type indexedProduct struct {
		site SiteView
		pgeo ProductGEOSettings
		lgeo ProductLocaleGEO
	}
	var included []indexedProduct
	for _, p := range base.Products {
		rawSEO := prodSEOByID[p.ID]
		if rawSEO.Pages[locale].NoIndex {
			if excluded != nil {
				excluded[p.ID] = "noindex"
			}
			continue
		}
		pgeo := effectiveProductGEO(rawSEO)
		if !pgeo.IncludeInLLMs {
			if excluded != nil {
				excluded[p.ID] = "excluded"
			}
			continue
		}
		psite, err := s.Site(ctx, "live", p.Slug, locale)
		if err != nil {
			return "", err
		}
		if psite.Product == nil || (!psite.TranslationReady && locale != srcLocale) {
			if excluded != nil {
				excluded[p.ID] = "untranslated"
			}
			continue
		}
		lgeo := effectiveProductLocaleGEO(rawSEO, locale)
		if lgeo.Summary == "" && len(lgeo.Facts) == 0 && len(lgeo.FAQs) == 0 && locale != srcLocale {
			lgeo = effectiveProductLocaleGEO(rawSEO, srcLocale)
		}
		included = append(included, indexedProduct{site: psite, pgeo: pgeo, lgeo: lgeo})
	}

	if len(included) > 0 {
		b.WriteString("## Products and pricing\n\n")
		for _, item := range included {
			prod := item.site.Product
			prodLink := "/" + localePath + "/products/" + url.PathEscape(prod.Slug)
			if geo.MarkdownMirrors && !full {
				prodLink += ".md"
			}
			desc := cleanSingleLine(item.lgeo.Summary)
			if desc == "" {
				desc = cleanSingleLine(prod.Content.Summary)
			}
			if !full {
				b.WriteString("- [" + cleanSingleLine(prod.Name) + "](" + urlFor(prodLink) + ")")
				if desc != "" {
					b.WriteString(": " + desc)
				}
				b.WriteString("\n")
				if item.lgeo.TargetAudience != "" {
					b.WriteString("  - Audience: " + item.lgeo.TargetAudience + "\n")
				}
				for _, plan := range item.site.Plans {
					if plan.AllowPurchase && !plan.PreviewOnly {
						b.WriteString("  - Plan " + cleanSingleLine(plan.Name) + ": " + formatPlanAmount(plan) + "\n")
					}
				}
				continue
			}
			b.WriteString("### " + cleanSingleLine(prod.Name) + "\n\n")
			b.WriteString("- Page: " + urlFor("/"+localePath+"/products/"+url.PathEscape(prod.Slug)) + "\n")
			b.WriteString("- Category: " + item.pgeo.ApplicationCategory + "\n")
			if item.lgeo.TargetAudience != "" {
				b.WriteString("- Target audience: " + item.lgeo.TargetAudience + "\n")
			}
			if desc != "" {
				b.WriteString("- Summary: " + desc + "\n")
			}
			if len(prod.Downloads) > 0 {
				platforms := make([]string, 0, len(prod.Downloads))
				for _, dl := range prod.Downloads {
					label := dl.Platform
					if dl.Version != "" {
						label += " (" + dl.Version + ")"
					}
					platforms = append(platforms, label)
				}
				b.WriteString("- Platforms: " + strings.Join(platforms, ", ") + "\n")
			}
			b.WriteString("\n")
			if prod.Content.Description != "" {
				b.WriteString(strings.TrimSpace(prod.Content.Description) + "\n\n")
			}
			if len(prod.Content.Features) > 0 {
				b.WriteString("#### Features\n\n")
				for _, f := range prod.Content.Features {
					b.WriteString("- " + f + "\n")
				}
				b.WriteString("\n")
			}
			if len(item.lgeo.Facts) > 0 {
				b.WriteString("#### Key product facts\n\n")
				for _, f := range item.lgeo.Facts {
					b.WriteString("- " + f + "\n")
				}
				b.WriteString("\n")
			}
			if len(item.site.Plans) > 0 {
				b.WriteString("#### Plans\n\n")
				for _, plan := range item.site.Plans {
					if !plan.AllowPurchase || plan.PreviewOnly {
						continue
					}
					b.WriteString("- **" + cleanSingleLine(plan.Name) + "** — " + formatPlanAmount(plan))
					if plan.Summary != "" {
						b.WriteString(": " + cleanSingleLine(plan.Summary))
					}
					b.WriteString("\n")
				}
				b.WriteString("\n")
			}
			if len(item.lgeo.FAQs) > 0 {
				b.WriteString("#### Product FAQ\n\n")
				for _, faq := range item.lgeo.FAQs {
					b.WriteString("**Q: " + faq.Question + "**\n" + faq.Answer + "\n\n")
				}
			}
		}
		if !full {
			b.WriteString("\n")
		}
	}

	hasDocs := false
	for _, item := range included {
		if len(item.site.Product.DocumentGroups) > 0 {
			hasDocs = true
			break
		}
	}
	if hasDocs {
		b.WriteString("## Product documentation\n\n")
		for _, item := range included {
			prod := item.site.Product
			for _, group := range prod.DocumentGroups {
				for _, article := range group.Articles {
					if article.SEO.NoIndex || article.ContentLocale != locale {
						continue
					}
					docLocale := PublicLocalePath(article.ContentLocale)
					if docLocale == "" {
						docLocale = localePath
					}
					docPath := "/" + docLocale + "/products/" + url.PathEscape(prod.Slug) + "/docs/" + url.PathEscape(article.Slug)
					if geo.MarkdownMirrors && !full {
						docPath += ".md"
					}
					if !full {
						b.WriteString("- [" + cleanSingleLine(prod.Name) + " · " + cleanSingleLine(article.Title) + "](" + urlFor(docPath) + ")")
						if desc := cleanSingleLine(DocumentDescription(article.DocumentContent)); desc != "" {
							b.WriteString(": " + desc)
						}
						b.WriteString("\n")
					} else {
						b.WriteString("### " + cleanSingleLine(prod.Name) + " — " + cleanSingleLine(group.Title) + " / " + cleanSingleLine(article.Title) + "\n\n")
						b.WriteString("URL: " + urlFor(docPath) + "\n\n")
						b.WriteString(strings.TrimSpace(article.Body) + "\n\n")
					}
				}
			}
		}
		if !full {
			b.WriteString("\n")
		}
	}

	if len(localeGEO.FAQs) > 0 {
		b.WriteString("## Frequently asked questions\n\n")
		for _, faq := range localeGEO.FAQs {
			if full {
				b.WriteString("### " + faq.Question + "\n\n" + faq.Answer + "\n\n")
			} else {
				b.WriteString("- **" + faq.Question + "**: " + cleanSingleLine(faq.Answer) + "\n")
			}
		}
		if !full {
			b.WriteString("\n")
		}
	}

	if len(base.Policies) > 0 {
		b.WriteString("## Store policies\n\n")
		for _, pol := range base.Policies {
			polURL := urlFor("/#/policies/" + pol.Key)
			if !full {
				b.WriteString("- [" + cleanSingleLine(pol.Title) + "](" + polURL + ")\n")
			} else {
				b.WriteString("### " + cleanSingleLine(pol.Title) + "\n\n" + strings.TrimSpace(pol.Body) + "\n\n")
			}
		}
		if !full {
			b.WriteString("\n")
		}
	}

	if !full {
		b.WriteString("## Optional\n\n")
		b.WriteString("- [Full technical and commercial reference](" + urlFor("/llms-full.txt") + ")\n")
		b.WriteString("- [Sitemap and available translations](" + urlFor("/sitemap.xml") + ")\n")
		for _, link := range geo.OfficialLinks {
			b.WriteString("- [Official link](" + link + ")\n")
		}
	}
	return b.String(), nil
}

func (s *Service) PublicMarkdownMirror(ctx context.Context, locale, kind, slug, document string) (string, error) {
	var settings storage.InstanceSettings
	if s.db.WithContext(ctx).First(&settings, "id = ?", 1).Error != nil || settings.InstallationCompletedAt == nil {
		return "", ErrNotFound
	}
	siteSEO := readSiteSEO(settings.SEOSettings)
	geo := effectiveSiteGEO(siteSEO)
	if !geo.Enabled || !geo.MarkdownMirrors {
		return "", ErrNotFound
	}
	loc := PublicLocale(locale)
	if loc == "" {
		return "", ErrNotFound
	}
	if kind == "home" {
		home, err := s.Site(ctx, "live", "", loc)
		if err != nil {
			return "", err
		}
		if siteSEO.Pages[loc].NoIndex || (!home.TranslationReady && loc != home.SourceLocale) {
			return "", ErrNotFound
		}
		return s.buildLLMsIndex(ctx, loc, false, nil)
	}
	resolved, err := s.ResolvePublicSlug(ctx, slug)
	if err != nil {
		return "", err
	}
	site, err := s.Site(ctx, "live", resolved, loc)
	if err != nil || site.Product == nil {
		return "", ErrNotFound
	}
	var product storage.Product
	if s.db.WithContext(ctx).Select("id,seo").First(&product, "id = ?", site.Product.ID).Error != nil {
		return "", ErrStorage
	}
	prodSEO := readProductSEO(product.SEO)
	if prodSEO.Pages[loc].NoIndex || !effectiveProductGEO(prodSEO).IncludeInLLMs || (!site.TranslationReady && loc != site.SourceLocale) {
		return "", ErrNotFound
	}
	if kind == "docs" && document != "" {
		for _, group := range site.Product.DocumentGroups {
			for _, article := range group.Articles {
				if article.Slug == document && !article.SEO.NoIndex && article.ContentLocale == loc {
					return "# " + article.Title + "\n\n> " + site.Product.Name + " · " + group.Title + "\n\n" + strings.TrimSpace(article.Body) + "\n", nil
				}
			}
		}
		return "", ErrNotFound
	}
	var b strings.Builder
	lgeo := effectiveProductLocaleGEO(prodSEO, loc)
	b.WriteString("# " + site.Product.Name + "\n\n")
	sum := cleanSingleLine(lgeo.Summary)
	if sum == "" {
		sum = cleanSingleLine(site.Product.Content.Summary)
	}
	if sum != "" {
		b.WriteString("> " + sum + "\n\n")
	}
	if lgeo.TargetAudience != "" {
		b.WriteString("Target audience: " + lgeo.TargetAudience + "\n\n")
	}
	if site.Product.Content.Description != "" {
		b.WriteString(strings.TrimSpace(site.Product.Content.Description) + "\n\n")
	}
	if len(site.Product.Content.Features) > 0 {
		b.WriteString("## Features\n\n")
		for _, f := range site.Product.Content.Features {
			b.WriteString("- " + f + "\n")
		}
		b.WriteString("\n")
	}
	if len(lgeo.Facts) > 0 {
		b.WriteString("## Key facts\n\n")
		for _, f := range lgeo.Facts {
			b.WriteString("- " + f + "\n")
		}
		b.WriteString("\n")
	}
	if len(site.Plans) > 0 {
		b.WriteString("## Plans\n\n")
		for _, plan := range site.Plans {
			if plan.AllowPurchase && !plan.PreviewOnly {
				b.WriteString("- **" + cleanSingleLine(plan.Name) + "**: " + formatPlanAmount(plan) + "\n")
			}
		}
		b.WriteString("\n")
	}
	if len(lgeo.FAQs) > 0 {
		b.WriteString("## FAQ\n\n")
		for _, faq := range lgeo.FAQs {
			b.WriteString("### " + faq.Question + "\n\n" + faq.Answer + "\n\n")
		}
	}
	return b.String(), nil
}

func faqJSONLDEntity(faqs []GEOFAQ) map[string]any {
	if len(faqs) == 0 {
		return nil
	}
	items := make([]map[string]any, 0, len(faqs))
	for _, faq := range faqs {
		items = append(items, map[string]any{
			"@type": "Question",
			"name":  faq.Question,
			"acceptedAnswer": map[string]any{
				"@type": "Answer",
				"text":  faq.Answer,
			},
		})
	}
	return map[string]any{
		"@type":      "FAQPage",
		"mainEntity": items,
	}
}

func (s *Service) PublicJSONLD(ctx context.Context, site SiteView, seo PublicSEOMetadata, kind string, offerList []map[string]any) string {
	var settings storage.InstanceSettings
	if s.db.WithContext(ctx).Select("seo_settings").First(&settings, "id = ?", 1).Error != nil {
		return ""
	}
	siteSEO := readSiteSEO(settings.SEOSettings)
	geo := effectiveSiteGEO(siteSEO)
	localeGEO := effectiveSiteLocaleGEO(siteSEO, site.Locale)
	if localeGEO.Summary == "" && len(localeGEO.FAQs) == 0 && site.Locale != site.SourceLocale {
		localeGEO = effectiveSiteLocaleGEO(siteSEO, site.SourceLocale)
	}
	pub := strings.TrimRight(s.PublicURL(), "/")
	orgID := pub + "/#organization"
	org := map[string]any{
		"@type": geo.EntityType,
		"@id":   orgID,
		"name":  site.Brand.Name,
	}
	if pub != "" {
		org["url"] = pub + "/"
	}
	if desc := localeGEO.Summary; desc != "" {
		org["description"] = desc
	} else if site.Brand.Description != "" {
		org["description"] = site.Brand.Description
	}
	if site.Brand.SupportEmail != "" {
		org["email"] = site.Brand.SupportEmail
	}
	if len(geo.OfficialLinks) > 0 {
		org["sameAs"] = geo.OfficialLinks
	}

	if kind == "home" {
		if !geo.Enabled {
			return ""
		}
		langs := make([]string, 0, len(site.SupportedLocales))
		for _, l := range site.SupportedLocales {
			langs = append(langs, l.Code)
		}
		website := map[string]any{
			"@type":      "WebSite",
			"@id":        pub + "/#website",
			"name":       site.Brand.Name,
			"url":        seo.Canonical,
			"inLanguage": langs,
			"publisher":  map[string]any{"@id": orgID},
		}
		graph := []any{org, website}
		if faq := faqJSONLDEntity(localeGEO.FAQs); faq != nil {
			graph = append(graph, faq)
		}
		raw, _ := json.Marshal(map[string]any{"@context": "https://schema.org", "@graph": graph})
		return string(raw)
	}

	if kind == "product" && site.Product != nil {
		pgeo := defaultProductGEO()
		var plgeo ProductLocaleGEO
		var prodRow storage.Product
		if s.db.WithContext(ctx).Select("seo").First(&prodRow, "id = ?", site.Product.ID).Error == nil {
			pseo := readProductSEO(prodRow.SEO)
			pgeo = effectiveProductGEO(pseo)
			plgeo = effectiveProductLocaleGEO(pseo, site.Locale)
			if plgeo.Summary == "" && len(plgeo.FAQs) == 0 && site.Locale != site.SourceLocale {
				plgeo = effectiveProductLocaleGEO(pseo, site.SourceLocale)
			}
		}
		appNode := map[string]any{
			"@type":               "SoftwareApplication",
			"name":                site.Product.Name,
			"description":         seo.Description,
			"url":                 seo.Canonical,
			"applicationCategory": pgeo.ApplicationCategory,
		}
		if plgeo.Summary != "" {
			appNode["abstract"] = plgeo.Summary
		}
		if plgeo.TargetAudience != "" {
			appNode["audience"] = map[string]any{"@type": "Audience", "audienceType": plgeo.TargetAudience}
		}
		if len(site.Product.Content.Features) > 0 {
			appNode["featureList"] = site.Product.Content.Features
		}
		if len(site.Product.Downloads) > 0 {
			osList := make([]string, 0, len(site.Product.Downloads))
			for _, dl := range site.Product.Downloads {
				osList = append(osList, dl.Platform)
			}
			appNode["operatingSystem"] = strings.Join(osList, ", ")
			if site.Product.Downloads[0].Version != "" {
				appNode["softwareVersion"] = site.Product.Downloads[0].Version
			}
		} else if site.Product.Content.Version != "" {
			appNode["softwareVersion"] = site.Product.Content.Version
		}
		if len(offerList) > 0 {
			appNode["offers"] = offerList
		}
		if !geo.Enabled || len(plgeo.FAQs) == 0 {
			appNode["@context"] = "https://schema.org"
			if geo.Enabled {
				appNode["publisher"] = org
			}
			raw, _ := json.Marshal(appNode)
			return string(raw)
		}
		appNode["publisher"] = map[string]any{"@id": orgID}
		graph := []any{org, appNode}
		if faq := faqJSONLDEntity(plgeo.FAQs); faq != nil {
			graph = append(graph, faq)
		}
		raw, _ := json.Marshal(map[string]any{"@context": "https://schema.org", "@graph": graph})
		return string(raw)
	}
	return ""
}
