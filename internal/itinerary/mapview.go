package itinerary

import "fmt"

// MaxMapZoom is the deepest zoom the viewer's map tiles provide.
const MaxMapZoom = 16

// MapView is where the viewer's map opens before the current day has loaded.
type MapView struct {
	Lat  float64 `yaml:"lat" json:"lat"`
	Lon  float64 `yaml:"lon" json:"lon"`
	Zoom int     `yaml:"zoom" json:"zoom"` // 1 (world) to 16 (streets)
}

func validateMapView(v *MapView) error {
	if v == nil {
		return nil
	}
	if !(v.Lat >= -85 && v.Lat <= 85) || !(v.Lon >= -180 && v.Lon <= 180) {
		return fmt.Errorf("map_view: lat must be -85 to 85 and lon -180 to 180")
	}
	if v.Zoom < 1 || v.Zoom > MaxMapZoom {
		return fmt.Errorf("map_view: zoom must be 1 to %d", MaxMapZoom)
	}
	return nil
}
