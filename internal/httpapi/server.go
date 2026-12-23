package httpapi

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"embed"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"mime"
	"net/http"
	"net/netip"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"licentivo-launch/internal/app"
	"licentivo-launch/internal/storage"
)

//go:embed web/*
var assets embed.FS

const baseCSP = "default-src 'none'; style-src 'self'; script-src 'self'; connect-src 'self'; img-src 'self' data: blob:; media-src 'self'; base-uri 'none'; frame-ancestors 'none'; form-action 'self'"
const defaultPermissionsPolicy = "camera=(), microphone=(), geolocation=(), usb=(), payment=()"

type assetEntry struct {
	etag        string
	etagGz      string
	version     string
	contentType string
	gz          []byte
}

type versionedHTML struct {
	body []byte
	csp  string
}

var (
	assetCatalogOnce sync.Once
	assetCatalogMap  map[string]assetEntry
	versionedIndex   versionedHTML
	assetRefPattern  = regexp.MustCompile(`(href|src)="/assets/([^"?#]+)"`)
)

func compressibleAsset(name string) bool {
	switch strings.ToLower(path.Ext(name)) {
	case ".js", ".css", ".json", ".svg", ".html", ".txt":
		return true
	default:
		return false
	}
}

func assetContentType(name string) string {
	switch strings.ToLower(path.Ext(name)) {
	case ".js", ".mjs":
		return "text/javascript; charset=utf-8"
	case ".css":
		return "text/css; charset=utf-8"
	case ".json":
		return "application/json; charset=utf-8"
	case ".svg":
		return "image/svg+xml"
	case ".html":
		return "text/html; charset=utf-8"
	default:
		if ct := mime.TypeByExtension(path.Ext(name)); ct != "" {
			return ct
		}
		return "application/octet-stream"
	}
}

func buildAssetCatalog() map[string]assetEntry {
	assetCatalogOnce.Do(func() {
		webFS, err := fs.Sub(assets, "web")
		if err != nil {
			panic(err)
		}
		table := map[string]assetEntry{}
		_ = fs.WalkDir(webFS, ".", func(name string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return nil
			}
			raw, readErr := fs.ReadFile(webFS, name)
			if readErr != nil {
				return nil
			}
			sum := sha256.Sum256(raw)
			digest := hex.EncodeToString(sum[:16])
			entry := assetEntry{
				etag:        `"` + digest + `"`,
				etagGz:      `"` + digest + `-gz"`,
				version:     digest[:12],
				contentType: assetContentType(name),
			}
			if compressibleAsset(name) && len(raw) >= 512 {
				var buf bytes.Buffer
				if zw, gzErr := gzip.NewWriterLevel(&buf, gzip.BestCompression); gzErr == nil {
					_, _ = zw.Write(raw)
					if zw.Close() == nil && buf.Len() < len(raw)*9/10 {
						entry.gz = buf.Bytes()
					}
				}
			}
			table[name] = entry
			return nil
		})
		assetCatalogMap = table
		if indexRaw, readErr := assets.ReadFile("web/index.html"); readErr == nil {
			versionedIndex = versionPage(indexRaw, table, true)
		}
	})
	return assetCatalogMap
}

func versionPage(raw []byte, table map[string]assetEntry, includeImportMap bool) versionedHTML {
	rewritten := assetRefPattern.ReplaceAllFunc(raw, func(match []byte) []byte {
		sub := assetRefPattern.FindSubmatch(match)
		if len(sub) == 3 {
			if entry, ok := table[string(sub[2])]; ok {
				return []byte(fmt.Sprintf(`%s="/assets/%s?v=%s"`, sub[1], sub[2], entry.version))
			}
		}
		return match
	})
	if !includeImportMap {
		return versionedHTML{body: rewritten, csp: baseCSP}
	}
	imports := make(map[string]string)
	for name, entry := range table {
		if strings.HasSuffix(name, ".js") {
			imports["/assets/"+name] = "/assets/" + name + "?v=" + entry.version
		}
	}
	importMapJSON, _ := json.Marshal(map[string]any{"imports": imports})
	sum := sha256.Sum256(importMapJSON)
	tag := []byte(`<script type="importmap">` + string(importMapJSON) + `</script>` + "\n  ")
	rewritten = bytes.Replace(rewritten, []byte(`<script type="module"`), append(tag, `<script type="module"`...), 1)
	csp := strings.Replace(baseCSP, "script-src 'self'", "script-src 'self' 'sha256-"+base64.StdEncoding.EncodeToString(sum[:])+"'", 1)
	return versionedHTML{body: rewritten, csp: csp}
}

