package main

import (
	"net/http"
	"path"
	"strings"
)

func publicReads(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Path
		if r.Method != "GET" || r.ContentLength != 0 || len(r.TransferEncoding) > 0 {
			apiError(w, 405, "Bodyless GET required")
			return
		}
		if path.Clean(p) != p || r.URL.RawPath != "" || strings.Contains(p, "\\") {
			http.NotFound(w, r)
			return
		}
		switch strings.SplitN(strings.TrimPrefix(p, "/api/"), "/", 2)[0] {
		case "underlyings", "research", "markets", "balances", "status", "capabilities", "signals", "intelligence", "liquidity":
			if !strings.HasPrefix(p, "/api/") {
				http.NotFound(w, r)
				return
			}
		default:
			if p != "/healthz" && p != "/readyz" {
				http.NotFound(w, r)
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}
