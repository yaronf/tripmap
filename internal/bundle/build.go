package bundle

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/yaronf/tripmap/internal/itinerary"
	"github.com/yaronf/tripmap/internal/routebuild"
)

// TripJSON is the viewer-facing trip metadata (no heavy geometry).
type TripJSON struct {
	ID          string    `json:"id"`
	Title       string    `json:"title"`
	Description string    `json:"description,omitempty"`
	Units       string    `json:"units"` // km | mi
	Clock       string    `json:"clock,omitempty"` // 24h | 12h; older bundles omit it (24h)
	MapView     *itinerary.MapView `json:"map_view,omitempty"`
	Days        []DayJSON `json:"days"`
}

// DayJSON is one day in trip.json.
type DayJSON struct {
	Day          int        `json:"day"`
	Date         string     `json:"date,omitempty"`
	Title        string     `json:"title"`
	Notes        string     `json:"notes,omitempty"`
	Hike         bool       `json:"hike,omitempty"`
	Ferry        bool       `json:"ferry,omitempty"`
	Photo        string     `json:"photo,omitempty"`
	PhotoCaption string     `json:"photo_caption,omitempty"`
	Stops        []StopJSON `json:"stops"`
	Geo          string     `json:"geo"`
	Kind         string     `json:"kind"`
	DriveDist    float64    `json:"drive_dist,omitempty"`
	DriveMin     int        `json:"drive_min,omitempty"`
}

// StopJSON is a stop in trip.json.
type StopJSON struct {
	Place            string                  `json:"place,omitempty"`
	Name             string                  `json:"name"`
	Type             string                  `json:"type,omitempty"`
	Lat              float64                 `json:"lat"`
	Lon              float64                 `json:"lon"`
	Notes            string                  `json:"notes,omitempty"`
	Photo            string                  `json:"photo,omitempty"`
	PhotoCaption     string                  `json:"photo_caption,omitempty"`
	MapsURL          string                  `json:"maps_url,omitempty"`
	Info             *itinerary.PlaceInfo    `json:"info,omitempty"`
	Booking          *itinerary.PlaceBooking `json:"booking,omitempty"`
	Nights           int                     `json:"nights,omitempty"`
	// StayPhase is set on evening lodging: "arrive" (first night) or "continue".
	StayPhase        string                  `json:"stay_phase,omitempty"`
	BookingSearchURL string                  `json:"booking_search_url,omitempty"`
}

type geoFeatureCollection struct {
	Type     string       `json:"type"`
	Features []geoFeature `json:"features"`
}

type geoFeature struct {
	Type       string         `json:"type"`
	Properties map[string]any `json:"properties"`
	Geometry   geoGeometry    `json:"geometry"`
}

type geoGeometry struct {
	Type        string `json:"type"`
	Coordinates any    `json:"coordinates"`
}

func dayKind(d itinerary.Day) string {
	switch {
	case d.Ferry:
		return "ferry"
	case d.Hike:
		return "hike"
	case len(routebuild.EffectiveRoutePoints(d)) >= 2:
		return "drive"
	default:
		return "rest"
	}
}

func newTripJSON(t itinerary.Trip, id, units string) TripJSON {
	return TripJSON{ID: id, Title: t.Trip, Description: t.Description, Units: units, Clock: t.Settings().Clock, MapView: t.MapView}
}

// Build writes a PWA bundle for trip id into outDir.
// inputDir is used to resolve relative photo paths (may be empty).
func Build(ctx context.Context, t itinerary.Trip, id, inputDir, outDir string, opts routebuild.RouteOptions) error {
	if err := itinerary.ResolveDayDates(&t); err != nil {
		return err
	}
	if err := itinerary.ResolvePlaces(&t); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Join(outDir, "geo"), 0755); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Join(outDir, "images"), 0755); err != nil {
		return err
	}

	photoMap := map[string]string{}
	if opts.Units == "" {
		opts.Units = t.Settings().Units
	}
	tj := newTripJSON(t, id, opts.Units)

	for i, d := range t.Days {
		dj, err := buildDayBundle(ctx, t, i, d, inputDir, outDir, opts, photoMap)
		if err != nil {
			return fmt.Errorf("day %d: %w", d.Day, err)
		}
		tj.Days = append(tj.Days, dj)
	}

	tripBytes, err := json.MarshalIndent(tj, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(outDir, "trip.json"), append(tripBytes, '\n'), 0644); err != nil {
		return err
	}

	if err := copyViewerAssets(outDir); err != nil {
		return fmt.Errorf("copy viewer: %w", err)
	}
	if err := writeViewerIndex(outDir, tj); err != nil {
		return fmt.Errorf("viewer index: %w", err)
	}

	manifest := fmt.Sprintf(`{
  "name": %q,
  "short_name": %q,
  "start_url": "./index.html",
  "display": "standalone",
  "background_color": "#f3efe6",
  "theme_color": "#0f5c5c",
  "icons": [{"src": "icon.png", "sizes": "256x256", "type": "image/png", "purpose": "any"}]
}
`, t.Trip, t.Trip)
	if err := os.WriteFile(filepath.Join(outDir, "manifest.webmanifest"), []byte(manifest), 0644); err != nil {
		return err
	}

	return writeServiceWorker(outDir, tj)
}

