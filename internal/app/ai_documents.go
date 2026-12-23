package app

import (
	"context"
	"strings"

	"gorm.io/gorm"
)

// Create a complete article in one confirmed transaction, using the same
// versioned document commands as the editor for every individual operation.
type aiCreateDocumentInput struct {
	ProductID  string      `json:"product_id"`
	GroupID    string      `json:"group_id,omitempty"`
	GroupTitle string      `json:"group_title,omitempty"`
	Title      string      `json:"title"`
	Slug       string      `json:"slug"`
	Body       string      `json:"body"`
	SEO        DocumentSEO `json:"seo"`
	Publish    bool        `json:"publish"`
}

type aiBatchDocumentItem struct {
	GroupID    string      `json:"group_id,omitempty"`
	GroupTitle string      `json:"group_title,omitempty"`
	Title      string      `json:"title"`
	Slug       string      `json:"slug"`
	Body       string      `json:"body"`
	SEO        DocumentSEO `json:"seo"`
	Publish    bool        `json:"publish"`
}

type aiBatchDocumentsInput struct {
	ProductID string                `json:"product_id"`
	Articles  []aiBatchDocumentItem `json:"articles"`
}

// Preview and execution must use the same lookup even if a draft has been renamed.
func aiDocumentBySlug(library DocumentLibraryView, slug string) (string, *DocumentArticle) {
	for _, group := range library.Groups {
		for i := range group.Articles {
			article := &group.Articles[i]
			if article.Draft.Slug == slug || (article.Published != nil && article.Published.Slug == slug) {
				return group.ID, article
			}
		}
	}
	return "", nil
}

func upsertAIDocumentInTx(ctx context.Context, scoped *Service, p Principal, library DocumentLibraryView, productID string, item aiBatchDocumentItem) (DocumentLibraryView, error) {
	if strings.TrimSpace(item.Body) == "" || strings.TrimSpace(item.Title) == "" || strings.TrimSpace(item.Slug) == "" {
		return library, ErrInvalid
	}
	targetSlug := strings.TrimSpace(item.Slug)
	groupID, existing := aiDocumentBySlug(library, targetSlug)
	articleID := ""
	if existing != nil {
		articleID = existing.ID
	} else {
		groupID = strings.TrimSpace(item.GroupID)
	}
	if groupID == "" {
		groupTitle := strings.TrimSpace(item.GroupTitle)
		if groupTitle == "" {
			groupTitle = "使用指南"
		}
		for _, g := range library.Groups {
			if strings.EqualFold(strings.TrimSpace(g.Title), groupTitle) {
				groupID = g.ID
				break
			}
		}
		if groupID == "" {
			var err error
			library, err = scoped.ChangeDocumentLibrary(ctx, p, productID, DocumentCommand{Action: "create_group", Version: library.Version, Title: groupTitle})
			if err != nil {
				return library, err
			}
			groupID = library.Groups[len(library.Groups)-1].ID
		}
	}
	var err error
	if articleID == "" {
		library, err = scoped.ChangeDocumentLibrary(ctx, p, productID, DocumentCommand{Action: "create_article", Version: library.Version, GroupID: groupID, Title: item.Title})
		if err != nil {
			return library, err
		}
		for _, group := range library.Groups {
			if group.ID == groupID && len(group.Articles) > 0 {
				articleID = group.Articles[len(group.Articles)-1].ID
			}
		}
		if articleID == "" {
			return library, ErrStorage
		}
	}
	library, err = scoped.ChangeDocumentLibrary(ctx, p, productID, DocumentCommand{
		Action:  "save_article",
		Version: library.Version,
		ID:      articleID,
		Content: DocumentContent{Title: item.Title, Slug: targetSlug, Body: item.Body, SEO: item.SEO},
	})
	if err != nil {
		return library, err
	}
	if item.Publish {
		library, err = scoped.ChangeDocumentLibrary(ctx, p, productID, DocumentCommand{Action: "publish_article", Version: library.Version, ID: articleID})
		if err != nil {
			return library, err
		}
	}
	return library, nil
}

