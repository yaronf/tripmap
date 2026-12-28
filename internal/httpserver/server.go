package httpserver

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/descope/go-sdk/descope/client"
	"github.com/yaronf/mcpopenapi"
	"github.com/yaronf/tripmap/api"
	"github.com/yaronf/tripmap/internal/itinerary"
	"github.com/yaronf/tripmap/internal/store"
	"github.com/yaronf/tripmap/internal/tripops"
	"github.com/yaronf/tripmap/internal/viewerchat"
)

var _ api.ServerInterface = (*Server)(nil)

// Server is the tripmapd HTTP API.
type Server struct {
	cfg   Config
	store store.Store
	ops   *tripops.Service
	mux   *http.ServeMux
	chat  chatHTTP // nil until viewerchat agent is wired

	descopeInit sync.Once
	descopeCli  *client.DescopeClient
	descopeErr  error
}

// New builds the HTTP server.
func New(cfg Config, st store.Store) *Server {
	ops := tripops.New(tripops.Config{
		Store:         st,
		PublicBaseURL: cfg.PublicBaseURL,
		RouteMode:     cfg.RouteMode,
		OSRMBaseURL:   cfg.OSRMBaseURL,
	})
	s := &Server{cfg: cfg, store: st, ops: ops, mux: http.NewServeMux()}
	if cfg.OpenAIAPIKey != "" {
		s.chat = &viewerchat.Handler{
			Agent: viewerchat.NewAgent(viewerchat.Config{
				APIKey: cfg.OpenAIAPIKey,
				Model:  cfg.OpenAIModel,
				Ops:    ops,
			}),
		}
	}
	s.routes()
	return s
}

// Handler returns the root handler.
func (s *Server) Handler() http.Handler {
	return requireOrigin(s.cfg.OriginSecret, s.mux)
}

func (s *Server) routes() {
	s.mux.HandleFunc("GET /openapi.yaml", s.handleOpenAPI)
	s.mux.HandleFunc("GET /favicon.png", s.handleFavicon)
	s.mux.HandleFunc("GET /favicon.svg", s.handleFavicon)
	s.mux.HandleFunc("GET /favicon.ico", s.handleFavicon)
	s.mux.HandleFunc("GET /{$}", s.handleRoot)
	s.mux.HandleFunc("GET /privacy", s.handlePrivacy)
	s.mux.HandleFunc("GET /terms", s.handleTerms)
	s.mux.HandleFunc("GET /auth/login", s.handleAuthLogin)
	s.mux.HandleFunc("GET /auth/callback", s.handleAuthCallback)
	s.mux.HandleFunc("GET /auth/me", s.handleAuthMe)
	s.mux.HandleFunc("GET /auth/logout", s.handleAuthLogout)
	s.mux.Handle("/me/trips/", http.HandlerFunc(s.handleSessionTrip))

	// Spec-driven routes (same mux for REST under bearer and MCP upstream without bearer).
	specMux := http.NewServeMux()
	api.HandlerFromMux(s, specMux)
	checked := s.validateSpec(specMux)
	s.mux.Handle("GET /health", checked)
	s.mux.Handle("/api/agent/", bearerAuth(s.cfg.AgentBearerToken, checked))

	mcpHandler, err := mcpopenapi.NewHandler(mcpopenapi.Config{
		Name:    "tripmap",
		Version: "0.5.0",
		Instructions: "tripmap agent API as MCP tools. Prefer patchTrip with update_day or places.<id>.info; " +
			"do not put enrichment in notes unless the user asks. A confirmed stay or flight goes in places.<id>.booking, not in notes. " +
			"listTrips then getTrip/getSchema before edits. " +
			"Use listVersions + getVersion to inspect history; restoreVersion only when the user asks to revert. " +
			"getTrip settings gives the clock (24h or 12h), units (km or mi) and Find lodging options for this trip: write times and distances that way in replies and in any text you store. Change them with updateTripSettings, only when the user asks. " +
			"Human viewers sign in with Google (Descope), then use /me/trips/{id}/. " +
			"Read getSchema pin_order and pin_order_workaround: the viewer pin list does not yet follow trip sequence. " +
			"Until that is fixed, put sequenced visits on route in travel order with a visible type; do not hide the visit as via and put it only in stops.",
		// Concrete servers URL (placeholder {{BASE_URL}} is not valid YAML for the parser).
		OpenAPIYAML:        []byte(OpenAPIDocument("https://tripmap.local")),
		Upstream:           checked,
		PathPrefix:         "/api/agent",
		Audience:           "mcp",
		IncludeUnannotated: mcpopenapi.Bool(true),
	})
	if err != nil {
		// Fail closed at startup — misconfigured OpenAPI must not ship a half-broken daemon.
		panic("mcp: " + err.Error())
	}
	s.mux.Handle("/mcp", bearerAuth(s.cfg.AgentBearerToken, mcpHandler))
	s.mux.Handle("/mcp/", bearerAuth(s.cfg.AgentBearerToken, mcpHandler))
}

