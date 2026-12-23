package httpapi

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/xml"
	"errors"
	"fmt"
	"html/template"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"sync"

	"licentivo-launch/internal/app"
)

type publicLink struct{ Name, URL, Locale string }
type publicPlan struct {
	Name, Summary, Price, Term, BuyURL string
	Highlights                         []string
	CanBuy                             bool
	Featured                           bool
}
type publicDocument struct{ Key, Title, Body, URL string }
type publicPageView struct {
	Site                                                                                     app.SiteView
	SEO                                                                                      app.PublicSEOMetadata
	GEOEnabled                                                                               bool
	Kind, Language, Dir, Home, ProductURL, DownloadURL, DocsURL, DocumentTitle, DocumentBody string
	Links                                                                                    []publicLink
	Plans                                                                                    []publicPlan
	Documents                                                                                []publicDocument
	DocumentHTML                                                                             template.HTML
	DocHeadings                                                                              []app.DocumentHeading
	JSONLD                                                                                   template.JS
}

var (
	publicTemplateOnce sync.Once
	publicTemplate     *template.Template
	publicTemplateCSP  string
)

func loadPublicTemplate() (*template.Template, string) {
	publicTemplateOnce.Do(func() {
		catalog := buildAssetCatalog()
		raw, err := assets.ReadFile("web/public.html")
		if err != nil {
			panic(err)
		}
		v := versionPage(raw, catalog, true)
		publicTemplate = template.Must(template.New("public.html").Funcs(template.FuncMap{"publicPath": publicPath}).Parse(string(v.body)))
		publicTemplateCSP = v.csp
	})
	return publicTemplate, publicTemplateCSP
}

func init() {
	_, _ = loadPublicTemplate()
}

func (v publicPageView) Navigation(path string) string {
	if v.Site.Environment != "sandbox" {
		return path
	}
	before, fragment, hasFragment := strings.Cut(path, "#")
	before += "?preview=sandbox"
	if hasFragment {
		return before + "#" + fragment
	}
	return before
}

func publicPath(locale, kind, slug, doc string) string {
	base := "/" + app.PublicLocalePath(locale) + "/"
	if kind == "home" {
		return base
	}
	base += "products/" + url.PathEscape(slug)
	if kind == "download" {
		base += "/download"
	}
	if kind == "docs" {
		base += "/docs"
		if doc != "" {
			base += "/" + url.PathEscape(doc)
		}
	}
	return base
}

func productDocuments(site app.SiteView, locale, slug string) []publicDocument {
	out := []publicDocument{}
	if site.Product == nil {
		return out
	}
	for _, group := range site.Product.DocumentGroups {
		for _, article := range group.Articles {
			out = append(out, publicDocument{Key: article.Slug, Title: article.Title, Body: article.Body, URL: publicPath(article.ContentLocale, "docs", slug, article.Slug)})
		}
	}
	return out
}

func publicPlanCard(slug string, plan app.PlanView) publicPlan {
	_, price, periods := publicPrice(plan)
	return publicPlan{
		Name: plan.Name, Summary: plan.Summary, Price: price, Highlights: plan.Highlights,
		CanBuy: plan.AllowPurchase && !plan.PreviewOnly, Featured: plan.Featured,
		BuyURL: fmt.Sprintf("/#/checkout/%s/%s/%d", slug, plan.VersionID, periods),
	}
}

func publicPrice(plan app.PlanView) (int64, string, uint64) {
	amount := plan.AmountMinor
	periods := uint64(1)
	for _, option := range plan.PurchaseOptions {
		if option.Enabled {
			amount = option.AmountMinor
			periods = option.Periods
			break
		}
	}
	exponent := 2
	switch plan.Currency {
	case "JPY", "KRW", "VND", "CLP", "ISK":
		exponent = 0
	case "BHD", "JOD", "KWD", "OMR", "TND":
		exponent = 3
	}
	divisor := int64(1)
	for range exponent {
		divisor *= 10
	}
	price := fmt.Sprintf("%s %d", plan.Currency, amount/divisor)
	if exponent > 0 {
		price += fmt.Sprintf(".%0*d", exponent, amount%divisor)
	}
	term := ""
	if plan.PurchaseType == "perpetual" {
		term = "permanent"
	} else if plan.TermUnit != nil && plan.TermCount != nil {
		term = fmt.Sprintf("%d %s", periods*uint64(*plan.TermCount), *plan.TermUnit)
	}
	return amount, price + " / " + term, periods
}

