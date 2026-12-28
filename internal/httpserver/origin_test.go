package httpserver

import (
	"net/http"
	"net/http/httptest"
	"strings"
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

// The Lambda adapter reaches tripmapd over loopback while keeping the public Host.
func TestMCPBehindLoopbackProxy(t *testing.T) {
	srv := New(Config{AgentBearerToken: "tok", MaxYAMLBytes: 1024, RouteMode: "straight", OriginSecret: "s3cret"}, store.NewMem())
	ts := httptest.NewServer(srv.Handler()) // listens on 127.0.0.1
	defer ts.Close()

	req, err := http.NewRequest(http.MethodPost, ts.URL+"/mcp", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{}}`))
	if err != nil {
		t.Fatal(err)
	}
	req.Host = "abc.lambda-url.eu-central-1.on.aws"
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	req.Header.Set("Authorization", "Bearer tok")
	req.Header.Set(originSecretHeader, "s3cret")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("status=%d", res.StatusCode)
	}
}
