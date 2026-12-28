package httpserver

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestUpdateTripSettings(t *testing.T) {
	srv, st := testServer(t)
	call := func(method, path, key, body string) (int, string) {
		t.Helper()
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+srv.cfg.AgentBearerToken)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json, text/event-stream")
		if key != "" {
			req.Header.Set("Idempotency-Key", key)
		}
		rec := httptest.NewRecorder()
		srv.Handler().ServeHTTP(rec, req)
		return rec.Code, rec.Body.String()
	}
	tripJSON := func() string {
		t.Helper()
		b, _, err := st.GetBundleObject(t.Context(), "uk", "trip.json")
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}

	doc := "schema_version: 2\ntrip: UK 2027\nplaces:\n  a: {title: A, lat: 51.5, lon: -0.1, type: overnight}\n" +
		"  b: {title: B, lat: 52.2, lon: 0.1, type: overnight}\ndays:\n  - {day: 1, title: D, route: [{place: a}, {place: b}]}\n"
	create, _ := json.Marshal(map[string]string{"id": "uk", "yaml": doc})
	if code, body := call(http.MethodPost, "/api/agent/trips", "s-create", string(create)); code != http.StatusCreated {
		t.Fatalf("create: %d %s", code, body)
	}
	if tj := tripJSON(); !strings.Contains(tj, `"units": "mi"`) || !strings.Contains(tj, `"clock": "24h"`) {
		t.Fatalf("defaults missing from trip.json: %s", tj)
	}

	const path = "/api/agent/trips/uk/settings"
	code, body := call(http.MethodPatch, path, "s-1", `{"clock":"12h","units":"km"}`)
	if code != http.StatusOK || !strings.Contains(body, `"settings":{"clock":"12h","units":"km"}`) {
		t.Fatalf("update: %d %s", code, body)
	}
	if tj := tripJSON(); !strings.Contains(tj, `"units": "km"`) || !strings.Contains(tj, `"clock": "12h"`) {
		t.Fatalf("update missing from trip.json: %s", tj)
	}
	if code, body := call(http.MethodGet, "/api/agent/trips/uk", "", ""); code != http.StatusOK || !strings.Contains(body, `"settings":{"clock":"12h","units":"km"}`) {
		t.Fatalf("getTrip: %d %s", code, body)
	}
	if code, body := call(http.MethodPatch, path, "s-2", `{"units":"miles"}`); code != http.StatusBadRequest {
		t.Fatalf("bad units: %d %s", code, body)
	}
	code, body = call(http.MethodPatch, path, "s-3", `{"lodging_search":{"provider":"booking.com","adults":3}}`)
	if code != http.StatusOK || !strings.Contains(body, `"lodging_search":{"provider":"booking.com","adults":3,"rooms":1}`) {
		t.Fatalf("lodging on: %d %s", code, body)
	}
	if code, body := call(http.MethodGet, "/api/agent/trips/uk", "", ""); code != http.StatusOK || !strings.Contains(body, `"adults":3`) {
		t.Fatalf("getTrip lodging: %d %s", code, body)
	}
	code, body = call(http.MethodPatch, path, "s-4", `{"reset":["lodging_search"]}`)
	if code != http.StatusOK || strings.Contains(body, `"lodging_search"`) {
		t.Fatalf("lodging reset: %d %s", code, body)
	}
	if _, body := call(http.MethodPost, "/mcp", "", `{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{}}`); !strings.Contains(body, `"updateTripSettings"`) {
		t.Fatalf("MCP does not list updateTripSettings: %s", body)
	}
}
