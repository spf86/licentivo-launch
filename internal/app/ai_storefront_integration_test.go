package app

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/go-sql-driver/mysql"
	"licentivo-launch/internal/storage"
)

// The supplied DSN is used only to create a separate, disposable database.
func isolatedStorefront(t *testing.T) (*Service, Principal) {
	t.Helper()
	base := os.Getenv("LAUNCH_AI_TEST_BASE_DSN")
	if base == "" {
		t.Skip("set LAUNCH_AI_TEST_BASE_DSN to an isolated MySQL server")
	}
	ctx := context.Background()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	cfg, err := mysql.ParseDSN(base)
	must(err)
	cfg.DBName = ""
	cfg.MultiStatements = false
	control, err := sql.Open("mysql", cfg.FormatDSN())
	must(err)
	t.Cleanup(func() { control.Close() })
	name := fmt.Sprintf("launch_test_ai_store_%d", time.Now().UnixNano())
	_, err = control.Exec("CREATE DATABASE " + name + " CHARACTER SET utf8mb4 COLLATE utf8mb4_bin")
	must(err)
	t.Cleanup(func() {
		if _, err := control.Exec("DROP DATABASE " + name); err != nil {
			t.Error(err)
		}
	})
	cfg.DBName = name
	db, err := storage.Open(cfg.FormatDSN())
	must(err)
	t.Cleanup(func() { storage.Close(db) })
	must(storage.Initialize(ctx, db))
	s, err := New(ctx, db, Config{SetupToken: "isolated", PublicURL: "https://merchant.example", MasterKey: bytes.Repeat([]byte{7}, 32), UploadDir: t.TempDir()})
	must(err)
	must(s.Bootstrap(ctx, BootstrapInput{Token: "isolated", Email: "owner@example.invalid", Password: "integration-test-password", BrandName: "Studio"}))
	var user storage.User
	must(db.First(&user).Error)
	return s, Principal{User: user, Role: "admin"}
}

