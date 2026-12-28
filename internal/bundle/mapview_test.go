package bundle

import (
	"strings"
	"testing"

	"github.com/yaronf/tripmap/internal/itinerary"
)

func stampedIndex(t *testing.T, tripJSON string) string {
	t.Helper()
	raw, _, ok := ViewerShell("index.html")
	if !ok {
		t.Fatal("no embedded index.html")
	}
	out, err := StampIndexFromTripJSON(raw, []byte(tripJSON))
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}

func TestOpeningViewDerivedFromStops(t *testing.T) {
	// No map_view, as in bundles stored before the setting existed.
	page := stampedIndex(t, `{"title":"NZ","days":[
		{"stops":[{"lat":-36.85,"lon":174.76},{"lat":0,"lon":0}]},
		{"stops":[{"lat":-46.9,"lon":168.13}]}]}`)
	if !strings.Contains(page, `<div id="map" data-opening-bounds="-46.9,168.13,-36.85,174.76" class="map"`) {
		t.Fatal("missing bounds of the trip's stops")
	}
}

func TestOpeningViewOverride(t *testing.T) {
	page := stampedIndex(t, `{"title":"NZ","map_view":{"lat":-41,"lon":173.5,"zoom":5},
		"days":[{"stops":[{"lat":-36.85,"lon":174.76}]}]}`)
	if !strings.Contains(page, `data-opening-view="-41,173.5,5"`) || strings.Contains(page, "data-opening-bounds") {
		t.Fatal("map_view should replace the derived bounds")
	}
}

func TestOpeningViewWithoutStops(t *testing.T) {
	if page := stampedIndex(t, `{"title":"Empty","days":[]}`); strings.Contains(page, "data-opening-") {
		t.Fatal("no stops: want no opening attributes")
	}
}

func TestStopBoundsAcrossDateLine(t *testing.T) {
	tj := TripJSON{Days: []DayJSON{{Stops: []StopJSON{{Lat: -18, Lon: 178}, {Lat: -14, Lon: -172}}}}}
	if s, w, n, e, ok := stopBounds(tj); !ok || s != -18 || w != 178 || n != -14 || e != 188 {
		t.Fatalf("got %v %v %v %v %v", s, w, n, e, ok)
	}
}

func TestBuildCarriesMapView(t *testing.T) {
	tj := newTripJSON(itinerary.Trip{Trip: "T", MapView: &itinerary.MapView{Lat: 1, Lon: 2, Zoom: 3}}, "t", "km")
	if tj.MapView == nil || tj.MapView.Zoom != 3 {
		t.Fatalf("map_view = %+v", tj.MapView)
	}
}
