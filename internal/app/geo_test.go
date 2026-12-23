package app

import (
	"context"
	"strings"
	"testing"
	"time"

	"licentivo-launch/internal/storage"
)

func TestGEONormalizationAndValidation(t *testing.T) {
	for _, badSite := range []SiteGEOSettings{
		{EntityType: "Person"},
		{BlockedCrawlers: []string{"UnknownBot"}},
		{OfficialLinks: []string{"http://insecure.example.com"}},
		{OfficialLinks: []string{"javascript:alert(1)"}},
		{OfficialLinks: []string{"https://user:pass@example.com"}},
	} {
		if _, err := normalizeSiteGEO(badSite); err == nil {
			t.Fatalf("expected invalid site GEO to fail: %+v", badSite)
		}
	}

	site, err := normalizeSiteGEO(SiteGEOSettings{
		Enabled:         true,
		AllowAICrawlers: true,
		BlockedCrawlers: []string{" CCBot ", "Bytespider", "CCBot"},
		MarkdownMirrors: true,
		EntityType:      "SoftwareCompany",
		OfficialLinks:   []string{" https://github.com/licentivo ", "https://github.com/licentivo", "https://x.com/licentivo"},
	})
	if err != nil {
		t.Fatalf("normalizeSiteGEO failed: %v", err)
	}
	if site.EntityType != "SoftwareCompany" || len(site.BlockedCrawlers) != 2 || len(site.OfficialLinks) != 2 {
		t.Fatalf("unexpected normalized site GEO: %+v", site)
	}

	if _, err := normalizeSiteLocaleGEO(SiteLocaleGEO{FAQs: []GEOFAQ{{Question: "Only question", Answer: ""}}}); err == nil {
		t.Fatal("partial FAQ without answer must fail")
	}
	localeGEO, err := normalizeSiteLocaleGEO(SiteLocaleGEO{
		Summary: "  Official software licensing storefront.  ",
		Facts:   []string{" Instant license delivery ", "instant license delivery", "Offline signed activation"},
		FAQs:    []GEOFAQ{{Question: " How to activate? ", Answer: " Sign in inside the desktop app. "}, {Question: "", Answer: ""}},
	})
	if err != nil || localeGEO.Summary != "Official software licensing storefront." || len(localeGEO.Facts) != 2 || len(localeGEO.FAQs) != 1 {
		t.Fatalf("unexpected normalized site locale GEO: %+v %v", localeGEO, err)
	}

	if _, err := normalizeProductGEO(ProductGEOSettings{ApplicationCategory: "Game"}); err == nil {
		t.Fatal("unsupported application category must fail")
	}
	pgeo, err := normalizeProductGEO(ProductGEOSettings{IncludeInLLMs: true, ApplicationCategory: "DeveloperApplication"})
	if err != nil || pgeo.ApplicationCategory != "DeveloperApplication" {
		t.Fatalf("unexpected product GEO: %+v %v", pgeo, err)
	}

	faqLD := faqJSONLDEntity(localeGEO.FAQs)
	if faqLD == nil || faqLD["@type"] != "FAQPage" {
		t.Fatalf("expected FAQPage JSON-LD entity, got %+v", faqLD)
	}
}

func TestGEOPlanAmountFormatting(t *testing.T) {
	month := "month"
	one := uint64(1)
	sub := PlanView{
		Currency:     "USD",
		AmountMinor:  1900,
		PurchaseType: "fixed_term",
		TermUnit:     &month,
		TermCount:    &one,
		PurchaseOptions: []PurchaseOption{
			{Periods: 1, AmountMinor: 1900, Enabled: true},
			{Periods: 12, AmountMinor: 19000, Enabled: true},
		},
	}
	if got := formatPlanAmount(sub); got != "USD 19.00 / 1 month" {
		t.Fatalf("got %q, want USD 19.00 / 1 month", got)
	}
	perp := PlanView{Currency: "JPY", AmountMinor: 12800, PurchaseType: "perpetual"}
	if got := formatPlanAmount(perp); got != "JPY 12800 (perpetual)" {
		t.Fatalf("got %q, want JPY 12800 (perpetual)", got)
	}
}