func acceptsGzip(r *http.Request) bool {
	header := r.Header.Get("Accept-Encoding")
	if header == "" {
		return false
	}
	for _, part := range strings.Split(header, ",") {
		part = strings.TrimSpace(part)
		name, params, _ := strings.Cut(part, ";")
		if strings.EqualFold(strings.TrimSpace(name), "gzip") {
			for _, param := range strings.Split(params, ";") {
				k, v, ok := strings.Cut(strings.TrimSpace(param), "=")
				if ok && strings.EqualFold(strings.TrimSpace(k), "q") && strings.TrimSpace(v) == "0" {
					return false
				}
			}
			return true
		}
	}
	return false
}

func etagMatches(header, target string) bool {
	if header == "" || target == "" {
		return false
	}
	for _, part := range strings.Split(header, ",") {
		candidate := strings.TrimSpace(part)
		candidate = strings.TrimPrefix(candidate, "W/")
		if candidate == "*" || candidate == target {
			return true
		}
	}
	return false
}

type Options struct {
	Version           string
	Logger            *slog.Logger
	Ready             func(context.Context) error
	App               *app.Service
	PublicURL         string
	PublicURLProvider func() string
	SecureCookies     bool
	TrustedProxies    []netip.Prefix
}

func Handler(options Options) http.Handler {
	if options.Logger == nil {
		options.Logger = slog.Default()
	}
	mux := http.NewServeMux()
	publicURLProvider := options.PublicURLProvider
	if publicURLProvider == nil {
		publicURLProvider = func() string { return options.PublicURL }
	}
	application := &application{
		service:            options.App,
		publicURL:          publicURLProvider,
		forceSecureCookies: options.SecureCookies,
		trustedProxies:     options.TrustedProxies,
	}
	application.register(mux)
	application.registerDocuments(mux)
	application.registerAI(mux)
	application.registerSalesSEO(mux)
	application.registerPaddleCheckout(mux)
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		respond(w, r, http.StatusOK, map[string]any{"status": "ok"})
	})
	mux.HandleFunc("GET /readyz", func(w http.ResponseWriter, r *http.Request) {
		if !application.limiter.allow("readyz|"+rateKey(application.clientIP(r)), 120, time.Minute) {
			w.Header().Set("Retry-After", "60")
			respond(w, r, http.StatusTooManyRequests, map[string]any{"status": "rate_limited", "code": "RATE_LIMITED"})
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		err := storage.ErrNotConfigured
		if options.Ready != nil {
			err = options.Ready(ctx)
		}
		if err != nil {
			code := "DATABASE_UNAVAILABLE"
			if errors.Is(err, storage.ErrNotConfigured) {
				code = "DATABASE_NOT_CONFIGURED"
			}
			if errors.Is(err, storage.ErrSchema) {
				code = "DATABASE_SCHEMA_NOT_READY"
			}
			respond(w, r, http.StatusServiceUnavailable, map[string]any{"status": "not_ready", "code": code})
			return
		}
		respond(w, r, http.StatusOK, map[string]any{"status": "ready"})
	})
	mux.HandleFunc("GET /api/v1/system/status", func(w http.ResponseWriter, r *http.Request) {
		respond(w, r, http.StatusOK, map[string]any{
			"product": "Licentivo Launch", "version": options.Version, "phase": "local-development",
			"sales_enabled": false, "sandbox_checkout_implemented": true, "implemented": []string{"health", "gorm_models", "embedded_web", "setup", "accounts", "catalog", "payments", "renewal", "upgrade", "refunds", "devices", "encrypted_backup"},
		})
	})
	webFS, err := fs.Sub(assets, "web")
	if err != nil {
		panic(err)
	}
	catalog := buildAssetCatalog()
	fileServer := http.StripPrefix("/assets/", http.FileServerFS(webFS))
	mux.HandleFunc("GET /assets/", func(w http.ResponseWriter, r *http.Request) {
		clean := strings.TrimPrefix(path.Clean("/"+strings.TrimPrefix(r.URL.Path, "/assets/")), "/")
		entry, ok := catalog[clean]
		if !ok {
			fileServer.ServeHTTP(w, r)
			return
		}
		h := w.Header()
		if r.URL.Query().Get("v") == entry.version {
			h.Set("Cache-Control", "public, max-age=31536000, immutable")
		} else {
			h.Set("Cache-Control", "public, max-age=300, must-revalidate")
		}
		h.Set("Vary", "Accept-Encoding")
		useGzip := entry.gz != nil && r.Header.Get("Range") == "" && acceptsGzip(r)
		targetETag := entry.etag
		if useGzip {
			targetETag = entry.etagGz
		}
		h.Set("ETag", targetETag)
		if (r.Method == http.MethodGet || r.Method == http.MethodHead) && etagMatches(r.Header.Get("If-None-Match"), targetETag) {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		if useGzip {
			h.Set("Content-Type", entry.contentType)
			h.Set("Content-Encoding", "gzip")
			h.Set("Content-Length", strconv.Itoa(len(entry.gz)))
			if r.Method != http.MethodHead {
				_, _ = w.Write(entry.gz)
			}
			return
		}
		fileServer.ServeHTTP(w, r)
	})
	pageHandler := func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" && application.service != nil {
			if !application.limiter.allow("storefront|"+rateKey(application.clientIP(r)), 180, time.Minute) {
				w.Header().Set("Retry-After", "60")
				http.Error(w, "Too many requests", http.StatusTooManyRequests)
				return
			}
			installed, sourceLocale, err := application.service.StorefrontEntry(r.Context())
			if err == nil && installed {
				r.SetPathValue("locale", sourceLocale)
				application.publicStorefront(w, r)
				return
			}
		}
		w.Header().Set("X-Robots-Tag", "noindex")
		if len(versionedIndex.body) == 0 {
			http.Error(w, "页面暂不可用", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Security-Policy", versionedIndex.csp)
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write(versionedIndex.body)
	}
	for _, routePath := range []string{"GET /{$}", "GET /account", "GET /admin", "GET /setup"} {
		mux.HandleFunc(routePath, pageHandler)
	}
	return requestBoundary(mux, options.Logger, publicURLProvider)
}

func respond(w http.ResponseWriter, r *http.Request, status int, data any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{"data": data, "request_id": w.Header().Get("X-Request-ID")})
}

