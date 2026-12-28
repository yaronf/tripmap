package httpserver

import (
	"crypto/subtle"
	"net/http"
)

// originSecretHeader is added by CloudFront (infra/edge.yaml), which overwrites
// any value the viewer sends.
const originSecretHeader = "X-Tripmap-Origin-Secret"

// requireOrigin rejects requests that did not come through CloudFront. An empty
// secret disables the check (local dev, and EC2, where the security group does it).
func requireOrigin(secret string, next http.Handler) http.Handler {
	if secret == "" {
		return next
	}
	want := []byte(secret)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if subtle.ConstantTimeCompare([]byte(r.Header.Get(originSecretHeader)), want) != 1 {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		r.Header.Del(originSecretHeader)
		next.ServeHTTP(w, r)
	})
}