type mutateResult = tripops.MutateResult

func (s *Server) Health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) handleRoot(w http.ResponseWriter, r *http.Request) {
	authOn := s.authEnabled()
	sess, authed := s.sessionFromRequest(r)
	s.writeHomePage(w, s.homePageMain(authOn, authed, sess)+s.tripListSection(r, authed))
}

func (s *Server) tripListSection(r *http.Request, authed bool) string {
	if !authed {
		return ""
	}
	return s.tripListHTML(r) + `<p class="muted">Open an itinerary above to view the map and leave comments.</p>`
}

func (s *Server) tripListHTML(r *http.Request) string {
	ids, err := s.store.ListTripIDs(r.Context())
	if err != nil {
		return `<p>Could not load itineraries.</p>`
	}
	if len(ids) == 0 {
		return `<h2>Itineraries</h2><p class="muted">No itineraries yet.</p>`
	}
	var b strings.Builder
	b.WriteString(`<h2>Itineraries</h2><ul class="trips">`)
	for _, id := range ids {
		title := id
		if obj, err := s.store.GetYAML(r.Context(), id); err == nil {
			if trip, err := itinerary.ParseYAML(obj.Body); err == nil {
				if t := strings.TrimSpace(trip.Trip); t != "" {
					title = t
				}
			}
		}
		fmt.Fprintf(&b, `<li><a href="/me/trips/%s/">%s</a><span class="id">%s</span></li>`,
			htmlEscape(id), htmlEscape(title), htmlEscape(id))
	}
	b.WriteString(`</ul>`)
	return b.String()
}

func htmlEscape(s string) string {
	repl := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;")
	return repl.Replace(s)
}

func (s *Server) ListTrips(w http.ResponseWriter, r *http.Request) {
	ids, err := s.store.ListTripIDs(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	if ids == nil {
		ids = []string{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"trips": ids})
}

func (s *Server) GetSchema(w http.ResponseWriter, _ *http.Request) {
	doc, err := api.AgentSchemaDocument()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, doc)
}

func (s *Server) GetTrip(w http.ResponseWriter, r *http.Request, id string) {
	if !s.requireTripID(w, id) {
		return
	}
	sum, err := s.ops.Summary(r.Context(), id)
	if err != nil {
		writeErr(w, tripops.HTTPStatus(err), err)
		return
	}
	writeJSON(w, http.StatusOK, sum)
}

func (s *Server) GetTripYAML(w http.ResponseWriter, r *http.Request, id string, params api.GetTripYAMLParams) {
	if !s.requireTripID(w, id) {
		return
	}
	scope := ""
	day := 0
	if params.Scope != nil && *params.Scope == api.Day {
		scope = "day"
		if params.Day != nil {
			day = *params.Day
		}
	}
	res, err := s.ops.GetYAML(r.Context(), id, scope, day)
	if err != nil {
		writeErr(w, tripops.HTTPStatus(err), err)
		return
	}
	w.Header().Set("Content-Type", "application/yaml; charset=utf-8")
	w.Header().Set("X-Tripmap-Version-Id", res.VersionID)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(res.Body)
}

