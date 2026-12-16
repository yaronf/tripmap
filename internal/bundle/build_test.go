package bundle

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yaronf/tripmap/internal/itinerary"
	"github.com/yaronf/tripmap/internal/routebuild"
)

func TestBuildTripBundleStraight(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "bundle")

	km := 19.4
	trip := itinerary.Trip{
		Trip:        "Test Trip",
		Description: "desc",
		Places: map[string]itinerary.Place{
			"a": {Title: "A", Type: "overnight", Lat: 1, Lon: 2},
			"b": {Title: "B", Type: "overnight", Lat: 3, Lon: 4},
			"trail": {
				Title: "Trail", Type: "trailhead", Lat: 5, Lon: 6,
				Info: &itinerary.PlaceInfo{
					Links: []itinerary.PlaceLink{{Type: "alltrails", Title: "AllTrails", URL: "https://example.com"}},
					Stats: &itinerary.PlaceStats{DistanceKm: &km, Duration: "7h"},
				},
			},
			"hut": {Title: "Hut", Type: "hut", Lat: 7, Lon: 8},
		},
		Days: []itinerary.Day{
			{
				Day: 1, Title: "Start",
				Route: []itinerary.Stop{
					{Place: "a"},
					{Place: "b"},
				},
			},
			{
				Day: 2, Title: "Hike", Hike: true,
				Route: []itinerary.Stop{
					{Place: "trail"},
					{Place: "hut"},
				},
			},
		},
	}

	err := Build(context.Background(), trip, "test", "itineraries", out, routebuild.RouteOptions{Mode: "straight", Units: "km", CoordPrecision: 6})
	if err != nil {
		t.Fatalf("Build: %v", err)
	}

	tripPath := filepath.Join(out, "trip.json")
	b, err := os.ReadFile(tripPath)
	if err != nil {
		t.Fatalf("read trip.json: %v", err)
	}
	var tj TripJSON
	if err := json.Unmarshal(b, &tj); err != nil {
		t.Fatalf("parse trip.json: %v", err)
	}
	if tj.Title != "Test Trip" || len(tj.Days) != 2 {
		t.Fatalf("trip.json = %+v", tj)
	}
	if tj.Days[1].Kind != "hike" {
		t.Fatalf("day2 kind = %q", tj.Days[1].Kind)
	}
	foundInfo := false
	for _, s := range tj.Days[1].Stops {
		if s.Place == "trail" && s.Info != nil && len(s.Info.Links) == 1 {
			foundInfo = true
		}
	}
	if !foundInfo {
		t.Fatalf("expected trail info in day2 stops: %+v", tj.Days[1].Stops)
	}

	index := filepath.Join(out, "index.html")
	ib, err := os.ReadFile(index)
	if err != nil {
		t.Fatalf("index.html: %v", err)
	}
	if !strings.Contains(string(ib), "app.js") {
		t.Fatalf("index.html missing viewer assets")
	}

	sw, err := os.ReadFile(filepath.Join(out, "sw.js"))
	if err != nil {
		t.Fatalf("sw.js: %v", err)
	}
	assertServiceWorkerSkipsMutations(t, string(sw), "test")
}

