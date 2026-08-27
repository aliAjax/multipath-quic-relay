package httptransport

import (
	"encoding/json"
	"github.com/acme/multipath-quic-relay/internal/application"
	"github.com/acme/multipath-quic-relay/internal/connection"
	"github.com/acme/multipath-quic-relay/internal/pathmanager"
	"github.com/acme/multipath-quic-relay/internal/qos"
	"net/http"
	"strings"
	"time"
)

type Server struct{ App *application.Service }

func New(a *application.Service) *Server { return &Server{App: a} }
func (s *Server) Handler() http.Handler {
	m := http.NewServeMux()
	m.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) { write(w, 200, map[string]any{"status": "ok"}) })
	m.HandleFunc("/readyz", func(w http.ResponseWriter, _ *http.Request) { write(w, 200, map[string]any{"status": "ready"}) })
	m.HandleFunc("/api/v1/connections", s.connections)
	m.HandleFunc("/api/v1/connections/", s.connectionAction)
	m.HandleFunc("/api/v1/paths", s.paths)
	m.HandleFunc("/api/v1/quotas", s.quotas)
	m.HandleFunc("/api/v1/metrics/snapshots", func(w http.ResponseWriter, _ *http.Request) {
		write(w, 200, map[string]any{"connections": len(s.App.Repo.ListConnections()), "paths": len(s.App.Repo.ListPaths()), "time": time.Now()})
	})
	return m
}
func (s *Server) connections(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		conns := s.App.Repo.ListConnections()
		out := make([]map[string]any, 0, len(conns))
		for _, c := range conns {
			snap := c.Snapshot()
			out = append(out, map[string]any{"id": snap["id"], "tenant_id": snap["tenant_id"], "state": string(snap["state"].(connection.State)), "streams": snap["streams"]})
		}
		write(w, 200, out)
	case http.MethodPost:
		var in struct {
			TenantID string `json:"tenant_id"`
		}
		if json.NewDecoder(r.Body).Decode(&in) != nil || in.TenantID == "" {
			write(w, 400, map[string]string{"error": "tenant_id required"})
			return
		}
		c, e := s.App.OpenConnection(in.TenantID)
		if e != nil {
			write(w, 429, map[string]string{"error": e.Error()})
			return
		}
		write(w, 201, c.Snapshot())
	default:
		w.WriteHeader(405)
	}
}
func (s *Server) connectionAction(w http.ResponseWriter, r *http.Request) {
	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	if len(parts) < 4 {
		write(w, 404, nil)
		return
	}
	id := parts[3]
	if r.Method == http.MethodDelete {
		if e := s.App.CloseConnection(id); e != nil {
			write(w, 404, map[string]string{"error": e.Error()})
			return
		}
		write(w, 200, map[string]string{"status": "closed"})
		return
	}
	write(w, 404, map[string]string{"error": "unsupported action"})
}
func (s *Server) paths(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		write(w, 200, s.App.Paths.List())
		return
	}
	if r.Method != http.MethodPost {
		w.WriteHeader(405)
		return
	}
	var p pathmanager.Path
	if json.NewDecoder(r.Body).Decode(&p) != nil {
		write(w, 400, map[string]string{"error": "invalid json"})
		return
	}
	if e := s.App.AddPath(p); e != nil {
		write(w, 409, map[string]string{"error": e.Error()})
		return
	}
	write(w, 201, p)
}
func (s *Server) quotas(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		write(w, 200, s.App.Quotas.List())
		return
	}
	if r.Method != http.MethodPost {
		w.WriteHeader(405)
		return
	}
	var q qos.TenantQuota
	if json.NewDecoder(r.Body).Decode(&q) != nil {
		write(w, 400, map[string]string{"error": "invalid json"})
		return
	}
	if e := s.App.Quotas.Set(q); e != nil {
		write(w, 400, map[string]string{"error": e.Error()})
		return
	}
	write(w, 201, q)
}
func write(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
