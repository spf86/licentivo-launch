package httpapi

import (
	"bytes"
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"hash/maphash"
	"io"
	"mime"
	"net"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"sync"
	"time"

	"licentivo-launch/internal/app"
	"licentivo-launch/internal/security"
)

type application struct {
	service            *app.Service
	publicURL          func() string
	forceSecureCookies bool
	trustedProxies     []netip.Prefix
	limiter            limiter
}
type endpoint func(http.ResponseWriter, *http.Request, app.Principal) (any, error)
const (
	limiterShards     = 64
	limiterShardCap   = 4096
	limiterSampleSize = 16
)

type window struct {
	count int
	max   int
	until time.Time
}

type limiterShard struct {
	mu    sync.Mutex
	items map[string]window
}

type limiter struct {
	once   sync.Once
	seed   maphash.Seed
	shards [limiterShards]limiterShard
}

func (l *limiter) shard(key string) *limiterShard {
	l.once.Do(func() { l.seed = maphash.MakeSeed() })
	return &l.shards[maphash.String(l.seed, key)%limiterShards]
}

func (s *limiterShard) evictOne(at time.Time) bool {
	victim := ""
	var oldest time.Time
	sampled := 0
	for candidate, entry := range s.items {
		if !entry.until.After(at) {
			delete(s.items, candidate)
			return true
		}
		if entry.count < entry.max && (victim == "" || entry.until.Before(oldest)) {
			victim, oldest = candidate, entry.until
		}
		if sampled++; sampled >= limiterSampleSize {
			break
		}
	}
	if victim == "" {
		return false
	}
	delete(s.items, victim)
	return true
}

func (l *limiter) allow(key string, max int, period time.Duration) bool {
	s := l.shard(key)
	at := time.Now()
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.items == nil {
		s.items = make(map[string]window)
	}
	v, exists := s.items[key]
	if !exists || !v.until.After(at) {
		if !exists && len(s.items) >= limiterShardCap && !s.evictOne(at) {
			// All sampled entries are actively rate-limited; keep them blocked
			// while avoiding false-positive denial on a fresh client.
			return true
		}
		v = window{max: max, until: at.Add(period)}
	}
	v.max = max
	if v.count >= max {
		s.items[key] = v
		return false
	}
	v.count++
	s.items[key] = v
	return true
}

func (l *limiter) exceeded(key string, max int) bool {
	s := l.shard(key)
	at := time.Now()
	s.mu.Lock()
	defer s.mu.Unlock()
	v, ok := s.items[key]
	return ok && v.until.After(at) && v.count >= max
}

func rateKey(ip string) string {
	addr, err := netip.ParseAddr(ip)
	if err != nil {
		return ip
	}
	addr = addr.Unmap()
	if addr.Is4() {
		return addr.String()
	}
	if prefix, err := addr.Prefix(64); err == nil {
		return prefix.String()
	}
	return addr.String()
}

func (a *application) limited(name string, limit int, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !a.limiter.allow(name+"|"+rateKey(a.clientIP(r)), limit, time.Minute) {
			w.Header().Set("Retry-After", "60")
			w.Header().Set("Cache-Control", "no-store")
			http.Error(w, "Too many requests", http.StatusTooManyRequests)
			return
		}
		next(w, r)
	}
}

func extendDeadlines(w http.ResponseWriter, read, write time.Duration) {
	rc := http.NewResponseController(w)
	at := time.Now()
	if read > 0 {
		_ = rc.SetReadDeadline(at.Add(read))
	}
	if write > 0 {
		_ = rc.SetWriteDeadline(at.Add(write))
	}
}

func downloadWriteBudget(size int64) time.Duration {
	if size <= 0 {
		return 10 * time.Minute
	}
	d := 2*time.Minute + time.Duration(size/(64<<10))*time.Second
	return min(d, 2*time.Hour)
}

func (a *application) isTrustedProxy(addr netip.Addr) bool {
	addr = addr.Unmap()
	for _, prefix := range a.trustedProxies {
		if prefix.Contains(addr) {
			return true
		}
	}
	return false
}