func (a *application) registerPublicStorefront(mux *http.ServeMux) {
	for _, locale := range []string{"zh-cn", "en", "ja", "ko", "de", "fr", "es", "pt-br", "it", "ru"} {
		for _, page := range []struct{ suffix, kind string }{
			{"/{$}", "home"}, {"/products/{slug}/download", "download"},
			{"/products/{slug}/docs", "docs"},
		} {
			mux.HandleFunc("GET /"+locale+page.suffix, a.limited("storefront", 180, func(w http.ResponseWriter, r *http.Request) {
				r.SetPathValue("locale", locale)
				r.SetPathValue("kind", page.kind)
				a.publicStorefront(w, r)
			}))
		}
		mux.HandleFunc("GET /"+locale+"/index.md", a.limited("geo-md", 60, func(w http.ResponseWriter, r *http.Request) {
			a.serveMarkdownMirror(w, r, locale, "home", "", "")
		}))
		mux.HandleFunc("GET /"+locale+"/products/{slug}", a.limited("storefront", 180, func(w http.ResponseWriter, r *http.Request) {
			if rawSlug := r.PathValue("slug"); strings.HasSuffix(rawSlug, ".md") {
				a.serveMarkdownMirror(w, r, locale, "product", strings.TrimSuffix(rawSlug, ".md"), "")
				return
			}
			r.SetPathValue("locale", locale)
			r.SetPathValue("kind", "product")
			a.publicStorefront(w, r)
		}))
		mux.HandleFunc("GET /"+locale+"/products/{slug}/docs/{document}", a.limited("storefront", 180, func(w http.ResponseWriter, r *http.Request) {
			if rawDoc := r.PathValue("document"); strings.HasSuffix(rawDoc, ".md") {
				a.serveMarkdownMirror(w, r, locale, "docs", r.PathValue("slug"), strings.TrimSuffix(rawDoc, ".md"))
				return
			}
			r.SetPathValue("locale", locale)
			r.SetPathValue("kind", "docs")
			a.publicStorefront(w, r)
		}))
	}
	mux.HandleFunc("GET /robots.txt", a.limited("robots", 60, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "public, max-age=300")
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		if a.service != nil {
			_, _ = fmt.Fprint(w, a.service.RobotsTXT(r.Context()))
			return
		}
		_, _ = fmt.Fprint(w, "User-agent: *\nDisallow: /api/\nDisallow: /admin\nDisallow: /account\nDisallow: /setup\nDisallow: /paddle-checkout\n")
	}))
	mux.HandleFunc("GET /llms.txt", a.limited("llms", 60, func(w http.ResponseWriter, r *http.Request) {
		a.serveLLMsTXT(w, r, false)
	}))
	mux.HandleFunc("GET /llms-full.txt", a.limited("llms-full", 30, func(w http.ResponseWriter, r *http.Request) {
		a.serveLLMsTXT(w, r, true)
	}))
	mux.HandleFunc("GET /sitemap.xml", a.limited("sitemap", 15, a.publicSitemap))
}