func (s *Service) aiCreateDocument(ctx context.Context, p Principal, in aiCreateDocumentInput) (any, error) {
	if !p.IsAdmin() {
		return nil, ErrForbidden
	}
	if strings.TrimSpace(in.Body) == "" {
		return nil, ErrInvalid
	}
	var result DocumentLibraryView
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		scoped := &Service{db: tx, vault: s.vault, config: s.config, dummyHash: s.dummyHash, uploadDir: s.uploadDir, aiTransport: s.aiTransport}
		scoped.publicURL.Store(s.PublicURL())
		library, err := scoped.DocumentLibrary(ctx, p, in.ProductID)
		if err != nil {
			return err
		}
		library, err = upsertAIDocumentInTx(ctx, scoped, p, library, in.ProductID, aiBatchDocumentItem{
			GroupID:    in.GroupID,
			GroupTitle: in.GroupTitle,
			Title:      in.Title,
			Slug:       in.Slug,
			Body:       in.Body,
			SEO:        in.SEO,
			Publish:    in.Publish,
		})
		if err != nil {
			return err
		}
		result = library
		return nil
	})
	return result, databaseError(err)
}

func (s *Service) aiBatchCreateDocuments(ctx context.Context, p Principal, in aiBatchDocumentsInput) (any, error) {
	if !p.IsAdmin() {
		return nil, ErrForbidden
	}
	if strings.TrimSpace(in.ProductID) == "" || len(in.Articles) == 0 || len(in.Articles) > 20 {
		return nil, ErrInvalid
	}
	for _, item := range in.Articles {
		if strings.TrimSpace(item.Body) == "" || strings.TrimSpace(item.Title) == "" || strings.TrimSpace(item.Slug) == "" {
			return nil, ErrInvalid
		}
	}
	var result DocumentLibraryView
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		scoped := &Service{db: tx, vault: s.vault, config: s.config, dummyHash: s.dummyHash, uploadDir: s.uploadDir, aiTransport: s.aiTransport}
		scoped.publicURL.Store(s.PublicURL())
		library, err := scoped.DocumentLibrary(ctx, p, in.ProductID)
		if err != nil {
			return err
		}
		for _, item := range in.Articles {
			library, err = upsertAIDocumentInTx(ctx, scoped, p, library, in.ProductID, item)
			if err != nil {
				return err
			}
		}
		result = library
		return nil
	})
	return result, databaseError(err)
}