func (s *Server) CreateTrip(w http.ResponseWriter, r *http.Request, _ api.CreateTripParams) {
	if err := s.requireIdempotency(w, r); err != nil {
		return
	}
	body, err := s.readBody(r)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}

	id, yamlBytes, err := parseCreateBody(body)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if err := itinerary.ValidateID(id); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	exists, err := s.store.Exists(r.Context(), id)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	if exists {
		writeErr(w, http.StatusConflict, fmt.Errorf("trip %q already exists", id))
		return
	}

	trip, err := tripops.PrepareYAML(yamlBytes)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	outYAML, err := itinerary.MarshalYAML(trip)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}

	now := time.Now().UTC()
	meta := store.Meta{SchemaVersion: trip.SchemaVersion, CreatedAt: now, UpdatedAt: now}

	res, err := s.ops.Commit(r.Context(), id, outYAML, &meta)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	s.finishIdempotent(w, r, http.StatusCreated, res)
}

func (s *Server) PutTripYAML(w http.ResponseWriter, r *http.Request, id string, _ api.PutTripYAMLParams) {
	if err := s.requireIdempotency(w, r); err != nil {
		return
	}
	if err := itinerary.ValidateID(id); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	exists, err := s.store.Exists(r.Context(), id)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	if !exists {
		writeErr(w, http.StatusNotFound, fmt.Errorf("trip %q not found", id))
		return
	}
	body, err := s.readBody(r)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	trip, err := tripops.PrepareYAML(body)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	outYAML, err := itinerary.MarshalYAML(trip)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	meta, err := s.store.GetMeta(r.Context(), id)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	meta.SchemaVersion = trip.SchemaVersion
	meta.UpdatedAt = time.Now().UTC()
	res, err := s.ops.Commit(r.Context(), id, outYAML, &meta)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	s.finishIdempotent(w, r, http.StatusOK, res)
}

func (s *Server) PatchTrip(w http.ResponseWriter, r *http.Request, id string, _ api.PatchTripParams) {
	if err := s.requireIdempotency(w, r); err != nil {
		return
	}
	if !s.requireTripID(w, id) {
		return
	}
	body, err := s.readBody(r)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	res, err := s.ops.Patch(r.Context(), id, body)
	if err != nil {
		writeErr(w, tripops.HTTPStatus(err), err)
		return
	}
	s.finishIdempotent(w, r, http.StatusOK, res)
}

func (s *Server) ReplaceDayRoutes(w http.ResponseWriter, r *http.Request, id string, _ api.ReplaceDayRoutesParams) {
	if err := s.requireIdempotency(w, r); err != nil {
		return
	}
	if !s.requireTripID(w, id) {
		return
	}
	body, err := s.readBody(r)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	res, err := s.ops.ReplaceDayRoutes(r.Context(), id, body)
	if err != nil {
		writeErr(w, tripops.HTTPStatus(err), err)
		return
	}
	s.finishIdempotent(w, r, http.StatusOK, res)
}

func (s *Server) UpdateTripSettings(w http.ResponseWriter, r *http.Request, id string, _ api.UpdateTripSettingsParams) {
	if err := s.requireIdempotency(w, r); err != nil {
		return
	}
	if !s.requireTripID(w, id) {
		return
	}
	body, err := s.readBody(r)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	res, err := s.ops.UpdateSettings(r.Context(), id, body)
	if err != nil {
		writeErr(w, tripops.HTTPStatus(err), err)
		return
	}
	s.finishIdempotent(w, r, http.StatusOK, res)
}

func (s *Server) ListVersions(w http.ResponseWriter, r *http.Request, id string) {
	if !s.requireTripID(w, id) {
		return
	}
	vers, err := s.ops.ListVersions(r.Context(), id, 0)
	if err != nil {
		writeErr(w, tripops.HTTPStatus(err), err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"id": id, "versions": vers})
}

