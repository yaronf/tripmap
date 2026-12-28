package itinerary

import (
	"strings"
	"testing"
)

func TestUnitsFromTripName(t *testing.T) {
	for name, want := range map[string]string{
		"New Zealand 2026":         "km",
		"Netherlands 2026":         "km",
		"Two weeks away":           "km",
		"Join us in Spain":         "km",
		"New South Wales 2027":     "km",
		"Belarus and Russia":       "km",
		"USA West Coast":           "mi",
		"US road trip":             "mi",
		"U.S. parks":               "mi",
		"United States 2027":       "mi",
		"UK 2027":                  "mi",
		"scotland in spring":       "mi",
		"Wales":                    "mi",
		"Northern Ireland weekend": "mi",
	} {
		if got := (Trip{Trip: name}).Settings().Units; got != want {
			t.Errorf("%q: got %s, want %s", name, got, want)
		}
	}
	if got := (Trip{Trip: "Scotland", Units: "km"}).Settings().Units; got != "km" {
		t.Errorf("explicit units ignored: %s", got)
	}
}

func TestApplySettings(t *testing.T) {
	trip := Trip{Trip: "UK 2027"}
	if s := trip.Settings(); s.Clock != "24h" || s.Units != "mi" || s.MapView != nil {
		t.Fatalf("defaults: %+v", s)
	}
	apply := func(body string) {
		t.Helper()
		if err := ApplySettingsJSON(&trip, []byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	apply(`{"clock":"12h","units":"km"}`)
	apply(`{"map_view":{"lat":0,"lon":-3,"zoom":6}}`)
	if s := trip.Settings(); s.Clock != "12h" || s.Units != "km" || s.MapView == nil || s.MapView.Lon != -3 {
		t.Fatalf("after updates: %+v", s)
	}
	apply(`{"reset":["units","map_view"]}`)
	if s := trip.Settings(); s.Clock != "12h" || s.Units != "mi" || s.MapView != nil {
		t.Fatalf("after reset: %+v", s)
	}
	apply(`{"lodging_search":{"provider":"booking.com"}}`)
	if s := trip.Settings(); s.LodgingSearch == nil || s.LodgingSearch.Adults != 2 || s.LodgingSearch.Rooms != 1 {
		t.Fatalf("lodging defaults: %+v", s.LodgingSearch)
	}
	apply(`{"lodging_search":{"adults":3}}`)
	if trip.LodgingSearch == nil || trip.LodgingSearch.Adults != 3 || trip.LodgingSearch.Rooms != 1 {
		t.Fatalf("lodging adults: %+v", trip.LodgingSearch)
	}
	apply(`{"reset":["lodging_search"]}`)
	if trip.LodgingSearch != nil || trip.Settings().LodgingSearch != nil {
		t.Fatalf("lodging reset: %+v", trip.LodgingSearch)
	}
}

func TestApplySettingsRejects(t *testing.T) {
	for _, body := range []string{
		`{}`, `{"clock":"24"}`, `{"units":"miles"}`, `{"reset":["title"]}`, `{"title":"X"}`,
		`{"map_view":{"lat":-41,"zoom":5}}`, `{"map_view":{"lat":-41,"lon":173,"zoom":40}}`,
		`{"lodging_search":{}}`, `{"lodging_search":{"adults":3}}`,
		`{"lodging_search":{"provider":"expedia"}}`, `{"lodging_search":{"provider":"booking.com","adults":0}}`,
		`{"lodging_search":{"provider":"none","adults":2}}`,
	} {
		trip := Trip{Trip: "T", Clock: "12h"}
		if err := ApplySettingsJSON(&trip, []byte(body)); err == nil {
			t.Errorf("%s: want error", body)
		}
		if trip.Clock != "12h" || trip.Units != "" || trip.MapView != nil {
			t.Errorf("%s: trip changed despite error: %+v", body, trip)
		}
	}
	bad := Trip{Trip: "T", Units: "miles", Days: []Day{{Day: 1, Title: "D"}}, Places: map[string]Place{"a": {Title: "A"}}}
	if err := ValidateBasic(bad); err == nil || !strings.Contains(err.Error(), "units") {
		t.Errorf("ValidateBasic: %v", err)
	}
}