func buildDayBundle(ctx context.Context, trip itinerary.Trip, dayIndex int, d itinerary.Day, inputDir, outDir string, opts routebuild.RouteOptions, photoMap map[string]string) (DayJSON, error) {
	days := trip.Days
	geoName := fmt.Sprintf("geo/day-%02d.json", d.Day)
	dj := DayJSON{
		Day:          d.Day,
		Date:         d.Date,
		Title:        d.Title,
		Notes:        d.Notes,
		Hike:         d.Hike,
		Ferry:        d.Ferry,
		PhotoCaption: d.PhotoCaption,
		Kind:         dayKind(d),
		Geo:          geoName,
		Stops:        []StopJSON{},
	}

	if d.Photo != "" {
		rel, err := copyPhoto(d.Photo, inputDir, outDir, photoMap)
		if err != nil {
			return DayJSON{}, err
		}
		dj.Photo = rel
	}

	eveningPlace := itinerary.EveningOvernightPlaceID(d)
	derivedNights := itinerary.DerivedStayNights(days, dayIndex)
	searchOn := itinerary.LodgingSearchEnabled(trip.LodgingSearch)
	adults, rooms := itinerary.LodgingSearchOccupancy(trip.LodgingSearch)

	seen := map[string]bool{}
	addStop := func(s itinerary.Stop) error {
		if s.Type == "via" {
			return nil
		}
		key := s.Name + "|" + s.Type + "|" + routebuild.StopKey(s)
		if seen[key] {
			return nil
		}
		seen[key] = true
		sj := StopJSON{
			Place:        s.Place,
			Name:         s.Name,
			Type:         s.Type,
			Lat:          s.Lat,
			Lon:          s.Lon,
			Notes:        s.Notes,
			PhotoCaption: s.PhotoCaption,
			MapsURL:      s.MapsURL,
			Info:         s.Info,
			Booking:      s.Booking,
		}
		if s.Photo != "" {
			rel, err := copyPhoto(s.Photo, inputDir, outDir, photoMap)
			if err != nil {
				return err
			}
			sj.Photo = rel
		}
		// Evening lodging only (not morning "depart").
		if (s.Type == "overnight" || s.Type == "hut") && s.Place != "" && s.Place == eveningPlace {
			nights := itinerary.EffectiveStayNights(s.Booking, derivedNights)
			sj.Nights = nights
			first := itinerary.FirstNightOfStay(days, dayIndex)
			if first {
				sj.StayPhase = "arrive"
			} else {
				sj.StayPhase = "continue"
			}
			// Booking.com search only when enabled in trip YAML, and only on the
			// first night of a multi-night stay.
			if searchOn && !itinerary.LodgingBooked(s.Booking) && d.Date != "" && first {
				u, err := itinerary.BookingSearchURL(s.Name, s.Lat, s.Lon, d.Date, nights, adults, rooms)
				if err == nil {
					sj.BookingSearchURL = u
				}
			}
		}
		dj.Stops = append(dj.Stops, sj)
		return nil
	}
	for _, s := range routebuild.ViewerDayStops(d) {
		if err := addStop(s); err != nil {
			return DayJSON{}, err
		}
	}

	fc := geoFeatureCollection{Type: "FeatureCollection"}
	for _, s := range dj.Stops {
		fc.Features = append(fc.Features, geoFeature{
			Type: "Feature",
			Properties: map[string]any{
				"name": s.Name,
				"type": s.Type,
				"kind": "stop",
			},
			Geometry: geoGeometry{Type: "Point", Coordinates: []float64{s.Lon, s.Lat}},
		})
	}

	rp := routebuild.EffectiveRoutePoints(d)
	if len(rp) >= 2 {
		segs, err := routebuild.BuildRouteSegments(ctx, d, rp, opts)
		if err != nil {
			return DayJSON{}, err
		}
		var driveM, driveS float64
		for _, seg := range segs {
			props := map[string]any{
				"name":  seg.Name,
				"style": seg.Style,
				"kind":  "route",
			}
			if seg.DistanceMeters > 0 {
				props["distance_m"] = math.Round(seg.DistanceMeters)
			}
			if seg.DurationSeconds > 0 {
				props["duration_s"] = math.Round(seg.DurationSeconds)
			}
			fc.Features = append(fc.Features, geoFeature{
				Type:       "Feature",
				Properties: props,
				Geometry:   geoGeometry{Type: "LineString", Coordinates: seg.Geometry},
			})
			if seg.Style == "driveLine" {
				driveM += seg.DistanceMeters
				driveS += seg.DurationSeconds
			}
		}
		if driveM > 0 {
			dj.DriveDist = distanceInUnits(driveM, opts.Units)
		}
		if driveS > 0 {
			dj.DriveMin = int(math.Round(driveS / 60))
		}
	}

	b, err := json.MarshalIndent(fc, "", "  ")
	if err != nil {
		return DayJSON{}, err
	}
	if err := os.WriteFile(filepath.Join(outDir, geoName), append(b, '\n'), 0644); err != nil {
		return DayJSON{}, err
	}
	return dj, nil
}

