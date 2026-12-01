package itinerary

import (
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// EveningOvernightPlaceID returns the catalog place id for where the day sleeps.
// Prefers the last overnight on the route; otherwise the last overnight in stops.
// Empty when the day has no overnight lodging endpoint.
func EveningOvernightPlaceID(d Day) string {
	for i := len(d.Route) - 1; i >= 0; i-- {
		s := d.Route[i]
		if stopIsLodging(s) {
			return s.Place
		}
	}
	for i := len(d.Stops) - 1; i >= 0; i-- {
		s := d.Stops[i]
		if stopIsLodging(s) {
			return s.Place
		}
	}
	return ""
}

func stopIsLodging(s Stop) bool {
	t := s.Type
	return t == "overnight" || t == "hut"
}

// FirstNightOfStay reports whether dayIndex is the first evening at its lodging
// place (no previous day ends at the same place).
func FirstNightOfStay(days []Day, dayIndex int) bool {
	if dayIndex < 0 || dayIndex >= len(days) {
		return false
	}
	placeID := EveningOvernightPlaceID(days[dayIndex])
	if placeID == "" {
		return false
	}
	if dayIndex == 0 {
		return true
	}
	return EveningOvernightPlaceID(days[dayIndex-1]) != placeID
}

// DerivedStayNights counts consecutive days starting at dayIndex whose evening
// lodging is the same place id. Returns 0 when that day has no overnight.
func DerivedStayNights(days []Day, dayIndex int) int {
	if dayIndex < 0 || dayIndex >= len(days) {
		return 0
	}
	placeID := EveningOvernightPlaceID(days[dayIndex])
	if placeID == "" {
		return 0
	}
	n := 1
	for j := dayIndex + 1; j < len(days); j++ {
		if EveningOvernightPlaceID(days[j]) != placeID {
			break
		}
		n++
	}
	return n
}

// LodgingBooked reports whether the place has a confirmed lodging booking.
func LodgingBooked(b *PlaceBooking) bool {
	return b != nil && strings.EqualFold(strings.TrimSpace(b.Kind), "lodging")
}

// EffectiveStayNights prefers booking.Nights when set, else derived consecutive nights.
func EffectiveStayNights(b *PlaceBooking, derived int) int {
	if LodgingBooked(b) && b.Nights > 0 {
		return b.Nights
	}
	if derived > 0 {
		return derived
	}
	return 1
}

// LodgingSearchEnabled reports whether the trip asks for Booking.com search links.
func LodgingSearchEnabled(cfg *LodgingSearch) bool {
	if cfg == nil {
		return false
	}
	switch strings.ToLower(strings.TrimSpace(cfg.Provider)) {
	case "booking.com", "booking":
		return true
	default:
		return false
	}
}

// LodgingSearchOccupancy returns adults and rooms from config (defaults 2 and 1).
func LodgingSearchOccupancy(cfg *LodgingSearch) (adults, rooms int) {
	adults, rooms = 2, 1
	if cfg == nil {
		return adults, rooms
	}
	if cfg.Adults > 0 {
		adults = cfg.Adults
	}
	if cfg.Rooms > 0 {
		rooms = cfg.Rooms
	}
	return adults, rooms
}

// BookingSearchURL builds a Booking.com search URL.
// checkInISO is YYYY-MM-DD. nights must be >= 1. adults/rooms default via LodgingSearchOccupancy.
func BookingSearchURL(ss string, lat, lon float64, checkInISO string, nights, adults, rooms int) (string, error) {
	checkInISO = strings.TrimSpace(checkInISO)
	if checkInISO == "" {
		return "", fmt.Errorf("missing check-in date")
	}
	checkIn, err := time.Parse(dateLayout, checkInISO)
	if err != nil {
		return "", fmt.Errorf("check-in %q: use YYYY-MM-DD", checkInISO)
	}
	if nights < 1 {
		nights = 1
	}
	if adults < 1 {
		adults = 2
	}
	if rooms < 1 {
		rooms = 1
	}
	checkOut := checkIn.AddDate(0, 0, nights)
	q := url.Values{}
	if strings.TrimSpace(ss) != "" {
		q.Set("ss", strings.TrimSpace(ss))
	}
	q.Set("latitude", strconv.FormatFloat(lat, 'f', -1, 64))
	q.Set("longitude", strconv.FormatFloat(lon, 'f', -1, 64))
	q.Set("checkin", checkIn.Format(dateLayout))
	q.Set("checkout", checkOut.Format(dateLayout))
	q.Set("group_adults", strconv.Itoa(adults))
	q.Set("no_rooms", strconv.Itoa(rooms))
	q.Set("group_children", "0")
	return "https://www.booking.com/searchresults.html?" + q.Encode(), nil
}
