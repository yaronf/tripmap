package itinerary

import (
	"strings"
	"testing"
)

func TestMapViewYAML(t *testing.T) {
	const doc = "schema_version: 2\ntrip: T\nmap_view: {lat: -41, lon: 173.5, zoom: 5}\n" +
		"places: {a: {title: A, lat: 1, lon: 2}}\ndays: [{day: 1, title: D, stops: [{place: a}]}]\n"
	trip, err := ParseYAML([]byte(doc))
	if err != nil {
		t.Fatal(err)
	}
	if err := ValidateBasic(trip); err != nil {
		t.Fatal(err)
	}
	out, err := MarshalYAML(trip)
	if err != nil {
		t.Fatal(err)
	}
	again, err := ParseYAML(out)
	if err != nil || again.MapView == nil || *again.MapView != (MapView{Lat: -41, Lon: 173.5, Zoom: 5}) {
		t.Fatalf("round trip: %+v, %v", again.MapView, err)
	}
	for _, bad := range []MapView{{Lat: 91, Zoom: 5}, {Lon: 200, Zoom: 5}, {}, {Zoom: 17}} {
		trip.MapView = &bad
		if err := ValidateBasic(trip); err == nil || !strings.Contains(err.Error(), "map_view") {
			t.Fatalf("%+v: want map_view error, got %v", bad, err)
		}
	}
}
