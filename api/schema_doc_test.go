package api

import (
	"strings"
	"testing"
)

func TestAgentSchemaDocumentIncludesPlaceInfo(t *testing.T) {
	doc, err := AgentSchemaDocument()
	if err != nil {
		t.Fatal(err)
	}
	schemas, ok := doc["schemas"].(map[string]any)
	if !ok || schemas["PlaceInfo"] == nil || schemas["PlaceLogistics"] == nil || schemas["TripPatch"] == nil {
		t.Fatalf("schemas=%#v", doc["schemas"])
	}
	placeInfo, ok := schemas["PlaceInfo"].(map[string]any)
	if !ok {
		t.Fatalf("PlaceInfo type %T", schemas["PlaceInfo"])
	}
	if placeInfo["additionalProperties"] != false {
		t.Fatalf("PlaceInfo should set additionalProperties false: %#v", placeInfo["additionalProperties"])
	}
	props, _ := placeInfo["properties"].(map[string]any)
	if props["logistics"] == nil {
		t.Fatalf("PlaceInfo missing logistics: %#v", props)
	}
	pinOrder, _ := doc["pin_order"].(string)
	workaround, _ := doc["pin_order_workaround"].(string)
	if pinOrder == "" || workaround == "" {
		t.Fatalf("schema missing pin order guidance: %#v", doc)
	}
	if !strings.Contains(pinOrder, "skipping type via") || !strings.Contains(pinOrder, "appends every stops pin") {
		t.Fatalf("pin_order = %q", pinOrder)
	}
	if !strings.Contains(workaround, "on route, in that order") || !strings.Contains(workaround, "only in stops") {
		t.Fatalf("pin_order_workaround = %q", workaround)
	}
	if schemas["PlaceBooking"] == nil {
		t.Fatal("getSchema must include PlaceBooking so booking.$ref resolves")
	}
	if schemas["LodgingSearch"] == nil {
		t.Fatal("getSchema must include LodgingSearch")
	}
	policy, _ := doc["booking_policy"].(string)
	if !strings.Contains(policy, "booking.kind is lodging") {
		t.Fatalf("booking_policy = %q", policy)
	}
}