type statusRecorder struct {
	http.ResponseWriter
	status      int
	bytes       int64
	wroteHeader bool
}

func (s *statusRecorder) WriteHeader(code int) {
	if !s.wroteHeader {
		s.status = code
		s.wroteHeader = true
	}
	s.ResponseWriter.WriteHeader(code)
}

func (s *statusRecorder) Write(b []byte) (int, error) {
	if !s.wroteHeader {
		s.WriteHeader(http.StatusOK)
	}
	n, err := s.ResponseWriter.Write(b)
	s.bytes += int64(n)
	return n, err
}

func (s *statusRecorder) Unwrap() http.ResponseWriter { return s.ResponseWriter }

func (s *statusRecorder) Flush() {
	if f, ok := s.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

type requestLoggerKey struct{}

func loggerFrom(ctx context.Context) *slog.Logger {
	if l, ok := ctx.Value(requestLoggerKey{}).(*slog.Logger); ok && l != nil {
		return l
	}
	return slog.Default()
}

func requestBoundary(next http.Handler, logger *slog.Logger, publicURL func() string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var id [16]byte
		if _, err := rand.Read(id[:]); err != nil {
			http.Error(w, "服务暂不可用", 503)
			return
		}
		requestID := hex.EncodeToString(id[:])
		w.Header().Set("X-Request-ID", requestID)
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Permissions-Policy", defaultPermissionsPolicy)
		w.Header().Set("Content-Security-Policy", baseCSP)
		if publicURL != nil && strings.HasPrefix(publicURL(), "https://") && r.TLS != nil {
			w.Header().Set("Strict-Transport-Security", "max-age=300")
		}
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		reqLog := logger.With("request_id", requestID)
		req := r.WithContext(context.WithValue(r.Context(), requestLoggerKey{}, reqLog))
		start := time.Now()
		defer func() {
			if recovered := recover(); recovered != nil {
				if recovered == http.ErrAbortHandler {
					panic(recovered)
				}
				// Intentionally exclude panic text, URL/query, cookies and headers;
				// retain only the Go source file basename and line for diagnostics.
				reqLog.Error("request failed", "location", panicLocation())
				if !rec.wroteHeader {
					respond(rec, req, 500, map[string]any{"code": "INTERNAL_ERROR", "message": "服务暂不可用"})
				}
			}
			pattern := req.Pattern
			if pattern == "" {
				pattern = "unmatched"
			}
			level := slog.LevelDebug
			if rec.status >= 500 {
				level = slog.LevelWarn
			} else if rec.status >= 400 {
				level = slog.LevelInfo
			}
			reqLog.Log(req.Context(), level, "http_request", "method", req.Method, "pattern", pattern, "status", rec.status, "duration_ms", time.Since(start).Milliseconds(), "bytes", rec.bytes)
		}()
		next.ServeHTTP(rec, req)
	})
}

func panicLocation() string {
	var pcs [12]uintptr
	n := runtime.Callers(3, pcs[:])
	frames := runtime.CallersFrames(pcs[:n])
	for {
		frame, more := frames.Next()
		if frame.File != "" && !strings.Contains(frame.File, "runtime/") && filepath.Base(frame.File) != "server.go" {
			return fmt.Sprintf("%s:%d", filepath.Base(frame.File), frame.Line)
		}
		if !more {
			break
		}
	}
	return "unknown"
}