func (s *Service) aiManagementHelp() map[string]any {
	out := map[string]any{}
	for name, a := range s.aiActions() {
		out[name] = map[string]any{"label": a.Label, "parameters": a.Schema}
	}
	out["save_brand"].(map[string]any)["instructions"] = "设置店铺品牌名称(name, 2..160字)、标语(tagline)、介绍(description)、支持邮箱(support_email)与主题色(theme: forest/ocean/indigo/amber/rose/graphite/teal/violet)。只传需要修改的字段。未传的品牌资料、Logo 和主题都会保留。"
	out["save_product"].(map[string]any)["instructions"] = "创建或更新软件产品。新建时 id 留空，name 必填，slug 使用小写字母、数字和连字符。status 支持 draft/published/archived（默认 draft，明确要求发布时设为 published，并可传 set_as_default: true 同步设为首页默认产品）。content 包含 summary、description、features、version、requirements、platform_requirements 等。编辑时仅传 id 和需要变更的字段。未传的字段保留原值，清空截图需要 clear_screenshots=true。"
	out["save_download"].(map[string]any)["instructions"] = "为产品的指定平台(platform: windows/macos_apple_silicon/macos_intel/linux_x64/linux_arm64/android/ios)配置外部 HTTPS 安装包下载地址：download={source:'external', version:'1.0.0', url:'https://...', size_bytes:0, sha256:''}。如需上传本地文件，用 open_admin_form 引导到 /#/admin/product。"
	out["create_document"].(map[string]any)["instructions"] = "为产品创建或按相同 slug 更新单篇 Markdown 文档。group_id 可留空并传 group_title（同名分组会自动复用，不会重复新建）。publish 默认为 false，用户要求发布时设为 true。"
	out["batch_create_documents"].(map[string]any)["instructions"] = "在一个原子确认任务中为指定 product_id 批量创建或更新最多 20 篇产品文档（如快速入门、安装激活、故障排查、常见问题），自动按 group_title 复用或创建分组，并可按篇设置 publish: true/false。建站初始化文档优先使用此操作。"
	out["change_document"].(map[string]any)["instructions"] = "管理已有文档库（重命名/排序/删除分组与文章、保存译文或上下架）。command.version 为 0 时自动采用当前最新文档库版本。command.action 支持 create_group、rename_group、delete_group、move_group、create_article、save_article、publish_article、unpublish_article、delete_article、move_article。"
	out["save_plan"].(map[string]any)["instructions"] = "创建或更新销售套餐。product_id 指向所属软件产品；编辑时传入 id、version 和要修改的字段，其他字段自动继承。新建时 currency 默认 USD；purchase_type 支持 fixed_term（限期订阅，自动设置 term_unit='month', term_count=1；仅传月价时新建套餐只开放月付，可通过 purchase_options 配置 periods 为 1/3/6/12 个月的总价 amount_minor 与 enabled，金额均为最小货币单位如美分 1900=$19.00）或 perpetual（永久授权，直接填 amount_minor）。可同时传 policy_id 自动绑定 Licentivo 授权策略，以及 publish_environment='sandbox'（或经管理员明确要求传 'live'）一步完成保存、绑定与发布。"
	out["save_seo"].(map[string]any)["instructions"] = "保存全站首页(product_id 留空)或指定软件产品(传 product_id)在指定 locale 下的传统搜索引擎设置：page={title, description, keywords, canonical_path, share_image_url, no_index}；全站还可传 defaults={product_title_template, description, share_image_url, keywords}。"
	out["save_geo"].(map[string]any)["instructions"] = "保存生成式引擎优化(GEO)设置，驱动 /llms.txt、/llms-full.txt、公开 .md 镜像、/robots.txt AI 爬虫规则及 Schema.org Organization/WebSite/SoftwareApplication/FAQPage JSON-LD。全站模式(product_id 留空)传 locale、site={enabled, allow_ai_crawlers, blocked_crawlers, markdown_mirrors, entity_type:'Organization'|'SoftwareCompany', official_links:['https://...']}、site_locale={summary, facts:['...'], faqs:[{question, answer}]}；产品模式(传 product_id)传 locale、product={include_in_llms, application_category}、product_locale={summary, target_audience, facts:['...'], faqs:[{question, answer}]}。"
	out["batch_save_seo_geo"].(map[string]any)["instructions"] = "在一次确认任务中同时保存多项全站与产品、多语言的 SEO 与 GEO 设置（最多 20 项），适合建站后一键完成全站与全部产品的 SEO + GEO 优化。"
	out["save_policy"].(map[string]any)["instructions"] = "保存或发布店铺三大条款：key 为 terms（服务条款）、refunds（退款政策）或 privacy（隐私政策），content={title, body, version}（支持 Markdown），publish=true 时直接发布上线。"
	out["save_ai_schedule"].(map[string]any)["instructions"] = "创建定时只读检查。conversation_id/provider_id 使用当前对话与模型，interval_minutes 为15..43200。也可设置 spec.frequency=daily/weekly/monthly/once；日历频率须 time_zone(IANA) 与 at(HH:mm)，weekly 指定 weekdays(0=周日)，monthly 指定 month_day(1..31，缺少该日期的月份跳过)，once 指定 once_at(RFC3339)。"
	return out
}
