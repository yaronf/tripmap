package httpserver

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/yaronf/tripmap/internal/store"
)

func TestRequireOrigin(t *testing.T) {
	for _, tc := range []struct {
		name, secret, header string
		want                 int
	}{
		{"disabled", "", "", http.StatusOK},
		{"missing", "s3cret", "", http.StatusForbidden},
		{"wrong", "s3cret", "nope", http.StatusForbidden},
		{"right", "s3cret", "s3cret", http.StatusOK},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := New(Config{AgentBearerToken: "x", MaxYAMLBytes: 1024, RouteMode: "straight", OriginSecret: tc.secret}, store.NewMem())
			req := httptest.NewRequest(http.MethodGet, "/health", nil)
			if tc.header != "" {
				req.Header.Set(originSecretHeader, tc.header)
			}
			rec := httptest.NewRecorder()
			srv.Handler().ServeHTTP(rec, req)
			if rec.Code != tc.want {
				t.Fatalf("code=%d want %d", rec.Code, tc.want)
			}
		})
	}
}