func TestAIFullSystemApprovalScopesKeepLiveAndDestructiveActionsGated(t *testing.T) {
	allScopes := []string{"document_drafts", "documents_publish", "product_drafts", "catalog_setup", "plan_setup", "seo"}
	if !validAIApprovalScopes(allScopes) {
		t.Fatal("expected all 6 setup scopes to be valid")
	}
	task := storage.AITask{
		Kind:      "chat",
		CreatedAt: time.Now(),
		Input:     marshal(aiTurn{AutoApprove: allScopes}),
	}
	allowed := []struct {
		action, args string
	}{
		{"save_geo", `{"locale":"zh-CN"}`},
		{"batch_save_seo_geo", `{"geo":[{"locale":"zh-CN"}]}`},
		{"save_brand", `{"name":"Studio"}`},
		{"save_policy", `{"key":"refunds","content":{"title":"Refunds","body":"Refund terms"},"publish":true}`},
		{"save_product", `{"name":"Editor","slug":"editor","status":"published"}`},
		{"batch_create_documents", `{"product_id":"p1","articles":[{"title":"Quickstart","slug":"quickstart","body":"# Hi","publish":true}]}`},
		{"save_plan", `{"name":"Pro","amount_minor":1900,"publish_environment":"sandbox"}`},
		{"publish_plan", `{"id":"pl1","version_id":"v1","environment":"sandbox"}`},
	}
	for _, tc := range allowed {
		if !aiAutoApproves(task, aiProposal{Action: tc.action, Arguments: []byte(tc.args)}) {
			t.Errorf("expected %s (%s) to auto-approve under setup scopes", tc.action, tc.args)
		}
	}

	mustConfirm := []struct {
		action, args string
	}{
		{"save_plan", `{"name":"Pro","amount_minor":1900,"publish_environment":"live"}`},
		{"publish_plan", `{"id":"pl1","version_id":"v1","environment":"live"}`},
		{"rollback_plan", `{"id":"pl1","version_id":"v1","environment":"sandbox"}`},
		{"archive_plan", `{"id":"pl1"}`},
		{"save_product", `{"id":"p1","name":"Editor","slug":"editor","status":"archived"}`},
		{"change_document", `{"product_id":"p1","command":{"action":"delete_article","id":"a1"}}`},
		{"change_document", `{"product_id":"p1","command":{"action":"delete_group","group_id":"g1"}}`},
		{"approve_refund", `{"id":"r1","reason":"ok"}`},
		{"set_customer_status", `{"id":"u1","status":"disabled","reason":"abuse"}`},
		{"set_entitlement_hold", `{"id":"e1","hold":true,"reason":"check"}`},
	}
	for _, tc := range mustConfirm {
		if aiAutoApproves(task, aiProposal{Action: tc.action, Arguments: []byte(tc.args)}) {
			t.Errorf("high-risk action %s (%s) must NEVER auto-approve", tc.action, tc.args)
		}
	}
}

func TestAIStrictlyRejectsCustomerAndNonAdminPrincipals(t *testing.T) {
	s := &Service{}
	ctx := context.Background()
	nonAdmins := []Principal{
		{},
		{User: storage.User{ID: "cust-1", Status: "active"}, Role: "customer"},
		{User: storage.User{ID: "ops-1", Status: "active"}, Role: "operations"},
		{User: storage.User{ID: "sup-1", Status: "active"}, Role: "support"},
		{User: storage.User{ID: "adm-pw", Status: "active", PasswordChangeRequired: true}, Role: "admin"},
		{User: storage.User{ID: "adm-dis", Status: "disabled"}, Role: "admin"},
	}
	for _, p := range nonAdmins {
		if p.IsAdmin() {
			t.Fatalf("non-admin principal treated as admin: %+v", p)
		}
		if _, err := s.aiQuery(ctx, p, aiQuery{Area: "setup_progress"}); err != ErrForbidden {
			t.Fatalf("aiQuery setup_progress allowed %+v: %v", p, err)
		}
		if _, err := s.aiSetupProgress(ctx, p); err != ErrForbidden {
			t.Fatalf("aiSetupProgress allowed %+v: %v", p, err)
		}
		if _, err := s.AIProviders(ctx, p); err != ErrForbidden {
			t.Fatalf("AIProviders allowed %+v: %v", p, err)
		}
		if _, err := s.AIConversations(ctx, p); err != ErrForbidden {
			t.Fatalf("AIConversations allowed %+v: %v", p, err)
		}
		if _, err := s.SendAIMessage(ctx, p, "conv-1", AIChatInput{Content: "hi", RequestKey: strings.Repeat("a", 20)}); err != ErrForbidden {
			t.Fatalf("SendAIMessage allowed %+v: %v", p, err)
		}
		if _, err := s.aiBatchCreateDocuments(ctx, p, aiBatchDocumentsInput{ProductID: "p1"}); err != ErrForbidden {
			t.Fatalf("aiBatchCreateDocuments allowed %+v: %v", p, err)
		}
		if _, err := s.aiBatchSaveSEOGEO(ctx, p, aiBatchSEOGEOInput{GEO: []GEOInput{{Locale: "zh-CN"}}}); err != ErrForbidden {
			t.Fatalf("aiBatchSaveSEOGEO allowed %+v: %v", p, err)
		}
	}
}
