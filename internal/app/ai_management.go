package app

import (
	"context"
	"strings"
	"unicode/utf8"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"licentivo-launch/internal/storage"
)

type aiFormStep struct {
	Route   string `json:"route"`
	Summary string `json:"summary"`
}

func (s *Service) aiOpenAdminForm(ctx context.Context, p Principal, parent storage.AITask, in aiFormStep) (any, error) {
	if parent.ReadOnly || parent.SourceConnectionID != "" || (parent.Kind != "chat" && parent.Kind != "plan") {
		return nil, ErrForbidden
	}
	allowed := false
	for _, page := range aiAdminPages {
		if page.Route == in.Route {
			allowed = true
			break
		}
	}
	in.Summary = strings.TrimSpace(in.Summary)
	if !allowed || in.Summary == "" || utf8.RuneCountInString(in.Summary) > 500 {
		return nil, ErrInvalid
	}
	id, err := newID()
	if err != nil {
		return nil, err
	}
	task := storage.AITask{ID: id, ParentTaskID: parent.ID, OwnerID: p.User.ID, ConversationID: parent.ConversationID, ProviderID: parent.ProviderID, RequestKey: id, Kind: "handoff", Title: "在后台完成操作", Input: marshal(in), Result: marshal(map[string]any{}), Status: "awaiting_confirmation", AvailableAt: now(), CreatedAt: now(), UpdatedAt: now()}
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var c storage.AIConversation
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&c, "id = ? AND owner_id = ? AND archived = false", parent.ConversationID, p.User.ID).Error; err != nil {
			return err
		}
		var current storage.AITask
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&current, "id = ? AND owner_id = ?", parent.ID, p.User.ID).Error; err != nil {
			return err
		}
		if current.CancelRequested || current.Status != "running" || current.RunID != parent.RunID {
			return errAIStopped
		}
		if err := tx.Create(&task).Error; err != nil {
			return err
		}
		return audit(tx, p.User.ID, "ai.form.requested", "ai_task", id, in.Route)
	})
	return map[string]any{"task_id": id, "status": task.Status, "route": in.Route}, databaseError(err)
}

// These routes are the merchant admin's own screens. Credentials, key issuance
// and local files stay in their native forms; never put them in model arguments.
type aiAdminPage struct {
	Route    string `json:"route"`
	Features string `json:"features"`
}

var aiAdminPages = []aiAdminPage{
	{"/#/admin/overview", "经营概览与建站进度：setup_progress、overview"},
	{"/#/admin/sales", "账本、客户复购、渠道、成交明细和 Excel：sales、sales_transactions、generate_sales_report"},
	{"/#/admin/readiness", "上线检查：readiness、check_readiness"},
	{"/#/admin/product", "品牌、产品、默认商品和安装包：catalog、save_brand、save_product、set_default_product、save_download、delete_download。上传本地安装包或截图使用本页。"},
	{"/#/admin/product/seo", "指定产品的搜索引擎设置：seo、save_seo、batch_save_seo_geo"},
	{"/#/admin/product/geo", "指定产品的生成式引擎(GEO)设置：geo、save_geo、batch_save_seo_geo"},
	{"/#/admin/documents", "文章、批量创建文档、翻译、审核和发布：documents、create_document、batch_create_documents、change_document。编辑器可上传本地图片。"},
	{"/#/admin/plans", "套餐、版本、发布、回滚、归档和策略映射：catalog、plan_versions、save_plan、publish_plan、rollback_plan、archive_plan、save_mapping、refresh_licentivo_catalog"},
	{"/#/admin/integration", "程序接入：integration_context、check_integration。选择产品、环境和 SDK 语言。"},
	{"/#/admin/integration-ai", "接入提示词：integration_context、check_integration。按页面导出所选语言的接入说明。"},
	{"/#/admin/orders", "查询订单、核对单笔或批量支付：orders、customer_orders、reconcile_order、reconcile_orders"},
	{"/#/admin/refunds", "退款、对账和发票审核：refunds、invoices、approve_refund、reconcile_refund、decide_invoice"},
	{"/#/admin/operations", "查询同步和重试：operations、retry_authorization、retry_identity_notification"},
	{"/#/admin/translations", "翻译状态和同步：translations、sync_translations"},
	{"/#/admin/users", "客户、历史订单、购买和授权：customers、customer_orders、customer_products、set_customer_status、set_entitlement_hold"},
	{"/#/admin/audit", "后台审计：audit"},
	{"/#/admin/settings", "系统设置目录"},
	{"/#/admin/settings/payments", "支付连接状态：connections。启用收款服务或输入支付密钥，请在此页完成。"},
	{"/#/admin/settings/mail", "邮件与注册：mail、mail_quota、save_mail_quota、check_mail、retry_mail。发信服务凭据在此页输入。"},
	{"/#/admin/settings/reminders", "到期提醒：reminders、reminder_jobs、reminder_preview、reminder_preference、save_reminders、save_reminder_preference、test_reminder"},
	{"/#/admin/settings/licensing", "授权连接和映射：licensing、save_licensing_provider、save_product_licensing、save_mapping、check_licensing_connection。连接密钥使用此页的表单。"},
	{"/#/admin/settings/website", "网站协议与证书：transport、tls、save_transport_settings。在本页上传 HTTPS 证书和私钥。"},
	{"/#/admin/settings/policies", "条款和发布：policies、save_policy"},
	{"/#/admin/settings/translation", "翻译服务：translations、sync_translations。在本页配置 DeepL 凭据。"},
	{"/#/admin/settings/seo", "全站与各市场的搜索引擎设置：seo、save_seo、batch_save_seo_geo"},
	{"/#/admin/settings/geo", "全站生成式引擎(GEO)设置（llms.txt、llms-full.txt、Markdown 镜像、AI 爬虫与结构化问答）：geo、save_geo、batch_save_seo_geo"},
	{"/#/admin/settings/staff", "人员状态和角色：staff、set_staff_role、set_staff_status。创建登录账号时在本页输入密码。"},
	{"/#/admin/settings/data", "数据导出、加密备份和恢复：recovery、export_csv。备份文件、恢复口令和最终恢复确认使用此页。"},
	{"/#/admin/ai-assistant", "对话、附件、规划、图片和办公文档"},
	{"/#/admin/ai-tasks", "任务进度：ai_tasks。在任务卡中审核、停止或继续指定任务。"},
	{"/#/admin/ai-schedules", "只读定时任务：ai_schedules、save_ai_schedule"},
	{"/#/admin/ai-models", "模型目录：ai_models、refresh_ai_models。服务地址和模型密钥通过管理表单配置。"},
	{"/#/admin/ai-operations", "AI 操作记录：ai_operations"},
	{"/#/admin/ai-mcp", "MCP 连接状态和撤销：ai_connections、revoke_ai_connection。一次性令牌由此页签发。"},
}
