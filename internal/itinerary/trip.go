package itinerary

// Place is a reusable catalog entry (coords, default type, optional enrichment).
type Place struct {
	Title        string     `yaml:"title" json:"title"`
	Lat          float64    `yaml:"lat" json:"lat"`
	Lon          float64    `yaml:"lon" json:"lon"`
	Type         string     `yaml:"type,omitempty" json:"type,omitempty"`
	Notes        string     `yaml:"notes,omitempty" json:"notes,omitempty"`
	Photo        string     `yaml:"photo,omitempty" json:"photo,omitempty"`
	PhotoCaption string     `yaml:"photo_caption,omitempty" json:"photo_caption,omitempty"`
	// MapsURL overrides the viewer pin destination (Google Maps place URL).
	// When empty, the pin opens a lat/lon search.
	MapsURL string     `yaml:"maps_url,omitempty" json:"maps_url,omitempty"`
	Info    *PlaceInfo `yaml:"info,omitempty" json:"info,omitempty"`
	// Booking is a confirmed reservation (lodging or flight). Omit when not booked.
	Booking *PlaceBooking `yaml:"booking,omitempty" json:"booking,omitempty"`
}

// PlaceBooking is structured reservation data on a catalog place.
type PlaceBooking struct {
	Kind     string `yaml:"kind" json:"kind"` // lodging | flight
	Name     string `yaml:"name,omitempty" json:"name,omitempty"`
	Address  string `yaml:"address,omitempty" json:"address,omitempty"`
	CheckIn  string `yaml:"check_in,omitempty" json:"check_in,omitempty"`   // YYYY-MM-DD or RFC3339
	CheckOut string `yaml:"check_out,omitempty" json:"check_out,omitempty"` // YYYY-MM-DD or RFC3339
	Nights   int    `yaml:"nights,omitempty" json:"nights,omitempty"`
	Source   string `yaml:"source,omitempty" json:"source,omitempty"`
	UID      string `yaml:"uid,omitempty" json:"uid,omitempty"`
	SyncedAt string `yaml:"synced_at,omitempty" json:"synced_at,omitempty"`
}

// PlaceInfo is structured enrichment (typically AI-generated). Optional throughout.
type PlaceInfo struct {
	Source     *PlaceSource      `yaml:"source,omitempty" json:"source,omitempty"`
	Links      []PlaceLink       `yaml:"links,omitempty" json:"links,omitempty"`
	Stats      *PlaceStats       `yaml:"stats,omitempty" json:"stats,omitempty"`
	Logistics  *PlaceLogistics   `yaml:"logistics,omitempty" json:"logistics,omitempty"`
	Facilities *PlaceFacilities  `yaml:"facilities,omitempty" json:"facilities,omitempty"`
	Warnings   []string          `yaml:"warnings,omitempty" json:"warnings,omitempty"`
	Highlights []string          `yaml:"highlights,omitempty" json:"highlights,omitempty"`
}

// PlaceSource is light provenance for regenerated enrichment.
type PlaceSource struct {
	GeneratedBy string `yaml:"generated_by,omitempty" json:"generated_by,omitempty"`
	GeneratedAt string `yaml:"generated_at,omitempty" json:"generated_at,omitempty"`
}

// PlaceLink is a typed URL (alltrails, doc, maps, …).
type PlaceLink struct {
	Type  string `yaml:"type" json:"type"`
	Title string `yaml:"title,omitempty" json:"title,omitempty"`
	URL   string `yaml:"url" json:"url"`
}

// PlaceStats holds optional trail/drive statistics.
type PlaceStats struct {
	DistanceKm *float64 `yaml:"distance_km,omitempty" json:"distance_km,omitempty"`
	Duration   string   `yaml:"duration,omitempty" json:"duration,omitempty"`
	AscentM    *float64 `yaml:"ascent_m,omitempty" json:"ascent_m,omitempty"`
	Difficulty string   `yaml:"difficulty,omitempty" json:"difficulty,omitempty"`
}

// PlaceLogistics holds optional practical logistics.
type PlaceLogistics struct {
	Parking         string `yaml:"parking,omitempty" json:"parking,omitempty"`
	OpeningHours    string `yaml:"opening_hours,omitempty" json:"opening_hours,omitempty"`
	BookingRequired *bool  `yaml:"booking_required,omitempty" json:"booking_required,omitempty"`
}

