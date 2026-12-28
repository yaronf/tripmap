package api

import (
	"fmt"

	"gopkg.in/yaml.v3"
)

// AgentSchemaNames are the OpenAPI component schemas agents need for patches.
var AgentSchemaNames = []string{
	"TripPatch",
	"UpdateDay",
	"PlacePatch",
	"DayPatch",
	"UpsertStop",
	"RemoveStop",
	"InsertDay",
	"PlaceInfo",
	"PlaceSource",
	"PlaceLink",
	"PlaceStats",
	"PlaceLogistics",
	"PlaceFacilities",
	"StopRef",
	"ReplaceDayRoutesRequest",
}

// AgentSchemaDocument returns schema_version metadata plus the named
// components/schemas entries from the embedded OpenAPI document (with $refs).
func AgentSchemaDocument() (map[string]any, error) {
	var doc struct {
		Components struct {
			Schemas map[string]any `yaml:"schemas"`
		} `yaml:"components"`
	}
	if err := yaml.Unmarshal([]byte(OpenAPIYAML), &doc); err != nil {
		return nil, fmt.Errorf("parse openapi: %w", err)
	}
	if doc.Components.Schemas == nil {
		return nil, fmt.Errorf("openapi missing components.schemas")
	}
	schemas := make(map[string]any, len(AgentSchemaNames))
	for _, name := range AgentSchemaNames {
		s, ok := doc.Components.Schemas[name]
		if !ok {
			return nil, fmt.Errorf("openapi missing components.schemas.%s", name)
		}
		schemas[name] = s
	}
	return map[string]any{
		"schema_version": 2,
		"description":    "tripmap itinerary patch schemas from OpenAPI components (use $ref within schemas)",
		"notes_policy":   "Day and stop notes are human-authored. Do not modify them unless the user explicitly asks. Put enrichment in places.*.info (see PlaceInfo).",
		"replace_day_routes": "Use replaceDayRoutes (ReplaceDayRoutesRequest) for overnight/endpoint or full route changes — not upsert_stop.",
		"pin_order": "Viewer pin list bug: the list does not yet follow trip sequence. For a day with a route of two or more points, the viewer shows the start pin (morning lodging labeled Depart), then each later route pin except the last, skipping type via, then appends every stops pin, then the last route pin. via never appears as a pin. A visit that exists only in stops, beside a hidden via on the route, appears after later visible route pins.",
		"pin_order_workaround": "Until the viewer follows trip sequence: put every pin that should appear in travel order on route, in that order, with a visible type such as trailhead, attraction, viewpoint, or restaurant. Do not hide that visit as via and place the visit only in stops. Use via only for a road waypoint with no pin. Use stops only for a pin that may appear after the driving sequence and before the evening lodging. Reorder a day's route with replaceDayRoutes.",
		"map_view": "Optional trip-level YAML field {lat, lon, zoom} (zoom 1-16) for where the viewer map opens before the current day loads. Omit it to open on the area covering all stops. patchTrip cannot set it; use putTripYAML, and only when the user asks.",
		"schemas":        schemas,
	}, nil
}