// DistanceInUnits converts meters to km or mi (one decimal).
func DistanceInUnits(meters float64, units string) float64 {
	return distanceInUnits(meters, units)
}

func distanceInUnits(meters float64, units string) float64 {
	var dist float64
	switch units {
	case "mi":
		dist = meters / 1609.344
	default:
		dist = meters / 1000
	}
	return math.Round(dist*10) / 10
}

func copyPhoto(src, inputDir, outDir string, photoMap map[string]string) (string, error) {
	if strings.HasPrefix(src, "http://") || strings.HasPrefix(src, "https://") {
		return src, nil
	}
	abs := src
	if !filepath.IsAbs(src) {
		abs = filepath.Join(inputDir, src)
	}
	if rel, ok := photoMap[abs]; ok {
		return rel, nil
	}
	data, err := os.ReadFile(abs)
	if err != nil {
		return "", fmt.Errorf("photo %s: %w", src, err)
	}
	base := filepath.Base(src)
	destRel := filepath.ToSlash(filepath.Join("images", base))
	destAbs := filepath.Join(outDir, "images", base)
	if other, ok := photoMap[destAbs]; ok && other != abs {
		ext := filepath.Ext(base)
		stem := strings.TrimSuffix(base, ext)
		for i := 2; ; i++ {
			cand := fmt.Sprintf("%s-%d%s", stem, i, ext)
			destRel = filepath.ToSlash(filepath.Join("images", cand))
			destAbs = filepath.Join(outDir, "images", cand)
			if _, taken := photoMap[destAbs]; !taken {
				if _, err := os.Stat(destAbs); os.IsNotExist(err) {
					break
				}
			}
		}
	}
	if err := os.WriteFile(destAbs, data, 0644); err != nil {
		return "", err
	}
	photoMap[abs] = destRel
	photoMap[destAbs] = abs
	return destRel, nil
}

func copyViewerAssets(outDir string) error {
	return fs.WalkDir(viewerFS, "viewer", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		rel, err := filepath.Rel("viewer", path)
		if err != nil {
			return err
		}
		if rel == "manifest.webmanifest" {
			return nil
		}
		dest := filepath.Join(outDir, rel)
		if err := os.MkdirAll(filepath.Dir(dest), 0755); err != nil {
			return err
		}
		src, err := viewerFS.Open(path)
		if err != nil {
			return err
		}
		defer src.Close()
		out, err := os.Create(dest)
		if err != nil {
			return err
		}
		defer out.Close()
		_, err = io.Copy(out, src)
		return err
	})
}

func viewerIconAssets() []string {
	entries, err := fs.ReadDir(viewerFS, "viewer/icons")
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".svg") {
			continue
		}
		out = append(out, "./icons/"+e.Name())
	}
	sort.Strings(out)
	return out
}