// PlaceFacilities holds optional amenity flags.
type PlaceFacilities struct {
	Toilets        *bool `yaml:"toilets,omitempty" json:"toilets,omitempty"`
	DrinkingWater  *bool `yaml:"drinking_water,omitempty" json:"drinking_water,omitempty"`
}

// Stop is a day-local reference to a place. Type/Notes/Photo/MapsURL override the catalog.
// Name/Lat/Lon/Info are hydrated by ResolvePlaces and are not written to YAML.
type Stop struct {
	Place        string `yaml:"place" json:"place"`
	Type         string `yaml:"type,omitempty" json:"type,omitempty"`
	Notes        string `yaml:"notes,omitempty" json:"notes,omitempty"`
	Photo        string `yaml:"photo,omitempty" json:"photo,omitempty"`
	PhotoCaption string `yaml:"photo_caption,omitempty" json:"photo_caption,omitempty"`
	MapsURL      string `yaml:"maps_url,omitempty" json:"maps_url,omitempty"`

	Name    string        `yaml:"-" json:"-"`
	Lat     float64       `yaml:"-" json:"-"`
	Lon     float64       `yaml:"-" json:"-"`
	Info    *PlaceInfo    `yaml:"-" json:"-"`
	Booking *PlaceBooking `yaml:"-" json:"-"`
}

// Day is one day of the trip. Route explicitly defines the line, while Stops
// defines additional map placemarks. Hike days may combine OSRM driving
// approaches with straight-line trail segments.
type Day struct {
	Day          int    `yaml:"day" json:"day"`
	// Date is YYYY-MM-DD. When trip.Start is set this is derived at read time
	// (start + day − 1) and not persisted in YAML.
	Date         string `yaml:"date,omitempty" json:"date,omitempty"`
	Title        string `yaml:"title" json:"title"`
	Route        []Stop `yaml:"route,omitempty" json:"route,omitempty"`
	Stops        []Stop `yaml:"stops,omitempty" json:"stops,omitempty"`
	Notes        string `yaml:"notes,omitempty" json:"notes,omitempty"`
	Photo        string `yaml:"photo,omitempty" json:"photo,omitempty"`
	PhotoCaption string `yaml:"photo_caption,omitempty" json:"photo_caption,omitempty"`
	Hike         bool   `yaml:"hike,omitempty" json:"hike,omitempty"`
	Ferry        bool   `yaml:"ferry,omitempty" json:"ferry,omitempty"`
}

// Trip is the YAML itinerary document.
type Trip struct {
	SchemaVersion int              `yaml:"schema_version,omitempty" json:"schema_version,omitempty"`
	Trip          string           `yaml:"trip" json:"trip"`
	Description   string           `yaml:"description,omitempty" json:"description,omitempty"`
	// Start is an optional trip start date (YYYY-MM-DD). When set, each day's
	// calendar date is always start + (day number − 1); per-day date in YAML
	// is ignored and stripped on write.
	Start string `yaml:"start,omitempty" json:"start,omitempty"`
	// LodgingSearch controls optional "Find lodging" links in the viewer.
	// Omit or provider none/off to disable. Agents change it with updateTripSettings.
	LodgingSearch *LodgingSearch  `yaml:"lodging_search,omitempty" json:"lodging_search,omitempty"`
	// Clock (24h | 12h) and Units (km | mi) are display settings; see Settings.
	Clock string `yaml:"clock,omitempty" json:"clock,omitempty"`
	Units string `yaml:"units,omitempty" json:"units,omitempty"`
	// MapView overrides where the viewer's map opens. Omit to use the area
	// covering the trip's stops.
	MapView       *MapView         `yaml:"map_view,omitempty" json:"map_view,omitempty"`
	Places        map[string]Place `yaml:"places,omitempty" json:"places,omitempty"`
	Days          []Day            `yaml:"days" json:"days"`
}

// LodgingSearch is trip-level config for unbooked-stay search links.
type LodgingSearch struct {
	// Provider is "booking.com" to enable Booking.com links; empty/"none"/"off" disables.
	Provider string `yaml:"provider,omitempty" json:"provider,omitempty"`
	Adults   int    `yaml:"adults,omitempty" json:"adults,omitempty"`
	Rooms    int    `yaml:"rooms,omitempty" json:"rooms,omitempty"`
}