func (a *application) serveLLMsTXT(w http.ResponseWriter, r *http.Request, full bool) {
	if a.service == nil {
		http.NotFound(w, r)
		return
	}
	content, err := a.service.PublicLLMsTXT(r.Context(), full)
	if err != nil {
		publicError(w, r, err)
		return
	}
	payload := []byte(content)
	sum := sha256.Sum256(payload)
	etag := `"` + hex.EncodeToString(sum[:16]) + `"`
	w.Header().Del("X-Robots-Tag")
	w.Header().Set("Cache-Control", "public, max-age=300, stale-while-revalidate=600")
	w.Header().Set("ETag", etag)
	if (r.Method == http.MethodGet || r.Method == http.MethodHead) && etagMatches(r.Header.Get("If-None-Match"), etag) {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = w.Write(payload)
}

func (a *application) serveMarkdownMirror(w http.ResponseWriter, r *http.Request, locale, kind, slug, document string) {
	if a.service == nil {
		http.NotFound(w, r)
		return
	}
	content, err := a.service.PublicMarkdownMirror(r.Context(), locale, kind, slug, document)
	if err != nil {
		publicError(w, r, err)
		return
	}
	payload := []byte(content)
	sum := sha256.Sum256(payload)
	etag := `"` + hex.EncodeToString(sum[:16]) + `"`
	w.Header().Del("X-Robots-Tag")
	w.Header().Set("Cache-Control", "public, max-age=300, stale-while-revalidate=600")
	w.Header().Set("ETag", etag)
	if (r.Method == http.MethodGet || r.Method == http.MethodHead) && etagMatches(r.Header.Get("If-None-Match"), etag) {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
	_, _ = w.Write(payload)
}

func (a *application) publicStorefront(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Robots-Tag", "noindex")
	if a.service == nil {
		http.Error(w, "Storefront is not configured", 503)
		return
	}
	locale := app.PublicLocale(r.PathValue("locale"))
	if locale == "" {
		http.NotFound(w, r)
		return
	}
	kind, slug, document := r.PathValue("kind"), r.PathValue("slug"), r.PathValue("document")
	if kind == "" {
		kind = "home"
	}
	if slug != "" {
		resolved, err := a.service.ResolvePublicSlug(r.Context(), slug)
		if err != nil {
			publicError(w, r, err)
			return
		}
		if resolved != slug {
			target := publicPath(locale, kind, resolved, document)
			if r.URL.RawQuery != "" {
				target += "?" + r.URL.RawQuery
			}
			http.Redirect(w, r, target, http.StatusMovedPermanently)
			return
		}
	}
	canonicalPath := publicPath(locale, kind, slug, document)
	if r.URL.Path != canonicalPath && r.URL.Path != "/" {
		target := canonicalPath
		if r.URL.RawQuery != "" {
			target += "?" + r.URL.RawQuery
		}
		http.Redirect(w, r, target, http.StatusMovedPermanently)
		return
	}
	environment := "live"
	if r.URL.Query().Get("preview") == "sandbox" {
		environment = "sandbox"
	}
	site, err := a.service.Site(r.Context(), environment, slug, locale)
	if err != nil {
		publicError(w, r, err)
		return
	}
	if !site.Installed {
		http.Error(w, "Storefront is not configured", 503)
		return
	}
	if kind == "docs" && document != "" {
		resolved, e := a.service.ResolveDocumentSlug(r.Context(), site.Product.ID, document)
		if e != nil {
			publicError(w, r, e)
			return
		}
		if resolved != document {
			target := publicPath(locale, "docs", slug, resolved)
			if r.URL.RawQuery != "" {
				target += "?" + r.URL.RawQuery
			}
			http.Redirect(w, r, target, http.StatusMovedPermanently)
			return
		}
	}
	seo, err := a.service.PublicSEOMetadata(r.Context(), site, kind, document)
	if err != nil {
		publicError(w, r, err)
		return
	}
	dir := "ltr"
	if locale == "ar" || locale == "ur" {
		dir = "rtl"
	}
	view := publicPageView{Site: site, SEO: seo, GEOEnabled: a.service.PublicGEOEnabled(r.Context()), Kind: kind, Language: locale, Dir: dir, Home: publicPath(locale, "home", "", ""), Plans: []publicPlan{}, Links: []publicLink{}}
	if site.Product != nil {
		view.ProductURL, view.DownloadURL, view.DocsURL = publicPath(locale, "product", site.Product.Slug, ""), publicPath(locale, "download", site.Product.Slug, ""), publicPath(locale, "docs", site.Product.Slug, "")
		view.Documents = productDocuments(site, locale, site.Product.Slug)
		if kind == "docs" && document != "" {
			for _, d := range view.Documents {
				if d.Key == document {
					view.DocumentTitle, view.DocumentBody = d.Title, d.Body
				}
			}
			if view.DocumentTitle == "" {
				http.NotFound(w, r)
				return
			}
			view.DocumentHTML = template.HTML(app.RenderDocumentMarkdown(view.DocumentBody))
			view.DocHeadings = app.DocumentHeadings(view.DocumentBody)
		}
		for _, plan := range site.Plans {
			view.Plans = append(view.Plans, publicPlanCard(site.Product.Slug, plan))
		}
	}
	// Only advertise translations whose actual public content is ready.
	for _, candidate := range site.SupportedLocales {
		other := site
		if candidate.Code != locale {
			other, err = a.service.Site(r.Context(), "live", slug, candidate.Code)
			if err != nil {
				publicError(w, r, err)
				return
			}
		}
		metadata, e := a.service.PublicSEOMetadata(r.Context(), other, kind, document)
		if e != nil {
			publicError(w, r, e)
			return
		}
		if metadata.NoIndex || metadata.Canonical != a.service.PublicURL()+publicPath(candidate.Code, kind, slug, document) {
			continue
		}
		view.Links = append(view.Links, publicLink{Name: candidate.Name, Locale: candidate.Code, URL: a.service.PublicURL() + publicPath(candidate.Code, kind, slug, document)})
	}
	if !view.SEO.NoIndex {
		w.Header().Del("X-Robots-Tag")
	}
	if kind == "home" || (site.Product != nil && kind == "product") {
		offers := []map[string]any{}
		if site.Product != nil && kind == "product" {
			for _, plan := range site.Plans {
				if plan.AllowPurchase && !plan.PreviewOnly {
					amount, _, _ := publicPrice(plan)
					offers = append(offers, map[string]any{"@type": "Offer", "name": plan.Name, "priceCurrency": plan.Currency, "price": publicAmount(amount, plan.Currency), "availability": "https://schema.org/InStock", "url": view.SEO.Canonical})
				}
			}
		}
		if raw := a.service.PublicJSONLD(r.Context(), site, view.SEO, kind, offers); raw != "" {
			view.JSONLD = template.JS(raw)
		}
	}
	tmpl, csp := loadPublicTemplate()
	var body bytes.Buffer
	if err := tmpl.ExecuteTemplate(&body, "public.html", view); err != nil {
		http.Error(w, "Page unavailable", 500)
		return
	}
	w.Header().Set("Content-Security-Policy", csp)
	if environment != "sandbox" {
		sum := sha256.Sum256(body.Bytes())
		etag := `"` + hex.EncodeToString(sum[:16]) + `"`
		w.Header().Set("Cache-Control", "public, max-age=60, stale-while-revalidate=300")
		w.Header().Set("ETag", etag)
		if (r.Method == http.MethodGet || r.Method == http.MethodHead) && etagMatches(r.Header.Get("If-None-Match"), etag) {
			w.WriteHeader(http.StatusNotModified)
			return
		}
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write(body.Bytes())
}

func publicAmount(amount int64, currency string) string {
	exp := 2
	switch currency {
	case "JPY", "KRW", "VND", "CLP", "ISK":
		exp = 0
	case "BHD", "JOD", "KWD", "OMR", "TND":
		exp = 3
	}
	div := int64(1)
	for range exp {
		div *= 10
	}
	if exp == 0 {
		return fmt.Sprint(amount)
	}
	return fmt.Sprintf("%d.%0*d", amount/div, exp, amount%div)
}

func publicError(w http.ResponseWriter, r *http.Request, err error) {
	var business *app.Error
	if errors.As(err, &business) && business.Status == 404 {
		http.NotFound(w, r)
		return
	}
	http.Error(w, "Storefront temporarily unavailable", http.StatusServiceUnavailable)
}

type sitemapURL struct {
	Loc        string             `xml:"loc"`
	Alternates []sitemapAlternate `xml:"xhtml:link,omitempty"`
}
type sitemapAlternate struct {
	Rel    string `xml:"rel,attr"`
	Locale string `xml:"hreflang,attr"`
	Href   string `xml:"href,attr"`
}
type sitemapDocument struct {
	XMLName   xml.Name     `xml:"urlset"`
	Namespace string       `xml:"xmlns,attr"`
	XHTML     string       `xml:"xmlns:xhtml,attr"`
	URLs      []sitemapURL `xml:"url"`
}

func (a *application) publicSitemap(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Robots-Tag", "noindex")
	if a.service == nil {
		http.Error(w, "Storefront unavailable", 503)
		return
	}
	base, err := a.service.Site(r.Context(), "live", "", "")
	if err != nil || !base.Installed {
		http.Error(w, "Storefront unavailable", 503)
		return
	}
	if a.service.PublicURL() == "" {
		http.Error(w, "Public URL is not configured", 503)
		return
	}
	groups := map[string][]sitemapURL{}
	for _, locale := range base.SupportedLocales {
		for _, slug := range append([]string{""}, publicProductSlugs(base)...) {
			site, e := a.service.Site(r.Context(), "live", slug, locale.Code)
			if e != nil {
				publicError(w, r, e)
				return
			}
			pages := []struct{ kind, document string }{{"home", ""}}
			if slug != "" {
				pages = []struct{ kind, document string }{{"product", ""}}
				if site.Product != nil && len(site.Product.Downloads) > 0 {
					pages = append(pages, struct{ kind, document string }{"download", ""})
				}
				docs := productDocuments(site, locale.Code, slug)
				if len(docs) > 0 {
					pages = append(pages, struct{ kind, document string }{"docs", ""})
					for _, d := range docs {
						pages = append(pages, struct{ kind, document string }{"docs", d.Key})
					}
				}
			}
			for _, page := range pages {
				metadata, e := a.service.PublicSEOMetadata(r.Context(), site, page.kind, page.document)
				if e != nil {
					publicError(w, r, e)
					return
				}
				if metadata.NoIndex {
					continue
				}
				loc := a.service.PublicURL() + publicPath(locale.Code, page.kind, slug, page.document)
				if metadata.Canonical != loc {
					continue
				}
				key := slug + "|" + page.kind + "|" + page.document
				groups[key] = append(groups[key], sitemapURL{Loc: loc, Alternates: []sitemapAlternate{{Rel: "alternate", Locale: locale.Code, Href: loc}}})
			}
		}
	}
	doc := sitemapDocument{Namespace: "http://www.sitemaps.org/schemas/sitemap/0.9", XHTML: "http://www.w3.org/1999/xhtml"}
	keys := []string{}
	for key := range groups {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		links := []sitemapAlternate{}
		for _, row := range groups[key] {
			links = append(links, row.Alternates...)
		}
		for _, row := range groups[key] {
			row.Alternates = links
			doc.URLs = append(doc.URLs, row)
		}
	}
	if len(doc.URLs) > 50000 {
		http.Error(w, "Sitemap exceeds the supported size", 503)
		return
	}
	raw, err := xml.MarshalIndent(doc, "", "  ")
	if err != nil {
		http.Error(w, "Sitemap unavailable", 503)
		return
	}
	payload := append([]byte(xml.Header), raw...)
	sum := sha256.Sum256(payload)
	etag := `"` + hex.EncodeToString(sum[:16]) + `"`
	w.Header().Set("Cache-Control", "public, max-age=900")
	w.Header().Set("ETag", etag)
	if (r.Method == http.MethodGet || r.Method == http.MethodHead) && etagMatches(r.Header.Get("If-None-Match"), etag) {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	w.Header().Set("Content-Type", "application/xml; charset=utf-8")
	_, _ = w.Write(payload)
}

func publicProductSlugs(site app.SiteView) []string {
	out := []string{}
	for _, p := range site.Products {
		out = append(out, p.Slug)
	}
	return out
}
