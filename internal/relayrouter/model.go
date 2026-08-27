package relayrouter

import (
	"errors"
	"net"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

type Cluster struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Region    string    `json:"region"`
	Version   uint64    `json:"version"`
	Enabled   bool      `json:"enabled"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}
type Listener struct {
	ID             string   `json:"id"`
	ClusterID      string   `json:"cluster_id"`
	Address        string   `json:"address"`
	ALPN           []string `json:"alpn"`
	CertificateRef string   `json:"certificate_ref"`
	MaxConnections int      `json:"max_connections"`
	Version        uint64   `json:"version"`
}
type Upstream struct {
	ID        string `json:"id"`
	ClusterID string `json:"cluster_id"`
	Address   string `json:"address"`
	SNI       string `json:"sni"`
	ALPN      string `json:"alpn"`
	Weight    int    `json:"weight"`
	Healthy   bool   `json:"healthy"`
	Drain     bool   `json:"drain"`
	Active    int    `json:"active"`
	State     string `json:"state"`
}
type Policy struct {
	ID          string   `json:"id"`
	TenantID    string   `json:"tenant_id"`
	SNIPattern  string   `json:"sni_pattern"`
	ALPN        []string `json:"alpn"`
	UpstreamIDs []string `json:"upstream_ids"`
	Priority    int      `json:"priority"`
	Version     uint64   `json:"version"`
	Enabled     bool     `json:"enabled"`
}
type Decision struct {
	PolicyID string    `json:"policy_id"`
	Upstream Upstream  `json:"upstream"`
	Reason   string    `json:"reason"`
	At       time.Time `json:"at"`
}
type Router struct {
	mu        sync.RWMutex
	clusters  map[string]Cluster
	listeners map[string]Listener
	upstreams map[string]Upstream
	policies  map[string]Policy
	cursor    map[string]int
}

func New() *Router {
	return &Router{clusters: map[string]Cluster{}, listeners: map[string]Listener{}, upstreams: map[string]Upstream{}, policies: map[string]Policy{}, cursor: map[string]int{}}
}
func (r *Router) PutCluster(c Cluster) error {
	if c.ID == "" || strings.TrimSpace(c.Name) == "" {
		return errors.New("cluster id and name required")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	now := time.Now().UTC()
	if old, ok := r.clusters[c.ID]; ok {
		if c.Version != old.Version {
			return errors.New("cluster version conflict")
		}
		c.Version++
		c.CreatedAt = old.CreatedAt
	} else {
		c.Version = 1
		c.CreatedAt = now
	}
	c.UpdatedAt = now
	r.clusters[c.ID] = c
	return nil
}
func (r *Router) GetCluster(id string) (Cluster, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	v, ok := r.clusters[id]
	return v, ok
}
func (r *Router) ListClusters() []Cluster {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]Cluster, 0, len(r.clusters))
	for _, v := range r.clusters {
		out = append(out, v)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}
func (r *Router) DeleteCluster(id string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, v := range r.listeners {
		if v.ClusterID == id {
			return errors.New("cluster has listeners")
		}
	}
	for _, v := range r.upstreams {
		if v.ClusterID == id {
			return errors.New("cluster has upstreams")
		}
	}
	if _, ok := r.clusters[id]; !ok {
		return errors.New("cluster not found")
	}
	delete(r.clusters, id)
	return nil
}
func (r *Router) PutListener(v Listener) error {
	if v.ID == "" || v.ClusterID == "" {
		return errors.New("listener id and cluster required")
	}
	if _, _, e := net.SplitHostPort(v.Address); e != nil {
		return errors.New("invalid listener address")
	}
	if v.MaxConnections < 1 {
		return errors.New("max_connections must be positive")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.clusters[v.ClusterID]; !ok {
		return errors.New("cluster not found")
	}
	if old, ok := r.listeners[v.ID]; ok {
		if v.Version != old.Version {
			return errors.New("listener version conflict")
		}
		v.Version++
	} else {
		v.Version = 1
	}
	r.listeners[v.ID] = v
	return nil
}
func (r *Router) ListListeners() []Listener {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]Listener, 0, len(r.listeners))
	for _, v := range r.listeners {
		out = append(out, v)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}
func (r *Router) PutUpstream(v Upstream) error {
	if v.ID == "" || v.ClusterID == "" {
		return errors.New("upstream id and cluster required")
	}
	if _, _, e := net.SplitHostPort(v.Address); e != nil {
		return errors.New("invalid upstream address")
	}
	if v.Weight < 1 || v.Weight > 1000 {
		return errors.New("weight outside 1..1000")
	}
	if v.State == "" {
		v.State = "active"
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.clusters[v.ClusterID]; !ok {
		return errors.New("cluster not found")
	}
	r.upstreams[v.ID] = v
	return nil
}
func (r *Router) SetHealth(id string, healthy bool) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	v, ok := r.upstreams[id]
	if !ok {
		return errors.New("upstream not found")
	}
	v.Healthy = healthy
	if !healthy {
		v.State = "failed"
	}
	r.upstreams[id] = v
	return nil
}
func (r *Router) SetDrain(id string, drain bool) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	v, ok := r.upstreams[id]
	if !ok {
		return errors.New("upstream not found")
	}
	v.Drain = drain
	r.upstreams[id] = v
	return nil
}
func (r *Router) ListUpstreams() []Upstream {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]Upstream, 0, len(r.upstreams))
	for _, v := range r.upstreams {
		out = append(out, v)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}
func (r *Router) PutPolicy(v Policy) error {
	if v.ID == "" || v.TenantID == "" || len(v.UpstreamIDs) == 0 {
		return errors.New("policy id tenant and upstream required")
	}
	if _, e := regexp.Compile(v.SNIPattern); e != nil {
		return errors.New("invalid sni pattern")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, id := range v.UpstreamIDs {
		if _, ok := r.upstreams[id]; !ok {
			return errors.New("policy references unknown upstream")
		}
	}
	if old, ok := r.policies[v.ID]; ok {
		if v.Version != old.Version {
			return errors.New("policy version conflict")
		}
		v.Version++
	} else {
		v.Version = 1
	}
	r.policies[v.ID] = v
	return nil
}
func (r *Router) ListPolicies() []Policy {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]Policy, 0, len(r.policies))
	for _, v := range r.policies {
		out = append(out, v)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Priority == out[j].Priority {
			return out[i].ID < out[j].ID
		}
		return out[i].Priority > out[j].Priority
	})
	return out
}
func (r *Router) Route(tenant, sni, alpn string) (Decision, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var ps []Policy
	for _, p := range r.policies {
		if !p.Enabled || p.TenantID != tenant {
			continue
		}
		m, e := regexp.MatchString(p.SNIPattern, sni)
		if e != nil || !m || !contains(p.ALPN, alpn) {
			continue
		}
		ps = append(ps, p)
	}
	sort.Slice(ps, func(i, j int) bool { return ps[i].Priority > ps[j].Priority })
	for _, p := range ps {
		var candidates []Upstream
		for _, id := range p.UpstreamIDs {
			u := r.upstreams[id]
			if u.Healthy && !u.Drain && u.State == "active" && u.ALPN == alpn {
				for i := 0; i < u.Weight; i++ {
					candidates = append(candidates, u)
				}
			}
		}
		if len(candidates) == 0 {
			continue
		}
		i := r.cursor[p.ID] % len(candidates)
		r.cursor[p.ID]++
		u := candidates[i]
		u.Active++
		r.upstreams[u.ID] = u
		return Decision{PolicyID: p.ID, Upstream: u, Reason: "highest-priority matching healthy upstream", At: time.Now().UTC()}, nil
	}
	return Decision{}, errors.New("no route")
}
func (r *Router) ReleaseUpstream(id string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	u, ok := r.upstreams[id]
	if ok && u.Active > 0 {
		u.Active--
		r.upstreams[id] = u
	}
}
func contains(xs []string, x string) bool {
	for _, v := range xs {
		if v == x {
			return true
		}
	}
	return false
}