// Exercise the same preview, stale-check and transaction as the AI worker.
func TestAIStorefrontChanges(t *testing.T) {
	s, admin := isolatedStorefront(t)
	ctx, db := t.Context(), s.db
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	prod, err := s.SaveProduct(ctx, admin, ProductView{Name: "Editor", Slug: "editor", Status: "published", Content: ProductContent{Summary: "Summary", Description: "Details", Features: []string{"Export"}, InstallationGuide: "Install", RefundPolicy: "Refunds", Version: "1.2"}})
	must(err)
	prepare := func(action string, input any) storage.AITask {
		t.Helper()
		args := marshal(input)
		must(s.aiActions()[action].Validate(args))
		before, err := s.aiBefore(ctx, admin, action, args)
		must(err)
		return storage.AITask{Kind: "operation", Action: action, Input: marshal(aiChange{Arguments: args, Before: before, BeforeHash: aiHash(before)})}
	}
	apply := func(action string, input any) any {
		t.Helper()
		result, err := s.aiOperation(ctx, admin, prepare(action, input))
		must(err)
		return result
	}
	site := func(env string) SiteView {
		t.Helper()
		view, err := s.Site(ctx, env, prod.Slug, "")
		must(err)
		if view.Product == nil {
			t.Fatal("missing product")
		}
		return view
	}

	// Even an explicit change to both switches on a sandbox version must
	// leave the original live offer alone.
	v1 := apply("save_plan", map[string]any{"product_id": prod.ID, "name": "Pro", "currency": "EUR", "amount_minor": 3400, "summary": "First"}).(PlanView)
	if len(v1.PurchaseOptions) != 4 || !v1.PurchaseOptions[0].Enabled {
		t.Fatalf("monthly defaults: %+v", v1.PurchaseOptions)
	}
	for _, opt := range v1.PurchaseOptions[1:] {
		if opt.Enabled {
			t.Fatal("a duration with no explicit price was enabled")
		}
	}
	must(db.Model(&storage.Plan{}).Where("id = ?", v1.ID).Update("status", "published").Error)
	must(db.Create(&storage.PlanPublication{PlanID: v1.ID, VersionID: v1.VersionID, Environment: "live", PublishedAt: now()}).Error)
	s.InvalidatePublicCache()
	assertLive := func() {
		t.Helper()
		view := site("live")
		if !view.SalesEnabled || len(view.Plans) != 1 {
			t.Fatal("live sales disabled")
		}
		got := view.Plans[0]
		if got.VersionID != v1.VersionID || got.Name != "Pro" || got.Currency != "EUR" || got.AmountMinor != 3400 || !got.AllowPurchase || !got.AllowRenewal {
			t.Fatalf("draft changed live offer: %+v", got)
		}
	}
	assertLive()
	v2 := apply("save_plan", map[string]any{"id": v1.ID, "version": v1.Version, "amount_minor": 3900}).(PlanView)
	if v2.Version != 2 || v2.AmountMinor != 3900 || v2.Summary != "First" || v2.Currency != "EUR" || !v2.AllowPurchase || !v2.AllowRenewal {
		t.Fatalf("lost draft fields: %+v", v2)
	}
	assertLive()
	v3 := apply("save_plan", map[string]any{"id": v1.ID, "version": v2.Version, "name": "Test only", "allow_purchase": false, "allow_renewal": false, "publish_environment": "sandbox"}).(PlanView)
	assertLive()
	testView := site("sandbox")
	if len(testView.Plans) != 1 || testView.Plans[0].VersionID != v3.VersionID || testView.Plans[0].Name != "Test only" || testView.Plans[0].AllowPurchase || testView.Plans[0].AllowRenewal {
		t.Fatal("sandbox settings did not follow the published version")
	}
	must(s.RollbackPlan(ctx, admin, v1.ID, v1.VersionID, "sandbox"))
	if restored := site("sandbox").Plans[0]; restored.Name != "Pro" || !restored.AllowPurchase || !restored.AllowRenewal {
		t.Fatal("rollback lost the original settings")
	}
	assertLive()
	if _, err = s.aiOperation(ctx, admin, prepare("save_plan", map[string]any{"id": v1.ID, "version": 1, "name": "Stale"})); err == nil || err.Error() != "VERSION_CONFLICT" {
		t.Fatalf("stale version: %v", err)
	}

	apply("save_product", map[string]any{"id": prod.ID, "name": "Editor Plus"})
	updated := site("live").Product
	if updated.Name != "Editor Plus" || !bytes.Equal(marshal(updated.Content), marshal(prod.Content)) {
		t.Fatalf("stale cache or lost content: %+v", updated)
	}
	apply("save_product", map[string]any{"id": prod.ID, "content": map[string]any{"features": []string{}, "summary": ""}})
	c := site("live").Product.Content
	if len(c.Features) != 0 || c.Summary != "" || c.Description != "Details" || c.RefundPolicy != "Refunds" {
		t.Fatal("explicit clear changed unrelated content")
	}
	apply("save_brand", map[string]string{"description": "Studio description", "tagline": "Studio tagline"})
	apply("save_brand", map[string]string{"name": "Studio Plus"})
	if b := site("live").Brand; b.Name != "Studio Plus" || b.Tagline != "Studio tagline" || b.Description != "Studio description" {
		t.Fatalf("lost brand fields: %+v", b)
	}

	doc := aiCreateDocumentInput{ProductID: prod.ID, Title: "Quickstart", Slug: "quickstart", Body: "AI copy", Publish: true}
	pending := prepare("create_document", doc)
	doc.Body = "New manual copy"
	_, err = s.aiCreateDocument(ctx, admin, doc)
	must(err)
	assertStale := func(task storage.AITask) {
		t.Helper()
		if _, e := s.aiOperation(ctx, admin, task); e == nil || e.Error() != "AI_PREVIEW_STALE" {
			t.Fatalf("stale document executed: %v", e)
		}
	}
	assertStale(pending)
	batch := prepare("batch_create_documents", aiBatchDocumentsInput{ProductID: prod.ID, Articles: []aiBatchDocumentItem{{Title: "New", Slug: "new", Body: "Not committed"}, {Title: "Old", Slug: "quickstart", Body: "Not committed"}}})
	lib, err := s.DocumentLibrary(ctx, admin, prod.ID)
	must(err)
	article := lib.Groups[0].Articles[0]
	article.Draft.Body = "Latest manual copy"
	_, err = s.ChangeDocumentLibrary(ctx, admin, prod.ID, DocumentCommand{Action: "save_article", Version: lib.Version, ID: article.ID, Content: article.Draft})
	must(err)
	assertStale(batch)
	lib, err = s.DocumentLibrary(ctx, admin, prod.ID)
	must(err)
	if len(lib.Groups[0].Articles) != 1 || lib.Groups[0].Articles[0].Draft.Body != "Latest manual copy" {
		t.Fatal("partial batch or overwritten document")
	}
	// An unrelated new article cannot change the target of a preview.
	doc.Body = "Reviewed update"
	independent := prepare("create_document", doc)
	apply("create_document", aiCreateDocumentInput{ProductID: prod.ID, Title: "Other", Slug: "other", Body: "Independent"})
	_, err = s.aiOperation(ctx, admin, independent)
	must(err)
	if groups := site("live").Product.DocumentGroups; len(groups) == 0 || len(groups[0].Articles) == 0 || groups[0].Articles[0].Body != doc.Body {
		t.Fatal("approved article was not visible in the cached storefront")
	}

	policy := map[string]any{"key": "refunds", "content": map[string]any{"title": "Refunds", "body": "Published terms"}, "publish": true}
	grant := storage.AITask{Kind: "chat", CreatedAt: now(), Input: marshal(aiTurn{AutoApprove: []string{"catalog_setup"}})}
	proposal := aiProposal{Action: "save_policy", Arguments: marshal(policy)}
	if !aiAutoApproves(grant, proposal) {
		t.Fatal("catalog grant must allow policy publication")
	}
	grant.Input = marshal(aiTurn{AutoApprove: []string{"seo"}})
	if aiAutoApproves(grant, proposal) {
		t.Fatal("SEO grant allowed policy publication")
	}
	apply("save_policy", policy)
	if !strings.Contains(string(marshal(site("live").Policies)), "Published terms") {
		t.Fatal("policy not visible after approval")
	}

	loc := sourceLocale(db)
	index, err := s.PublicLLMsTXT(ctx, false)
	must(err)
	if !strings.Contains(index, "Editor Plus") || strings.Contains(index, "Last updated ") {
		t.Fatal("incorrect or volatile index")
	}
	_, err = s.SaveSEOSettings(ctx, admin, SEOInput{ProductID: prod.ID, Locale: loc, Page: PageSEO{NoIndex: true}})
	must(err)
	for _, locale := range []string{loc, "en"} {
		if _, e := s.PublicMarkdownMirror(ctx, locale, "product", prod.Slug, ""); e != ErrNotFound {
			t.Fatalf("excluded mirror %s: %v", locale, e)
		}
	}
	view, err := s.GEOSettings(ctx, admin, "", loc)
	must(err)
	if strings.Contains(view.LLMsPreview, "Editor Plus") || len(view.Products) != 1 || view.Products[0].ExcludedReason != "noindex" {
		t.Fatalf("excluded product in preview: %+v", view.Products)
	}
	index, err = s.PublicLLMsTXT(ctx, false)
	must(err)
	if index != view.LLMsPreview {
		t.Fatal("editor preview differs from public index")
	}

}

