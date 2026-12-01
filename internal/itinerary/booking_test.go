package itinerary

import (
	"net/url"
	"strings"
	"testing"
)

func TestDerivedStayNights(t *testing.T) {
	days := []Day{
		{Day: 1, Route: []Stop{{Place: "a", Type: "overnight"}, {Place: "b", Type: "overnight"}}},
		{Day: 2, Route: []Stop{{Place: "b", Type: "overnight"}}}, // rest / same lodging
		{Day: 3, Route: []Stop{{Place: "b", Type: "overnight"}}},
		{Day: 4, Route: []Stop{{Place: "b", Type: "overnight"}, {Place: "c", Type: "overnight"}}},
	}
	if got := DerivedStayNights(days, 0); got != 3 {
		t.Fatalf("day0 nights=%d want 3", got)
	}
	if got := DerivedStayNights(days, 1); got != 2 {
		t.Fatalf("day1 nights=%d want 2", got)
	}
	if got := DerivedStayNights(days, 2); got != 1 {
		t.Fatalf("day2 nights=%d want 1", got)
	}
	if got := DerivedStayNights(days, 3); got != 1 {
		t.Fatalf("day3 nights=%d want 1", got)
	}
}

func TestBookingSearchURL(t *testing.T) {
	u, err := BookingSearchURL("Queenstown", -45.03, 168.66, "2026-11-10", 3, 2, 1)
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := url.Parse(u)
	if err != nil {
		t.Fatal(err)
	}
	if parsed.Host != "www.booking.com" {
		t.Fatalf("host %q", parsed.Host)
	}
	q := parsed.Query()
	if q.Get("ss") != "Queenstown" {
		t.Fatalf("ss=%q", q.Get("ss"))
	}
	if q.Get("checkin") != "2026-11-10" || q.Get("checkout") != "2026-11-13" {
		t.Fatalf("dates %s → %s", q.Get("checkin"), q.Get("checkout"))
	}
	if q.Get("group_adults") != "2" || q.Get("no_rooms") != "1" {
		t.Fatalf("occupancy adults=%s rooms=%s", q.Get("group_adults"), q.Get("no_rooms"))
	}
	if !strings.Contains(q.Get("latitude"), "-45.03") {
		t.Fatalf("lat %q", q.Get("latitude"))
	}
}

func TestLodgingSearchEnabledAndOccupancy(t *testing.T) {
	if LodgingSearchEnabled(nil) || LodgingSearchEnabled(&LodgingSearch{Provider: "none"}) {
		t.Fatal("expected disabled")
	}
	if !LodgingSearchEnabled(&LodgingSearch{Provider: "booking.com"}) {
		t.Fatal("expected enabled")
	}
	a, r := LodgingSearchOccupancy(&LodgingSearch{Provider: "booking.com", Adults: 3, Rooms: 2})
	if a != 3 || r != 2 {
		t.Fatalf("got %d adults %d rooms", a, r)
	}
}

func TestFirstNightOfStay(t *testing.T) {
	days := []Day{
		{Day: 1, Route: []Stop{{Place: "a", Type: "overnight"}, {Place: "b", Type: "overnight"}}},
		{Day: 2, Route: []Stop{{Place: "b", Type: "overnight"}}},
		{Day: 3, Route: []Stop{{Place: "b", Type: "overnight"}, {Place: "c", Type: "overnight"}}},
	}
	if !FirstNightOfStay(days, 0) {
		t.Fatal("day0 should be first night at b")
	}
	if FirstNightOfStay(days, 1) {
		t.Fatal("day1 should not be first night at b")
	}
	if !FirstNightOfStay(days, 2) {
		t.Fatal("day2 should be first night at c")
	}
}

func TestEffectiveStayNightsPrefersBooking(t *testing.T) {
	b := &PlaceBooking{Kind: "lodging", Nights: 4}
	if got := EffectiveStayNights(b, 2); got != 4 {
		t.Fatalf("got %d", got)
	}
	if got := EffectiveStayNights(nil, 2); got != 2 {
		t.Fatalf("derived got %d", got)
	}
}
