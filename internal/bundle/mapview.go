package bundle

import (
	"fmt"
	"math"
	"strings"
)

const mapPlaceholder = `<div id="map" `

// stampOpeningView tells the viewer where to open the map before trip.json and
// the day's route have loaded: the trip's map_view if set, else the area
// covering its stops. With neither, the viewer falls back to a world view.
func stampOpeningView(page string, tj TripJSON) (string, error) {
	if !strings.Contains(page, mapPlaceholder) {
		return "", fmt.Errorf("viewer index.html missing %s placeholder", mapPlaceholder)
	}
	var attr string
	if v := tj.MapView; v != nil {
		attr = fmt.Sprintf(`data-opening-view="%g,%g,%d" `, v.Lat, v.Lon, v.Zoom)
	} else if south, west, north, east, ok := stopBounds(tj); ok {
		attr = fmt.Sprintf(`data-opening-bounds="%g,%g,%g,%g" `, south, west, north, east)
	}
	return strings.Replace(page, mapPlaceholder, mapPlaceholder+attr, 1), nil
}

// stopBounds returns the smallest box around every stop. When a trip crosses
// the 180° meridian, east exceeds 180, which Leaflet accepts.
func stopBounds(tj TripJSON) (south, west, north, east float64, ok bool) {
	south, north = math.Inf(1), math.Inf(-1)
	west, east = math.Inf(1), math.Inf(-1)
	west360, east360 := math.Inf(1), math.Inf(-1)
	for _, d := range tj.Days {
		for _, s := range d.Stops {
			if s.Lat == 0 && s.Lon == 0 {
				continue // coordinates missing
			}
			ok = true
			south, north = math.Min(south, s.Lat), math.Max(north, s.Lat)
			west, east = math.Min(west, s.Lon), math.Max(east, s.Lon)
			lon := s.Lon
			if lon < 0 {
				lon += 360
			}
			west360, east360 = math.Min(west360, lon), math.Max(east360, lon)
		}
	}
	if east360-west360 < east-west {
		west, east = west360, east360
	}
	return south, west, north, east, ok
}