// ServiceWorkerJS returns the generated PWA service worker for this trip.
// The live viewer serves this from the running image so a compute deploy can
// update the worker without regenerating the S3 bundle.
func ServiceWorkerJS(tj TripJSON) ([]byte, error) {
	assets := []string{
		"./",
		"./index.html",
		"./app.js",
		"./chat.js",
		"./style.css",
		"./manifest.webmanifest",
		"./icon.png",
		"./maps-pin.png",
		"./trip.json",
	}
	assets = append(assets, viewerIconAssets()...)
	for _, d := range tj.Days {
		assets = append(assets, "./"+d.Geo)
		if d.Photo != "" && !strings.HasPrefix(d.Photo, "http") {
			assets = append(assets, "./"+d.Photo)
		}
		for _, s := range d.Stops {
			if s.Photo != "" && !strings.HasPrefix(s.Photo, "http") {
				assets = append(assets, "./"+s.Photo)
			}
		}
	}
	list, err := json.Marshal(assets)
	if err != nil {
		return nil, err
	}
	sw := fmt.Sprintf(`/* generated by tripmap */
const CACHE = %q;
const ASSETS = %s;

function isHtmlAsset(url) {
  const path = new URL(url, self.location.href).pathname;
  return path.endsWith("/") || path.endsWith(".html");
}

function usableResponse(res, url) {
  if (!res || !res.ok || res.redirected) return false;
  const ct = (res.headers.get("content-type") || "").toLowerCase();
  // Login redirects become 200 HTML. Never treat that as an icon, photo, or trip file.
  if (ct.includes("text/html") && !isHtmlAsset(url || res.url)) return false;
  return true;
}

async function precache() {
  const cache = await caches.open(CACHE);
  await Promise.all(ASSETS.map(async (asset) => {
    const res = await fetch(asset, { credentials: "same-origin", redirect: "error", cache: "no-cache" });
    if (!usableResponse(res, asset)) {
      throw new Error("precache failed: " + asset);
    }
    await cache.put(asset, res);
  }));
}

self.addEventListener("install", (e) => {
  e.waitUntil(precache().then(() => self.skipWaiting()));
});

self.addEventListener("activate", (e) => {
  e.waitUntil(
    caches.keys().then((keys) =>
      Promise.all(keys.filter((k) => k !== CACHE).map((k) => caches.delete(k)))
    ).then(() => self.clients.claim())
  );
});

self.addEventListener("fetch", (e) => {
  // Leave POST/PUT (chat, notes) to the browser so session cookies and SSE
  // streams are not rewritten by this worker. Android Chrome has dropped
  // cookies on service-worker fetch(Request) for non-GET calls.
  if (e.request.method !== "GET" && e.request.method !== "HEAD") {
    return;
  }
  const url = new URL(e.request.url);
  if (url.origin !== self.location.origin) {
    const isImage =
      e.request.destination === "image" ||
      /\.(jpe?g|png|gif|webp|svg)(\?|$)/i.test(url.pathname);
    e.respondWith(
      (isImage ? caches.match(e.request) : Promise.resolve(undefined)).then((cached) => {
        if (usableResponse(cached, e.request.url)) return cached;
        return fetch(e.request).then((res) => {
          if (isImage && res && (res.ok || res.type === "opaque")) {
            const copy = res.clone();
            caches.open(CACHE).then((c) => c.put(e.request, copy)).catch(() => {});
          }
          return res;
        });
      }).catch(() => (isImage ? caches.match(e.request) : Promise.reject()))
    );
    return;
  }
  // Network-first for trip data, icons, photos, and viewer shell so deploys /
  // itinerary edits aren't stuck behind an old SW cache after a normal refresh.
  const live =
    url.pathname.endsWith("/trip.json") ||
    url.pathname.includes("/geo/") ||
    url.pathname.includes("/icons/") ||
    url.pathname.includes("/images/") ||
    url.pathname.endsWith("/maps-pin.png") ||
    url.pathname.endsWith("/api/notes") ||
    url.pathname.includes("/api/notes/") ||
    url.pathname.endsWith("/app.js") ||
    url.pathname.endsWith("/chat.js") ||
    url.pathname.endsWith("/style.css") ||
    url.pathname.endsWith("/manifest.webmanifest") ||
    url.pathname.endsWith("/sw.js") ||
    url.pathname.endsWith("/icon.png") ||
    url.pathname.endsWith("/icon.svg") ||
    url.pathname.endsWith("/index.html") ||
    url.pathname.endsWith("/");
  if (live) {
    e.respondWith(
      fetch(e.request)
        .then((res) => {
          if (usableResponse(res, e.request.url) && e.request.method === "GET") {
            const copy = res.clone();
            caches.open(CACHE).then((c) => c.put(e.request, copy)).catch(() => {});
          }
          return res;
        })
        .catch(() => caches.match(e.request).then((cached) =>
          usableResponse(cached, e.request.url) ? cached : Promise.reject()
        ))
    );
    return;
  }
  e.respondWith(
    caches.match(e.request).then((cached) => {
      if (usableResponse(cached, e.request.url)) return cached;
      return fetch(e.request).then((res) => {
        if (usableResponse(res, e.request.url) && e.request.method === "GET") {
          const copy = res.clone();
          caches.open(CACHE).then((c) => c.put(e.request, copy)).catch(() => {});
        }
        return res;
      });
    })
  );
});
`, "tripmap-"+tj.ID+"-v47", string(list))
	return []byte(sw), nil
}

func writeServiceWorker(outDir string, tj TripJSON) error {
	sw, err := ServiceWorkerJS(tj)
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(outDir, "sw.js"), sw, 0644)
}

func writeViewerIndex(outDir string, tj TripJSON) error {
	path := filepath.Join(outDir, "index.html")
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	out, err := StampIndexHTML(b, tj)
	if err != nil {
		return err
	}
	return os.WriteFile(path, out, 0644)
}
