package api

import (
	"strings"
	"testing"
)

func TestValidateRequestAcceptsPatchShapes(t *testing.T) {
	cases := []struct {
		schema string
		body   string
	}{
		{SchemaTripPatch, `{"update_day":{"day":1,"title":"Arrive"}}`},
		{SchemaTripPatch, `{"places":{"lodge":{"booking":null}}}`},
		{SchemaTripPatch, `{"places":{"lodge":{"booking":{"kind":"lodging","nights":2}}}}`},
		{SchemaTripPatch, `{"days":{"1":{"title":"Y","photo":"images/day.jpg"}}}`},
		{SchemaTripPatch, `{"upsert_stop":{"day":1,"list":"stops","place":"lodge"}}`},
		{SchemaTripPatch, `{"remove_stop":{"day":1,"place":"lodge"}}`},
		{SchemaTripPatch, `{"insert_day":{"after":0,"day":{"title":"New"}}}`},
		{SchemaReplaceDayRoutesRequest, `{"days":{"1":{"route":[{"place":"a","type":"overnight"}]}}}`},
		{SchemaTripSettingsUpdate, `{"clock":"12h"}`},
		{SchemaTripSettingsUpdate, `{"lodging_search":{"provider":"booking.com","adults":2}}`},
	}
	for _, tc := range cases {
		if err := ValidateRequest(tc.schema, []byte(tc.body)); err != nil {
			t.Errorf("%s %s: %v", tc.schema, tc.body, err)
		}
	}
}

func TestValidateRequestRejectsPatchShapes(t *testing.T) {
	cases := []struct {
		schema string
		body   string
		want   string
	}{
		{SchemaTripPatch, `{}`, "TripPatch"},
		{SchemaTripPatch, `{"update_day":{"day":1,"title":"X"},"not_a_real_op":true}`, "getSchema schemas.TripPatch"},
		{SchemaTripPatch, `{"days":{"1":{"title":"Y","surprise":1}}}`, "DayPatch"},
		{SchemaTripPatch, `{"days":{"01":{"title":"Y"}}}`, "TripPatch"},
		{SchemaTripPatch, `{"places":{"a":{"lat":999}}}`, "PlacePatch"},
		{SchemaTripPatch, `{"places":{"lodge":{"booking":{"kind":"hotel"}}}}`, "PlaceBooking"},
		{SchemaTripPatch, `{"upsert_stop":{"day":1,"place":"a"}}`, "UpsertStop"},
		{SchemaTripPatch, `{"remove_stop":{"day":1}}`, "RemoveStop"},
		{SchemaTripPatch, `{"insert_day":{"day":{}}}`, "InsertDay"},
		{SchemaReplaceDayRoutesRequest, `{"days":{"1":{"title":"X"}}}`, "ReplaceDayRoutesRequest"},
		{SchemaTripSettingsUpdate, `{"units":"miles"}`, "TripSettingsUpdate"},
		{SchemaTripSettingsUpdate, `{"lodging_search":{"provider":"booking"}}`, "TripSettingsUpdate"},
		{SchemaCreateTripRequest, `{"id":"Bad","yaml":"trip: T\n"}`, "CreateTripRequest"},
		{SchemaCreateTripRequest, `{"id":"ok","yaml":"trip: T\n","extra":true}`, "CreateTripRequest"},
		{SchemaRestoreRequest, `{"version_id":""}`, "RestoreRequest"},
		{SchemaRestoreRequest, `{"version_id":"v1","extra":true}`, "RestoreRequest"},
	}
	for _, tc := range cases {
		err := ValidateRequest(tc.schema, []byte(tc.body))
		if err == nil {
			t.Errorf("%s %s: want error", tc.schema, tc.body)
			continue
		}
		if !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s %s: error %q, want substring %q", tc.schema, tc.body, err, tc.want)
		}
	}
}