func TestServiceWorkerJSSkipsMutations(t *testing.T) {
	sw, err := ServiceWorkerJS(TripJSON{
		ID: "nz-4weeks",
		Days: []DayJSON{{
			Day: 1, Geo: "geo/day-01.json",
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	assertServiceWorkerSkipsMutations(t, string(sw), "nz-4weeks")
}

func assertServiceWorkerSkipsMutations(t *testing.T, sw, id string) {
	t.Helper()
	if !strings.Contains(sw, `tripmap-`+id+`-v45`) {
		t.Fatalf("cache version missing in %s", sw[:min(200, len(sw))])
	}
	if !strings.Contains(sw, `e.request.method !== "GET"`) {
		t.Fatal("service worker must leave POST/PUT to the browser")
	}
	if strings.Contains(sw, `/api/chat`) {
		t.Fatal("service worker must not intercept /api/chat")
	}
	if !strings.Contains(sw, `redirect: "error"`) {
		t.Fatal("precache must fail on login redirects instead of caching HTML as icons")
	}
	if !strings.Contains(sw, `url.pathname.includes("/icons/")`) {
		t.Fatal("stop icons must be network-first")
	}
}

func TestBuildBookingSearchForUnbookedStay(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "bundle")
	trip := itinerary.Trip{
		Trip:  "Stay",
		Start: "2026-11-10",
		LodgingSearch: &itinerary.LodgingSearch{
			Provider: "booking.com",
			Adults:   2,
			Rooms:    1,
		},
		Places: map[string]itinerary.Place{
			"a": {Title: "A", Type: "overnight", Lat: 1, Lon: 2},
			"b": {Title: "B Town", Type: "overnight", Lat: -45.03, Lon: 168.66},
			"c": {
				Title: "C Booked", Type: "overnight", Lat: 3, Lon: 4,
				Booking: &itinerary.PlaceBooking{Kind: "lodging", Name: "C Hotel", Nights: 1, CheckIn: "2026-11-12", CheckOut: "2026-11-13"},
			},
		},
		Days: []itinerary.Day{
			{Day: 1, Title: "To B", Route: []itinerary.Stop{{Place: "a"}, {Place: "b"}}},
			{Day: 2, Title: "Stay B", Route: []itinerary.Stop{{Place: "b"}}},
			{Day: 3, Title: "To C", Route: []itinerary.Stop{{Place: "b"}, {Place: "c"}}},
		},
	}
	if err := Build(context.Background(), trip, "stay", "", out, routebuild.RouteOptions{Mode: "straight"}); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(out, "trip.json"))
	if err != nil {
		t.Fatal(err)
	}
	var tj TripJSON
	if err := json.Unmarshal(b, &tj); err != nil {
		t.Fatal(err)
	}
	var evening *StopJSON
	for i := range tj.Days[0].Stops {
		s := &tj.Days[0].Stops[i]
		if s.Place == "b" && s.Type == "overnight" {
			evening = s
			break
		}
	}
	if evening == nil {
		t.Fatalf("missing evening B: %+v", tj.Days[0].Stops)
	}
	if evening.Nights != 2 {
		t.Fatalf("nights=%d want 2", evening.Nights)
	}
	if evening.BookingSearchURL == "" || !strings.Contains(evening.BookingSearchURL, "booking.com") {
		t.Fatalf("search url %q", evening.BookingSearchURL)
	}
	if !strings.Contains(evening.BookingSearchURL, "checkin=2026-11-10") || !strings.Contains(evening.BookingSearchURL, "checkout=2026-11-12") {
		t.Fatalf("dates in %q", evening.BookingSearchURL)
	}

	if evening.StayPhase != "arrive" {
		t.Fatalf("first night stay_phase=%q", evening.StayPhase)
	}
	// Second night at B: continue phase, no search link.
	var night2 *StopJSON
	for i := range tj.Days[1].Stops {
		s := &tj.Days[1].Stops[i]
		if s.Place == "b" && s.Type == "overnight" {
			night2 = s
			break
		}
	}
	if night2 == nil || night2.BookingSearchURL != "" || night2.StayPhase != "continue" {
		t.Fatalf("second night should be continue without search: %+v", night2)
	}

	var booked *StopJSON
	for i := range tj.Days[2].Stops {
		s := &tj.Days[2].Stops[i]
		if s.Place == "c" && s.Type == "overnight" {
			booked = s
			break
		}
	}
	if booked == nil || booked.Booking == nil || booked.BookingSearchURL != "" {
		t.Fatalf("booked stop = %+v", booked)
	}
}

func TestBuildBookingSearchDisabledWithoutConfig(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "bundle")
	trip := itinerary.Trip{
		Trip:  "Stay",
		Start: "2026-11-10",
		Places: map[string]itinerary.Place{
			"a": {Title: "A", Type: "overnight", Lat: 1, Lon: 2},
			"b": {Title: "B", Type: "overnight", Lat: 3, Lon: 4},
		},
		Days: []itinerary.Day{
			{Day: 1, Title: "To B", Route: []itinerary.Stop{{Place: "a"}, {Place: "b"}}},
		},
	}
	if err := Build(context.Background(), trip, "stay", "", out, routebuild.RouteOptions{Mode: "straight"}); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(out, "trip.json"))
	if err != nil {
		t.Fatal(err)
	}
	var tj TripJSON
	if err := json.Unmarshal(b, &tj); err != nil {
		t.Fatal(err)
	}
	for _, s := range tj.Days[0].Stops {
		if s.BookingSearchURL != "" {
			t.Fatalf("expected no search url without lodging_search, got %+v", s)
		}
	}
}