func (a *application) clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil || host == "" {
		host = strings.TrimSpace(r.RemoteAddr)
	}
	remoteAddr, err := netip.ParseAddr(host)
	if err != nil {
		return host
	}
	remoteAddr = remoteAddr.Unmap()
	if len(a.trustedProxies) == 0 || !a.isTrustedProxy(remoteAddr) {
		return remoteAddr.String()
	}
	headers := r.Header.Values("X-Forwarded-For")
	for i := len(headers) - 1; i >= 0; i-- {
		parts := strings.Split(headers[i], ",")
		for j := len(parts) - 1; j >= 0; j-- {
			raw := strings.TrimSpace(parts[j])
			if raw == "" {
				continue
			}
			candidate, err := netip.ParseAddr(raw)
			if err != nil {
				return remoteAddr.String()
			}
			candidate = candidate.Unmap()
			if !a.isTrustedProxy(candidate) {
				return candidate.String()
			}
		}
	}
	if realIP := strings.TrimSpace(r.Header.Get("X-Real-IP")); realIP != "" {
		if candidate, err := netip.ParseAddr(realIP); err == nil {
			candidate = candidate.Unmap()
			if !a.isTrustedProxy(candidate) {
				return candidate.String()
			}
		}
	}
	return remoteAddr.String()
}

func (a *application) route(mux *http.ServeMux, pattern string, authenticated bool, limit int, fn endpoint) {
	mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
		if a.service == nil {
			apiFail(w, r, &app.Error{Status: 503, Code: "DATABASE_REQUIRED", Message: "请先配置数据库和主密钥并重启服务"})
			return
		}
		if r.Method != "GET" && r.Method != "HEAD" {
			if origin := r.Header.Get("Origin"); origin != "" && origin != a.publicURL() {
				apiFail(w, r, app.ErrForbidden)
				return
			}
			if r.Header.Get("Sec-Fetch-Site") == "cross-site" {
				apiFail(w, r, app.ErrForbidden)
				return
			}
		}
		if limit > 0 {
			host := rateKey(a.clientIP(r))
			if !a.limiter.allow(pattern+"|"+host, limit, time.Minute) {
				w.Header().Set("Retry-After", "60")
				apiFail(w, r, &app.Error{Status: 429, Code: "RATE_LIMITED", Message: "操作过于频繁，请稍后重试"})
				return
			}
		}
		var p app.Principal
		if authenticated {
			var token, kind string
			if header := r.Header.Get("Authorization"); strings.HasPrefix(header, "Bearer ") {
				token, kind = strings.TrimPrefix(header, "Bearer "), "desktop"
			} else if cookie, err := r.Cookie("launch_session"); err == nil {
				token, kind = cookie.Value, "website"
			}
			// Revocation must remain available to previously issued sessions
			// after the merchant turns off HTTP test access.
			if kind == "desktop" && pattern != "POST /api/v1/auth/logout" {
				if err := a.service.RequireSDKTransport(r.Context(), "sandbox"); err != nil {
					apiFail(w, r, err)
					return
				}
			}
			var err error
			p, err = a.service.Authenticate(r.Context(), token, kind)
			if err != nil {
				apiFail(w, r, err)
				return
			}
			if kind == "website" && r.Method != "GET" && r.Method != "HEAD" {
				csrf := r.Header.Get("X-CSRF-Token")
				if len(csrf) != 43 || subtle.ConstantTimeCompare(security.Digest(csrf), p.Session.CSRFHash) != 1 {
					apiFail(w, r, &app.Error{Status: 403, Code: "CSRF_INVALID", Message: "页面会话已变化，请刷新后重试"})
					return
				}
			}
			if p.User.PasswordChangeRequired && pattern != "GET /api/v1/me" && pattern != "POST /api/v1/me/password" && pattern != "POST /api/v1/auth/logout" {
				apiFail(w, r, &app.Error{Status: 403, Code: "PASSWORD_CHANGE_REQUIRED", Message: "请先修改初始密码再使用管理功能"})
				return
			}
		}
		result, err := fn(w, r, p)
		if err != nil {
			apiFail(w, r, err)
			return
		}
		if r.Method != "GET" && r.Method != "HEAD" && (strings.Contains(pattern, " /api/v1/admin/") || pattern == "POST /api/v1/setup") {
			a.service.InvalidatePublicCache()
		}
		if raw, ok := result.(app.PaymentWebhookResponse); ok {
			for name, values := range raw.Header {
				for _, value := range values {
					w.Header().Add(name, value)
				}
			}
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			_, _ = w.Write(raw.Body)
			return
		}
		if file, ok := result.(app.AIArtifactDownload); ok {
			disposition := "attachment"
			if r.URL.Query().Get("preview") == "1" && (strings.HasPrefix(file.MIME, "image/") || file.MIME == "video/mp4") {
				disposition = "inline"
			}
			w.Header().Set("Content-Type", file.MIME)
			w.Header().Set("Content-Disposition", mime.FormatMediaType(disposition, map[string]string{"filename": file.Filename}))
			http.ServeContent(w, r, file.Filename, time.Time{}, bytes.NewReader(file.Data))
			return
		}
		respond(w, r, 200, result)
	})
}

