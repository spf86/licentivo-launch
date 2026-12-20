package httpapi

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
	"time"

	"licentivo-launch/internal/app"
	"licentivo-launch/internal/storage"
)

func TestReadinessIsNotLivenessAndDoesNotExposeDatabaseErrors(t *testing.T) {
	for _, databaseErr := range []error{storage.ErrNotConfigured, storage.ErrSchema, errors.New("dsn:user:secret@internal-host")} {
		h := Handler(Options{Ready: func(context.Context) error { return databaseErr }})
		for _, path := range []string{"/readyz", "/healthz"} {
			w := httptest.NewRecorder()
			h.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
			want := 503
			if path == "/healthz" {
				want = 200
			}
			if w.Code != want || strings.Contains(w.Body.String(), "secret") {
				t.Fatalf("unsafe or incorrect response: %d %s", w.Code, w.Body.String())
			}
			if w.Header().Get("X-Request-ID") == "" {
				t.Fatal("missing request correlation")
			}
		}
	}
}

func TestRenderedCheckoutLinksRespectStorefrontEnvironment(t *testing.T) {
	view := publicPageView{
		Language: "en", Kind: "product", Home: "/en/", ProductURL: "/en/products/docs-tool",
		Site: app.SiteView{Product: &app.ProductView{Slug: "docs-tool"}},
		Plans: []publicPlan{publicPlanCard("docs-tool", app.PlanView{
			VersionID: "plan-v1", Currency: "USD", PurchaseType: "fixed_term", AllowPurchase: true,
			PurchaseOptions: []app.PurchaseOption{
				{Periods: 1, AmountMinor: 1200, Enabled: false},
				{Periods: 3, AmountMinor: 3000, Enabled: true},
				{Periods: 12, AmountMinor: 9600, Enabled: true},
			},
		})},
	}
	for _, env := range []string{"live", "sandbox"} {
		view.Site.Environment = env
		var page strings.Builder
		if err := publicTemplate.ExecuteTemplate(&page, "public.html", view); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(page.String(), "USD 30.00") {
			t.Fatal("rendered price must match the first enabled checkout term")
		}
		path := "/#/checkout/docs-tool/plan-v1/3"
		if env == "sandbox" {
			path = "/?preview=sandbox#/checkout/docs-tool/plan-v1/3"
		}
		if !strings.Contains(page.String(), `href="`+path+`"`) {
			t.Fatalf("missing %s purchase link %s", env, path)
		}
	}
}

func TestUnimplementedSalesDoesNotAcceptPayments(t *testing.T) {
	h := Handler(Options{})
	for _, path := range []string{"/api/v1/orders", "/api/v1/webhooks/stripe", "/api/v1/webhooks/paypal", "/api/v1/webhooks/licentivo"} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("POST", path, strings.NewReader("{}")))
		if w.Code >= 200 && w.Code < 300 {
			t.Fatalf("unimplemented mutation acknowledged at %s", path)
		}
	}
}

func TestStaticAssetsUseValidatedETagCachingWhileAPIRemainsNoStore(t *testing.T) {
	h := Handler(Options{})
	first := httptest.NewRecorder()
	h.ServeHTTP(first, httptest.NewRequest("GET", "/assets/app.js", nil))
	if first.Code != http.StatusOK {
		t.Fatalf("unexpected asset status: %d", first.Code)
	}
	etag := first.Header().Get("ETag")
	cacheControl := first.Header().Get("Cache-Control")
	if etag == "" || !strings.Contains(cacheControl, "max-age=") || strings.Contains(cacheControl, "no-store") {
		t.Fatalf("asset caching headers not applied: ETag=%q Cache-Control=%q", etag, cacheControl)
	}
	revalidated := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/assets/app.js", nil)
	req.Header.Set("If-None-Match", etag)
	h.ServeHTTP(revalidated, req)
	if revalidated.Code != http.StatusNotModified || revalidated.Body.Len() != 0 {
		t.Fatalf("expected 304 Not Modified with empty body, got %d (%d bytes)", revalidated.Code, revalidated.Body.Len())
	}
	apiRes := httptest.NewRecorder()
	h.ServeHTTP(apiRes, httptest.NewRequest("GET", "/api/v1/system/status", nil))
	if apiRes.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("API Cache-Control changed to %q", apiRes.Header().Get("Cache-Control"))
	}
}

func TestClientIPRespectsTrustedProxiesAndLimiterEvictsOldestWindow(t *testing.T) {
	untrustedApp := &application{}
	spoofed := httptest.NewRequest("POST", "/api/v1/auth/login", nil)
	spoofed.RemoteAddr = "198.51.100.10:4000"
	spoofed.Header.Set("X-Forwarded-For", "203.0.113.99")
	if got := untrustedApp.clientIP(spoofed); got != "198.51.100.10" {
		t.Fatalf("untrusted proxy header was honored: %s", got)
	}

	trustedApp := &application{
		trustedProxies: []netip.Prefix{
			netip.MustParsePrefix("127.0.0.1/32"),
			netip.MustParsePrefix("10.0.0.0/8"),
		},
	}
	forwarded := httptest.NewRequest("POST", "/api/v1/auth/login", nil)
	forwarded.RemoteAddr = "127.0.0.1:54321"
	// Attacker prepends 1.2.3.4; edge proxy appends real client 203.0.113.45 and internal hop 10.1.2.3.
	forwarded.Header.Set("X-Forwarded-For", "1.2.3.4, 203.0.113.45, 10.1.2.3")
	if got := trustedApp.clientIP(forwarded); got != "203.0.113.45" {
		t.Fatalf("expected rightmost untrusted client IP 203.0.113.45, got %s", got)
	}

	var lim limiter
	for i := 0; i < 10000; i++ {
		if !lim.allow(fmt.Sprintf("k-%d", i), 5, time.Minute) {
			t.Fatalf("unexpected denial while filling limiter at %d", i)
		}
	}
	if !lim.allow("legitimate-new-client", 5, time.Minute) {
		t.Fatal("full limiter failed closed for a new client instead of evicting the earliest window")
	}
}
