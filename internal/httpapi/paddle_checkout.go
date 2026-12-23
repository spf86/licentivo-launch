package httpapi

import (
	"html/template"
	"net/http"
)

func (a *application) registerPaddleCheckout(mux *http.ServeMux) {
	raw, err := assets.ReadFile("web/paddle-checkout.html")
	if err != nil {
		panic(err)
	}
	v := versionPage(raw, buildAssetCatalog(), false)
	page := template.Must(template.New("paddle-checkout.html").Parse(string(v.body)))
	mux.HandleFunc("GET /pay/paddle/{account}", a.limited("paddle-checkout", 30, func(w http.ResponseWriter, r *http.Request) {
		if a.service == nil {
			http.Error(w, "Service unavailable", 503)
			return
		}
		view, err := a.service.PaddleCheckout(r.Context(), r.PathValue("account"), r.URL.Query().Get("_ptxn"))
		if err != nil {
			apiFail(w, r, err)
			return
		}
		// Paddle's overlay is isolated to this payment page; the rest of the
		// application keeps its strict, self-only content security policy.
		w.Header().Set("Permissions-Policy", `camera=(), microphone=(), geolocation=(), usb=(), payment=(self "https://buy.paddle.com" "https://sandbox-buy.paddle.com")`)
		w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'self' https://cdn.paddle.com; style-src 'self' 'unsafe-inline'; connect-src 'self' https://*.paddle.com; frame-src https://buy.paddle.com https://sandbox-buy.paddle.com; img-src 'self' data: https://*.paddle.com; base-uri 'none'; frame-ancestors 'none'; form-action 'self'")
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_ = page.Execute(w, view)
	}))
}