func input(w http.ResponseWriter, r *http.Request, out any) error {
	return inputLimit(w, r, out, 64<<10)
}

func inputLimit(w http.ResponseWriter, r *http.Request, out any, limit int64) error {
	typeName, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || typeName != "application/json" {
		return &app.Error{Status: 415, Code: "JSON_REQUIRED", Message: "请求必须使用 JSON 格式"}
	}
	r.Body = http.MaxBytesReader(w, r.Body, limit)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(out); err != nil {
		return app.ErrInvalid
	}
	if err := decoder.Decode(&struct{}{}); err != io.EOF {
		return app.ErrInvalid
	}
	return nil
}

func apiFail(w http.ResponseWriter, r *http.Request, err error) {
	var business *app.Error
	if !errors.As(err, &business) {
		loggerFrom(r.Context()).Warn("unclassified api error", "type", fmt.Sprintf("%T", err), "canceled", errors.Is(err, context.Canceled), "deadline", errors.Is(err, context.DeadlineExceeded))
		business = &app.Error{Status: 503, Code: "SERVICE_UNAVAILABLE", Message: "服务暂不可用，请稍后重试"}
	} else if business.Status >= 500 {
		loggerFrom(r.Context()).Warn("service error", "code", business.Code, "status", business.Status)
	}
	if business.Code == "ENTITLEMENT_PENDING" {
		w.Header().Set("Retry-After", "3")
	}
	if business.RetryAfter > 0 {
		w.Header().Set("Retry-After", strconv.Itoa(business.RetryAfter))
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(business.Status)
	_ = json.NewEncoder(w).Encode(map[string]any{"error": map[string]string{"code": business.Code, "message": business.Message}, "request_id": w.Header().Get("X-Request-ID")})
}

func (a *application) cookie(w http.ResponseWriter, name, value string, expires time.Time, httpOnly bool) {
	maxAge := int(time.Until(expires).Seconds())
	if value == "" {
		maxAge = -1
	}
	secure := a.forceSecureCookies || strings.HasPrefix(a.publicURL(), "https://")
	http.SetCookie(w, &http.Cookie{Name: name, Value: value, Path: "/", HttpOnly: httpOnly, Secure: secure, SameSite: http.SameSiteLaxMode, Expires: expires, MaxAge: maxAge})
}

func requestLocale(r *http.Request) string {
	if locale := r.URL.Query().Get("locale"); locale != "" {
		return locale
	}
	return r.Header.Get("Accept-Language")
}

func (a *application) register(mux *http.ServeMux) {
	a.registerExpiryReminders(mux)
	a.registerCommerce(mux)
	a.registerIntegration(mux)
	mux.HandleFunc("GET /api/v1/product-document-images/{id}", func(w http.ResponseWriter, r *http.Request) {
		if a.service == nil {
			apiFail(w, r, &app.Error{Status: 503, Code: "DATABASE_REQUIRED", Message: "请先配置数据库和主密钥并重启服务"})
			return
		}
		host := rateKey(a.clientIP(r))
		if !a.limiter.allow("product-document-image|"+host, 240, time.Minute) {
			w.Header().Set("Retry-After", "60")
			apiFail(w, r, &app.Error{Status: 429, Code: "RATE_LIMITED", Message: "图片请求过于频繁，请稍后重试"})
			return
		}
		image, err := a.service.OpenProductDocumentImage(r.Context(), r.PathValue("id"))
		staffImage := false
		if err != nil {
			if cookie, e := r.Cookie("launch_session"); e == nil {
				if principal, e := a.service.Authenticate(r.Context(), cookie.Value, "website"); e == nil && principal.CanManage() {
					image, err = a.service.OpenStaffDocumentImage(r.Context(), principal, r.PathValue("id"))
					staffImage = err == nil
				}
			}
		}
		if err != nil {
			apiFail(w, r, err)
			return
		}
		defer image.File.Close()
		w.Header().Set("Content-Type", image.ContentType)
		w.Header().Set("Content-Disposition", mime.FormatMediaType("inline", map[string]string{"filename": image.Name}))
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		if staffImage {
			w.Header().Set("Cache-Control", "private, no-store")
			w.Header().Set("X-Robots-Tag", "noindex")
		}
		extendDeadlines(w, 0, 5*time.Minute)
		http.ServeContent(w, r, image.Name, image.UpdatedAt, image.File)
	})
	mux.HandleFunc("GET /api/v1/downloads/{id}/{name}", func(w http.ResponseWriter, r *http.Request) {
		if a.service == nil {
			apiFail(w, r, &app.Error{Status: 503, Code: "DATABASE_REQUIRED", Message: "请先配置数据库和主密钥并重启服务"})
			return
		}
		host := rateKey(a.clientIP(r))
		if !a.limiter.allow("product-download|"+host, 120, time.Minute) {
			w.Header().Set("Retry-After", "60")
			apiFail(w, r, &app.Error{Status: 429, Code: "RATE_LIMITED", Message: "下载请求过于频繁，请稍后重试"})
			return
		}
		download, err := a.service.OpenProductDownload(r.Context(), r.PathValue("id"))
		if err != nil {
			apiFail(w, r, err)
			return
		}
		defer download.File.Close()
		if st, statErr := download.File.Stat(); statErr == nil {
			extendDeadlines(w, 0, downloadWriteBudget(st.Size()))
		} else {
			extendDeadlines(w, 0, 30*time.Minute)
		}
		contentType := download.ContentType
		if contentType == "" {
			contentType = "application/octet-stream"
		}
		w.Header().Set("Content-Type", contentType)
		w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": download.Name}))
		http.ServeContent(w, r, download.Name, download.UpdatedAt, download.File)
	})
	accepted := map[string]any{"accepted": true, "message": "如信息有效，邮件会发送至该地址，请检查收件箱"}
	a.route(mux, "GET /api/v1/site", false, 180, func(w http.ResponseWriter, r *http.Request, p app.Principal) (any, error) {
		env := r.URL.Query().Get("environment")
		if env == "" {
			env = "live"
		}
		return a.service.Site(r.Context(), env, r.URL.Query().Get("product"), requestLocale(r))
	})
	a.route(mux, "POST /api/v1/setup", false, 5, func(w http.ResponseWriter, r *http.Request, p app.Principal) (any, error) {
		var in app.BootstrapInput
		if err := input(w, r, &in); err != nil {
			return nil, err
		}
		return map[string]bool{"installed": true}, a.service.Bootstrap(r.Context(), in)
	})
	a.route(mux, "POST /api/v1/auth/register", false, 8, func(w http.ResponseWriter, r *http.Request, p app.Principal) (any, error) {
		var in struct {
			Email    string `json:"email"`
			Password string `json:"password"`
		}
		if err := input(w, r, &in); err != nil {
			return nil, err
		}
		return accepted, a.service.Register(r.Context(), in.Email, in.Password)
	})
	a.route(mux, "POST /api/v1/auth/login", false, 20, func(w http.ResponseWriter, r *http.Request, p app.Principal) (any, error) {
		var in struct {
			Email    string `json:"email"`
			Password string `json:"password"`
			Kind     string `json:"kind"`
		}
		if err := input(w, r, &in); err != nil {
			return nil, err
		}
		if in.Kind == "" {
			in.Kind = "website"
		}
		if in.Kind == "desktop" && r.Header.Get("Origin") != "" {
			return nil, app.ErrForbidden
		}
		if in.Kind == "desktop" {
			if err := a.service.RequireSDKTransport(r.Context(), "sandbox"); err != nil {
				return nil, err
			}
		}
		grant, err := a.service.Login(r.Context(), in.Email, in.Password, in.Kind)
		if err != nil {
			return nil, err
		}
		if in.Kind == "website" {
			a.cookie(w, "launch_session", grant.AccessToken, grant.ExpiresAt, true)
			a.cookie(w, "launch_csrf", grant.CSRFToken, grant.ExpiresAt, false)
			grant.AccessToken = ""
			grant.CSRFToken = ""
		}
		return grant, nil
	})
	a.route(mux, "POST /api/v1/auth/email", false, 5, func(w http.ResponseWriter, r *http.Request, p app.Principal) (any, error) {
		var in struct {
			Email string `json:"email"`
			Kind  string `json:"kind"`
		}
		if err := input(w, r, &in); err != nil {
			return nil, err
		}
		return accepted, a.service.RequestEmail(r.Context(), in.Email, in.Kind)
	})
	a.route(mux, "POST /api/v1/auth/complete-email", false, 20, func(w http.ResponseWriter, r *http.Request, p app.Principal) (any, error) {
		var in struct {
			Token    string `json:"token"`
			Password string `json:"password"`
		}
		if err := input(w, r, &in); err != nil {
			return nil, err
		}
		return map[string]bool{"completed": true}, a.service.CompleteEmail(r.Context(), in.Token, in.Password)
	})
	a.route(mux, "GET /api/v1/me", true, 0, func(w http.ResponseWriter, r *http.Request, p app.Principal) (any, error) {
		return map[string]any{"user": p.View(), "session_id": p.Session.ID}, nil
	})
	a.route(mux, "POST /api/v1/auth/logout", true, 0, func(w http.ResponseWriter, r *http.Request, p app.Principal) (any, error) {
		err := a.service.Logout(r.Context(), p)
		if err == nil {
			a.cookie(w, "launch_session", "", time.Unix(1, 0), true)
			a.cookie(w, "launch_csrf", "", time.Unix(1, 0), false)
		}
		return map[string]bool{"completed": true}, err
	})
	a.route(mux, "GET /api/v1/me/sessions", true, 0, func(w http.ResponseWriter, r *http.Request, p app.Principal) (any, error) {
		return a.service.Sessions(r.Context(), p)
	})
	a.route(mux, "DELETE /api/v1/me/sessions/{id}", true, 0, func(w http.ResponseWriter, r *http.Request, p app.Principal) (any, error) {
		return map[string]bool{"completed": true}, a.service.RevokeSession(r.Context(), p, r.PathValue("id"))
	})
	a.route(mux, "POST /api/v1/me/password", true, 5, func(w http.ResponseWriter, r *http.Request, p app.Principal) (any, error) {
		var in struct {
			Current string `json:"current_password"`
			New     string `json:"new_password"`
		}
		if err := input(w, r, &in); err != nil {
			return nil, err
		}
		return map[string]bool{"completed": true}, a.service.ChangePassword(r.Context(), p, in.Current, in.New)
	})
	a.route(mux, "POST /api/v1/me/email", true, 5, func(w http.ResponseWriter, r *http.Request, p app.Principal) (any, error) {
		var in struct {
			Email    string `json:"email"`
			Password string `json:"password"`
		}
		if err := input(w, r, &in); err != nil {
			return nil, err
		}
		return accepted, a.service.ChangeEmail(r.Context(), p, in.Email, in.Password)
	})
	a.route(mux, "GET /api/v1/me/orders", true, 0, func(w http.ResponseWriter, r *http.Request, p app.Principal) (any, error) {
		return a.service.Orders(r.Context(), p)
	})
	a.route(mux, "GET /api/v1/me/orders/search", true, 0, func(w http.ResponseWriter, r *http.Request, p app.Principal) (any, error) {
		limit, offset, err := listPagination(r)
		if err != nil {
			return nil, err
		}
		q := r.URL.Query()
		return a.service.SearchOrders(r.Context(), p, app.AdminOrderQuery{IdempotencyKey: q.Get("idempotency_key"), Query: q.Get("q"), Status: q.Get("status"), Environment: q.Get("environment"), Limit: limit, Offset: offset})
	})
	a.route(mux, "GET /api/v1/admin/dashboard", true, 0, func(w http.ResponseWriter, r *http.Request, p app.Principal) (any, error) {
		return a.service.Dashboard(r.Context(), p)
	})
	a.route(mux, "GET /api/v1/admin/readiness", true, 0, func(w http.ResponseWriter, r *http.Request, p app.Principal) (any, error) {
		return a.service.OperationalReadiness(r.Context(), p, "")
	})
	a.route(mux, "POST /api/v1/admin/readiness/check", true, 3, func(w http.ResponseWriter, r *http.Request, p app.Principal) (any, error) {
		var in struct {
			Key string `json:"key"`
		}
		if err := input(w, r, &in); err != nil {
			return nil, err
		}
		return a.service.OperationalReadiness(r.Context(), p, in.Key)
	})
	a.route(mux, "GET /api/v1/admin/catalog", true, 0, func(w http.ResponseWriter, r *http.Request, p app.Principal) (any, error) {
		return a.service.AdminCatalog(r.Context(), p)
	})
	a.route(mux, "PUT /api/v1/admin/brand", true, 0, func(w http.ResponseWriter, r *http.Request, p app.Principal) (any, error) {
		var in app.Brand
		if err := inputLimit(w, r, &in, 192<<10); err != nil {
			return nil, err
		}
		return in, a.service.SaveBrand(r.Context(), p, in)
	})
	a.route(mux, "PATCH /api/v1/admin/brand", true, 0, func(w http.ResponseWriter, r *http.Request, p app.Principal) (any, error) {
		var in app.BrandTextPatch
		if err := input(w, r, &in); err != nil {
			return nil, err
		}
		return map[string]bool{"saved": true}, a.service.UpdateBrandText(r.Context(), p, in)
	})
	a.route(mux, "PUT /api/v1/admin/product", true, 0, func(w http.ResponseWriter, r *http.Request, p app.Principal) (any, error) {
		var in app.ProductView
		if err := inputLimit(w, r, &in, 256<<10); err != nil {
			return nil, err
		}
		return a.service.SaveProduct(r.Context(), p, in)
	})
	a.route(mux, "PUT /api/v1/admin/products/{id}/downloads/{platform}", true, 0, func(w http.ResponseWriter, r *http.Request, p app.Principal) (any, error) {
		var in app.ProductDownloadInput
		if err := input(w, r, &in); err != nil {
			return nil, err
		}
		return a.service.SaveProductDownload(r.Context(), p, r.PathValue("id"), r.PathValue("platform"), in)
	})
	a.route(mux, "POST /api/v1/admin/products/{id}/downloads/{platform}", true, 0, func(w http.ResponseWriter, r *http.Request, p app.Principal) (any, error) {
		extendDeadlines(w, 30*time.Minute, 35*time.Minute)
		r.Body = http.MaxBytesReader(w, r.Body, app.MaxProductUploadSize+(2<<20))
		if err := r.ParseMultipartForm(32 << 20); err != nil {
			var tooLarge *http.MaxBytesError
			if errors.As(err, &tooLarge) {
				return nil, &app.Error{Status: 413, Code: "UPLOAD_TOO_LARGE", Message: "安装包不能超过 1 GB"}
			}
			return nil, app.ErrInvalid
		}
		if r.MultipartForm != nil {
			defer r.MultipartForm.RemoveAll()
		}
		file, header, err := r.FormFile("file")
		if err != nil {
			return nil, &app.Error{Status: 400, Code: "UPLOAD_REQUIRED", Message: "请选择要上传的安装包"}
		}
		defer file.Close()
		return a.service.SaveUploadedProductDownload(r.Context(), p, r.PathValue("id"), r.PathValue("platform"), r.FormValue("version"), header.Filename, file)
	})
	a.route(mux, "POST /api/v1/admin/products/{id}/document-images", true, 0, func(w http.ResponseWriter, r *http.Request, p app.Principal) (any, error) {
		extendDeadlines(w, 3*time.Minute, 3*time.Minute)
		r.Body = http.MaxBytesReader(w, r.Body, app.MaxProductDocumentImageSize+(1<<20))
		if err := r.ParseMultipartForm(10 << 20); err != nil {
			var tooLarge *http.MaxBytesError
			if errors.As(err, &tooLarge) {
				return nil, &app.Error{Status: 413, Code: "DOCUMENT_IMAGE_TOO_LARGE", Message: "文档图片不能超过 8 MB"}
			}
			return nil, app.ErrInvalid
		}
		if r.MultipartForm != nil {
			defer r.MultipartForm.RemoveAll()
		}
		file, header, err := r.FormFile("file")
		if err != nil {
			return nil, &app.Error{Status: 400, Code: "DOCUMENT_IMAGE_REQUIRED", Message: "请选择要插入的图片"}
		}
		defer file.Close()
		return a.service.SaveProductDocumentImage(r.Context(), p, r.PathValue("id"), header.Filename, file)
	})
	a.route(mux, "DELETE /api/v1/admin/products/{id}/downloads/{platform}", true, 0, func(w http.ResponseWriter, r *http.Request, p app.Principal) (any, error) {
		return map[string]bool{"deleted": true}, a.service.DeleteProductDownload(r.Context(), p, r.PathValue("id"), r.PathValue("platform"))
	})
	a.route(mux, "POST /api/v1/admin/products/{id}/default", true, 0, func(w http.ResponseWriter, r *http.Request, p app.Principal) (any, error) {
		return map[string]bool{"saved": true}, a.service.SetDefaultProduct(r.Context(), p, r.PathValue("id"))
	})
	a.route(mux, "POST /api/v1/admin/plans", true, 0, func(w http.ResponseWriter, r *http.Request, p app.Principal) (any, error) {
		var in app.PlanView
		if err := input(w, r, &in); err != nil {
			return nil, err
		}
		return a.service.SavePlan(r.Context(), p, in)
	})
	a.route(mux, "POST /api/v1/admin/plans/{id}/publish", true, 0, func(w http.ResponseWriter, r *http.Request, p app.Principal) (any, error) {
		var in struct {
			VersionID   string `json:"version_id"`
			Environment string `json:"environment"`
		}
		if err := input(w, r, &in); err != nil {
			return nil, err
		}
		return map[string]bool{"published": true}, a.service.PublishPlan(r.Context(), p, r.PathValue("id"), in.VersionID, in.Environment)
	})
	a.route(mux, "GET /api/v1/admin/plans/{id}/versions", true, 0, func(w http.ResponseWriter, r *http.Request, p app.Principal) (any, error) {
		return a.service.PlanVersions(r.Context(), p, r.PathValue("id"))
	})
	a.route(mux, "POST /api/v1/admin/plans/{id}/rollback", true, 5, func(w http.ResponseWriter, r *http.Request, p app.Principal) (any, error) {
		var in struct {
			VersionID   string `json:"version_id"`
			Environment string `json:"environment"`
		}
		if err := input(w, r, &in); err != nil {
			return nil, err
		}
		return map[string]bool{"rolled_back": true}, a.service.RollbackPlan(r.Context(), p, r.PathValue("id"), in.VersionID, in.Environment)
	})
	a.route(mux, "POST /api/v1/admin/plans/{id}/archive", true, 0, func(w http.ResponseWriter, r *http.Request, p app.Principal) (any, error) {
		return map[string]bool{"archived": true}, a.service.ArchivePlan(r.Context(), p, r.PathValue("id"))
	})
	a.route(mux, "GET /api/v1/admin/users", true, 0, func(w http.ResponseWriter, r *http.Request, p app.Principal) (any, error) {
		return a.service.Users(r.Context(), p, r.URL.Query().Get("q"))
	})
	a.route(mux, "GET /api/v1/admin/users/search", true, 0, func(w http.ResponseWriter, r *http.Request, p app.Principal) (any, error) {
		limit, offset, err := listPagination(r)
		if err != nil {
			return nil, err
		}
		return a.service.SearchUsers(r.Context(), p, app.UserQuery{Query: r.URL.Query().Get("q"), Status: r.URL.Query().Get("status"), Environment: r.URL.Query().Get("environment"), Limit: limit, Offset: offset})
	})
	a.route(mux, "GET /api/v1/admin/users/{id}/products", true, 0, func(w http.ResponseWriter, r *http.Request, p app.Principal) (any, error) {
		limit, offset, err := listPagination(r)
		if err != nil {
			return nil, err
		}
		return a.service.CustomerProducts(r.Context(), p, r.PathValue("id"), r.URL.Query().Get("environment"), limit, offset)
	})
	a.route(mux, "GET /api/v1/admin/users/{id}/orders", true, 0, func(w http.ResponseWriter, r *http.Request, p app.Principal) (any, error) {
		limit, offset, err := listPagination(r)
		if err != nil {
			return nil, err
		}
		return a.service.CustomerOrders(r.Context(), p, r.PathValue("id"), app.AdminOrderQuery{Query: r.URL.Query().Get("q"), Status: r.URL.Query().Get("status"), Environment: r.URL.Query().Get("environment"), Limit: limit, Offset: offset})
	})
	a.route(mux, "POST /api/v1/admin/users/{id}/status", true, 5, func(w http.ResponseWriter, r *http.Request, p app.Principal) (any, error) {
		var in struct {
			Status string `json:"status"`
			Reason string `json:"reason"`
		}
		if err := input(w, r, &in); err != nil {
			return nil, err
		}
		return map[string]bool{"completed": true}, a.service.SetUserStatus(r.Context(), p, r.PathValue("id"), in.Status, in.Reason)
	})
	a.route(mux, "GET /api/v1/admin/audit", true, 0, func(w http.ResponseWriter, r *http.Request, p app.Principal) (any, error) {
		return a.service.Audit(r.Context(), p)
	})
	a.route(mux, "POST /api/v1/admin/mail/retry", true, 5, func(w http.ResponseWriter, r *http.Request, p app.Principal) (any, error) {
		return map[string]bool{"completed": true}, a.service.RetryMail(r.Context(), p)
	})
	a.route(mux, "GET /api/v1/admin/mail/settings", true, 0, func(w http.ResponseWriter, r *http.Request, p app.Principal) (any, error) {
		return a.service.MailSettings(r.Context(), p)
	})
	a.route(mux, "POST /api/v1/admin/mail/settings", true, 5, func(w http.ResponseWriter, r *http.Request, p app.Principal) (any, error) {
		var in app.MailSettingsInput
		if err := input(w, r, &in); err != nil {
			return nil, err
		}
		return a.service.SaveMailSettings(r.Context(), p, in)
	})
	a.route(mux, "POST /api/v1/admin/mail/check", true, 3, func(w http.ResponseWriter, r *http.Request, p app.Principal) (any, error) {
		var in app.MailCheckInput
		if err := input(w, r, &in); err != nil {
			return nil, err
		}
		return a.service.CheckMail(r.Context(), p, in)
	})
	a.route(mux, "GET /api/v1/admin/tls/settings", true, 0, func(w http.ResponseWriter, r *http.Request, p app.Principal) (any, error) {
		return a.service.TLSSettings(r.Context(), p)
	})
	a.route(mux, "POST /api/v1/admin/tls/settings", true, 3, func(w http.ResponseWriter, r *http.Request, p app.Principal) (any, error) {
		var in app.TLSSettingsInput
		if err := inputLimit(w, r, &in, 512<<10); err != nil {
			return nil, err
		}
		return a.service.SaveTLSSettings(r.Context(), p, in)
	})
	a.route(mux, "GET /api/v1/admin/transport/settings", true, 0, func(w http.ResponseWriter, r *http.Request, p app.Principal) (any, error) {
		return a.service.TransportSettings(r.Context(), p)
	})
	a.route(mux, "POST /api/v1/admin/transport/settings", true, 3, func(w http.ResponseWriter, r *http.Request, p app.Principal) (any, error) {
		var in app.TransportSettingsInput
		if err := input(w, r, &in); err != nil {
			return nil, err
		}
		result, err := a.service.SaveTransportSettings(r.Context(), p, in)
		if err != nil {
			return nil, err
		}
		if session, cookieErr := r.Cookie("launch_session"); cookieErr == nil {
			a.cookie(w, "launch_session", session.Value, p.Session.ExpiresAt, true)
		}
		if csrf, cookieErr := r.Cookie("launch_csrf"); cookieErr == nil {
			a.cookie(w, "launch_csrf", csrf.Value, p.Session.ExpiresAt, false)
		}
		return result, nil
	})
	a.route(mux, "GET /api/v1/admin/translations", true, 0, func(w http.ResponseWriter, r *http.Request, p app.Principal) (any, error) {
		return a.service.TranslationStatus(r.Context(), p)
	})
	a.route(mux, "POST /api/v1/admin/translations", true, 5, func(w http.ResponseWriter, r *http.Request, p app.Principal) (any, error) {
		var in app.TranslationSettingsInput
		if err := input(w, r, &in); err != nil {
			return nil, err
		}
		return a.service.SaveTranslationSettings(r.Context(), p, in)
	})
	a.route(mux, "POST /api/v1/admin/translations/sync", true, 3, func(w http.ResponseWriter, r *http.Request, p app.Principal) (any, error) {
		return a.service.SyncTranslations(r.Context(), p)
	})
}
