package routebuild

import (
	"testing"

	"github.com/yaronf/tripmap/internal/itinerary"
)

func TestViewerDayStopsSamePlaceKeepsEveningOvernight(t *testing.T) {
	d := itinerary.Day{
		Day: 4, Title: "Explore",
		Route: []itinerary.Stop{
			{Place: "lodge", Name: "Lodge", Type: "overnight", Lat: 1, Lon: 1},
			{Place: "a", Name: "A", Type: "attraction", Lat: 2, Lon: 2},
			{Place: "b", Name: "B", Type: "attraction", Lat: 3, Lon: 3},
			{Place: "lodge", Name: "Lodge", Type: "overnight", Lat: 1, Lon: 1},
		},
	}
	got := ViewerDayStops(d)
	if len(got) < 4 {
		t.Fatalf("stops=%v", types(got))
	}
	if got[0].Type != "depart" || got[0].Place != "lodge" {
		t.Fatalf("want morning depart lodge, got %+v", got[0])
	}
	last := got[len(got)-1]
	if last.Type != "overnight" || last.Place != "lodge" {
		t.Fatalf("want evening overnight lodge, got %+v / %v", last, types(got))
	}
}

func TestViewerDayStopsTravelDayDepartAndOvernight(t *testing.T) {
	d := itinerary.Day{
		Day: 1,
		Route: []itinerary.Stop{
			{Place: "a", Name: "A", Type: "overnight", Lat: 1, Lon: 1},
			{Place: "b", Name: "B", Type: "overnight", Lat: 2, Lon: 2},
		},
	}
	got := ViewerDayStops(d)
	if len(got) != 2 || got[0].Type != "depart" || got[1].Type != "overnight" {
		t.Fatalf("got %v", types(got))
	}
}

func TestViewerDayStopsPureSamePlaceSingleOvernight(t *testing.T) {
	// overnight → overnight with nothing in between: one overnight row is enough.
	d := itinerary.Day{
		Day: 2,
		Route: []itinerary.Stop{
			{Place: "a", Name: "A", Type: "overnight", Lat: 1, Lon: 1},
			{Place: "a", Name: "A", Type: "overnight", Lat: 1, Lon: 1},
		},
	}
	got := ViewerDayStops(d)
	if len(got) != 1 || got[0].Type != "overnight" {
		t.Fatalf("got %v", types(got))
	}
}

func types(stops []itinerary.Stop) []string {
	out := make([]string, len(stops))
	for i, s := range stops {
		out[i] = s.Type + ":" + s.Place
	}
	return out
}