func (s *Server) GetVersion(w http.ResponseWriter, r *http.Request, id, versionID string) {
	if !s.requireTripID(w, id) {
		return
	}
	res, err := s.ops.GetYAMLVersion(r.Context(), id, versionID)
	if err != nil {
		writeErr(w, tripops.HTTPStatus(err), err)
		return
	}
	w.Header().Set("Content-Type", "application/yaml; charset=utf-8")
	w.Header().Set("X-Tripmap-Version-Id", res.VersionID)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(res.Body)
}

func (s *Server) RestoreVersion(w http.ResponseWriter, r *http.Request, id string, _ api.RestoreVersionParams) {
	if err := s.requireIdempotency(w, r); err != nil {
		return
	}
	if !s.requireTripID(w, id) {
		return
	}
	body, err := s.readBody(r)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	var req struct {
		VersionID string `json:"version_id"`
	}
	if err := json.Unmarshal(body, &req); err != nil || req.VersionID == "" {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("version_id required"))
		return
	}
	res, err := s.ops.RestoreVersion(r.Context(), id, req.VersionID)
	if err != nil {
		writeErr(w, tripops.HTTPStatus(err), err)
		return
	}
	s.finishIdempotent(w, r, http.StatusOK, res)
}

func parseCreateBody(body []byte) (id string, yamlBytes []byte, err error) {
	trim := strings.TrimSpace(string(body))
	if strings.HasPrefix(trim, "{") {
		var req struct {
			ID   string `json:"id"`
			YAML string `json:"yaml"`
		}
		if err := json.Unmarshal(body, &req); err != nil {
			return "", nil, err
		}
		if req.ID == "" || req.YAML == "" {
			return "", nil, fmt.Errorf("json body requires id and yaml")
		}
		return req.ID, []byte(req.YAML), nil
	}
	// YAML body with optional X-Trip-Id handled by caller — require JSON for create
	return "", nil, fmt.Errorf("POST /trips expects JSON {\"id\",\"yaml\"}")
}

func (s *Server) validateSpec(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body []byte
		if r.Body != nil {
			var err error
			body, err = s.readBody(r)
			if err != nil {
				writeErr(w, http.StatusBadRequest, err)
				return
			}
		}
		r.Body = io.NopCloser(bytes.NewReader(body))
		if err := api.ValidateHTTPRequest(r, body); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) readBody(r *http.Request) ([]byte, error) {
	defer r.Body.Close()
	limited := io.LimitReader(r.Body, s.cfg.MaxYAMLBytes+1)
	b, err := io.ReadAll(limited)
	if err != nil {
		return nil, err
	}
	if int64(len(b)) > s.cfg.MaxYAMLBytes {
		return nil, fmt.Errorf("body exceeds MAX_YAML_BYTES (%d)", s.cfg.MaxYAMLBytes)
	}
	return b, nil
}

func (s *Server) requireTripID(w http.ResponseWriter, id string) bool {
	if err := itinerary.ValidateID(id); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return false
	}
	return true
}

func (s *Server) requireIdempotency(w http.ResponseWriter, r *http.Request) error {
	key := strings.TrimSpace(r.Header.Get("Idempotency-Key"))
	if key == "" {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("Idempotency-Key header required"))
		return fmt.Errorf("missing idempotency key")
	}
	if err := store.ValidateIdempotencyKey(key); err != nil {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("Idempotency-Key: %w", err))
		return err
	}
	if prev, ok, err := s.store.GetIdempotency(r.Context(), key); err == nil && ok {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("X-Idempotent-Replay", "true")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(prev)
		return fmt.Errorf("replayed")
	}
	return nil
}

func (s *Server) finishIdempotent(w http.ResponseWriter, r *http.Request, status int, res mutateResult) {
	b, _ := json.Marshal(res)
	b = append(b, '\n')
	key := strings.TrimSpace(r.Header.Get("Idempotency-Key"))
	if key != "" {
		if err := store.ValidateIdempotencyKey(key); err == nil {
			_ = s.store.PutIdempotency(r.Context(), key, b)
		}
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_, _ = w.Write(b)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}
