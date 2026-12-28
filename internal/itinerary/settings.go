package itinerary

import (
	"bytes"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
)

const (
	Clock24h = "24h"
	Clock12h = "12h"
	UnitsKm  = "km"
	UnitsMi  = "mi"
)

// Settings are a trip's display settings after applying defaults.
type Settings struct {
	Clock   string   `json:"clock"`              // 24h | 12h
	Units   string   `json:"units"`              // km | mi
	MapView *MapView `json:"map_view,omitempty"` // omitted when automatic
}

// milesCountry matches countries whose roads are signed in miles. "US" and
// "UK" must be upper case so that "Join us in Spain" stays metric.
var milesCountry = regexp.MustCompile(`\b(?:US|UK|USA)\b|\bU\.[SK]\.|` +
	`(?i:\b(?:united states|united kingdom|great britain|britain|england|scotland|wales|northern ireland)\b)`)

var newSouthWales = regexp.MustCompile(`(?i)\bnew south wales\b`)

// Settings returns the settings in effect: a 24-hour clock unless set, and
// units from the country in the trip's name (km when there is none) unless set.
func (t Trip) Settings() Settings {
	s := Settings{Clock: t.Clock, Units: t.Units, MapView: t.MapView}
	if s.Clock == "" {
		s.Clock = Clock24h
	}
	if s.Units == "" {
		s.Units = UnitsKm
		if milesCountry.MatchString(newSouthWales.ReplaceAllString(t.Trip, "")) {
			s.Units = UnitsMi
		}
	}
	return s
}

func validateSettings(t Trip) error {
	if !slices.Contains([]string{"", Clock24h, Clock12h}, t.Clock) {
		return fmt.Errorf("clock %q: want 24h or 12h", t.Clock)
	}
	if !slices.Contains([]string{"", UnitsKm, UnitsMi}, t.Units) {
		return fmt.Errorf("units %q: want km or mi", t.Units)
	}
	return validateMapView(t.MapView)
}

// SettingsUpdate changes the named settings and leaves the others alone.
type SettingsUpdate struct {
	Clock   string `json:"clock"`
	Units   string `json:"units"`
	MapView *struct {
		Lat  *float64 `json:"lat"`
		Lon  *float64 `json:"lon"`
		Zoom *int     `json:"zoom"`
	} `json:"map_view"`
	Reset []string `json:"reset"` // settings to return to their defaults
}

// ApplySettingsJSON applies a SettingsUpdate to t.
func ApplySettingsJSON(t *Trip, body []byte) error {
	var u SettingsUpdate
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&u); err != nil {
		return fmt.Errorf("trip settings: %w (allowed: clock, units, map_view, reset)", err)
	}
	if u.Clock == "" && u.Units == "" && u.MapView == nil && len(u.Reset) == 0 {
		return fmt.Errorf("trip settings: name at least one of clock, units, map_view, reset")
	}
	next := *t
	for _, name := range u.Reset {
		switch name {
		case "clock":
			next.Clock = ""
		case "units":
			next.Units = ""
		case "map_view":
			next.MapView = nil
		default:
			return fmt.Errorf("trip settings: cannot reset %q (allowed: clock, units, map_view)", name)
		}
	}
	if u.Clock != "" {
		next.Clock = u.Clock
	}
	if u.Units != "" {
		next.Units = u.Units
	}
	if v := u.MapView; v != nil {
		if v.Lat == nil || v.Lon == nil || v.Zoom == nil {
			return fmt.Errorf("trip settings: map_view needs lat, lon and zoom")
		}
		next.MapView = &MapView{Lat: *v.Lat, Lon: *v.Lon, Zoom: *v.Zoom}
	}
	if err := validateSettings(next); err != nil {
		return err
	}
	*t = next
	return nil
}
