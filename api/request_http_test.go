package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestValidateHTTPRequest(t *testing.T) {
	ok := httptest.NewRequest(http.MethodGet, "/api/agent/trips/smoke-trip/yaml?scope=day&day=2", nil)
	if err := ValidateHTTPRequest(ok, nil); err != nil {
		t.Fatalf("valid yaml query: %v", err)
	}

	badScope := httptest.NewRequest(http.MethodGet, "/api/agent/trips/smoke-trip/yaml?scope=nearby", nil)
	if err := ValidateHTTPRequest(badScope, nil); err == nil || !strings.Contains(err.Error(), "scope") {
		t.Fatalf("bad scope: %v", err)
	}

	badDay := httptest.NewRequest(http.MethodGet, "/api/agent/trips/smoke-trip/yaml?scope=day&day=0", nil)
	if err := ValidateHTTPRequest(badDay, nil); err == nil || !strings.Contains(err.Error(), "day") {
		t.Fatalf("bad day: %v", err)
	}

	badID := httptest.NewRequest(http.MethodGet, "/api/agent/trips/BadID", nil)
	if err := ValidateHTTPRequest(badID, nil); err == nil || !strings.Contains(err.Error(), "id") {
		t.Fatalf("bad id: %v", err)
	}

	patch := httptest.NewRequest(http.MethodPatch, "/api/agent/trips/smoke-trip", strings.NewReader(`{"days":{"1":{"surprise":true}}}`))
	patch.Header.Set("Content-Type", "application/json")
	patch.Header.Set("Idempotency-Key", "patch-1")
	if err := ValidateHTTPRequest(patch, []byte(`{"days":{"1":{"surprise":true}}}`)); err == nil || !strings.Contains(err.Error(), "DayPatch") {
		t.Fatalf("bad patch: %v", err)
	}

	missingKey := httptest.NewRequest(http.MethodPatch, "/api/agent/trips/smoke-trip", strings.NewReader(`{"update_day":{"day":1,"title":"X"}}`))
	missingKey.Header.Set("Content-Type", "application/json")
	if err := ValidateHTTPRequest(missingKey, []byte(`{"update_day":{"day":1,"title":"X"}}`)); err == nil || !strings.Contains(err.Error(), "Idempotency-Key") {
		t.Fatalf("missing key: %v", err)
	}

	yamlPut := httptest.NewRequest(http.MethodPut, "/api/agent/trips/smoke-trip/yaml", strings.NewReader("trip: T\n"))
	yamlPut.Header.Set("Content-Type", "application/yaml")
	yamlPut.Header.Set("Idempotency-Key", "put-1")
	if err := ValidateHTTPRequest(yamlPut, []byte("trip: T\n")); err != nil {
		t.Fatalf("yaml put: %v", err)
	}
}