func TestRecoveryAndPaymentQueue(t *testing.T) {
	s, _ := isolatedStorefront(t)
	ctx, db := t.Context(), s.db
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	// Due retries and abandoned leases must be claimed even with fresh
	// receipts pending. Unknown test events require no provider connection.
	secretID, err := newID()
	must(err)
	accountID, err := newID()
	must(err)
	must(db.Create(&storage.SecretRecord{ID: secretID, Purpose: "test-only", KeyID: "test", Ciphertext: []byte{1}}).Error)
	must(db.Create(&storage.PaymentAccount{ID: accountID, Provider: "stripe", Environment: "sandbox", MerchantRef: "test", CredentialSecretID: secretID}).Error)
	at := now()
	expired := at.Add(-time.Minute)
	addEvent := func(age time.Duration, status string, attempts uint64, ready time.Time, lease *time.Time) string {
		t.Helper()
		id, err := newID()
		must(err)
		must(db.Create(&storage.PaymentEvent{ID: id, AccountID: accountID, ExternalEventID: id, Kind: "test", BodyHash: make([]byte, 32), VerifiedPayload: marshal(map[string]any{"kind": "test"}), ReceivedAt: at.Add(-age), VerifiedAt: at.Add(-age), AvailableAt: ready, LeaseUntil: lease, Status: status, Attempts: attempts}).Error)
		return id
	}
	addEvent(4*time.Hour, "pending", 2, at.Add(time.Hour), nil)
	abandoned := addEvent(3*time.Hour, "running", 1, at, &expired)
	retry := addEvent(2*time.Hour, "pending", 2, expired, nil)
	addEvent(time.Second, "pending", 0, at.Add(-time.Second), nil)
	for _, id := range []string{abandoned, retry} {
		ok, err := s.ProcessPaymentEvent(ctx)
		must(err)
		var event storage.PaymentEvent
		must(db.First(&event, "id = ?", id).Error)
		if !ok || event.Status != "review" {
			t.Fatalf("did not recover due event %s", id)
		}
	}
	if s.RecoveryRequired(ctx) {
		t.Fatal("unexpected recovery")
	}
	claims := 0
	run := s.drainFinancialQueue(eventWorker, 10, func(context.Context) (bool, error) {
		claims++
		return true, db.Model(&storage.InstanceSettings{}).Where("id=1").Update("recovery_required", true).Error
	})
	must(run(ctx))
	if claims != 1 || !s.RecoveryRequired(ctx) {
		t.Fatal("batch continued after recovery started")
	}
}

func TestSiteCacheCapacityAndInvalidation(t *testing.T) {
	cache := newSiteCache(time.Minute)
	gen := cache.gen.Load()
	for i := range maxSiteCacheEntries + 54 {
		cache.put(siteCacheKey{slug: fmt.Sprint(i)}, SiteView{Installed: true}, gen)
	}
	if len(cache.items) != maxSiteCacheEntries {
		t.Fatalf("cache size %d", len(cache.items))
	}
	last := siteCacheKey{slug: fmt.Sprint(maxSiteCacheEntries + 53)}
	if _, ok := cache.get(last); !ok {
		t.Fatal("new entry missing")
	}
	cache.invalidate()
	cache.put(last, SiteView{}, gen)
	if _, ok := cache.get(last); ok {
		t.Fatal("stale request repopulated cache")
	}
}

func TestLegacyPlanMarketingFallback(t *testing.T) {
	plan := storage.Plan{Name: "Old", AllowPurchase: true, AllowRenewal: true}
	version := storage.PlanVersion{Marketing: json.RawMessage(`{"summary":"Old copy"}`)}
	view := planView(plan, version)
	if view.Name != "Old" || !view.AllowPurchase || !view.AllowRenewal || view.Summary != "Old copy" {
		t.Fatalf("legacy settings lost: %+v", view)
	}
}
