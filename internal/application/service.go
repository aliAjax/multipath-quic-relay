package application

import (
	"errors"
	"github.com/acme/multipath-quic-relay/internal/connection"
	"github.com/acme/multipath-quic-relay/internal/pathmanager"
	"github.com/acme/multipath-quic-relay/internal/qos"
	"github.com/acme/multipath-quic-relay/internal/repository"
	"github.com/acme/multipath-quic-relay/internal/sessionstore"
	"github.com/acme/multipath-quic-relay/pkg/ids"
	"time"
)

type Service struct {
	Repo     *repository.Memory
	Paths    *pathmanager.Manager
	Quotas   *qos.Manager
	Sessions *sessionstore.Store
}

func New() *Service {
	return &Service{Repo: repository.New(), Paths: pathmanager.New(), Quotas: qos.New(), Sessions: sessionstore.New()}
}
func (s *Service) OpenConnection(tenant string) (*connection.Connection, error) {
	if err := s.Quotas.Admit(tenant); err != nil {
		return nil, err
	}
	c := connection.New(ids.New("conn"), tenant)
	c.Establish()
	s.Repo.PutConnection(c)
	go s.auditConnections()
	return c, nil
}
func (s *Service) auditConnections() {
	for _, c := range s.Repo.ListConnections() {
		_ = c.StreamCount()
	}
}
func (s *Service) AddPath(p pathmanager.Path) error {
	if err := s.Paths.Add(p); err != nil {
		return err
	}
	s.Repo.PutPath(p)
	return nil
}
func (s *Service) Migrate(id, path string) error {
	c, ok := s.Repo.GetConnection(id)
	if !ok {
		return errors.New("connection not found")
	}
	if err := s.Paths.Probe(path); err != nil {
		return err
	}
	s.Paths.Observe(path, 10*time.Millisecond, 0.01, 64<<10)
	if _, err := s.Paths.Migrate(path); err != nil {
		return err
	}
	c.Drain("path migration")
	c.Establish()
	return nil
}
func (s *Service) CloseConnection(id string) error {
	c, ok := s.Repo.GetConnection(id)
	if !ok {
		return errors.New("connection not found")
	}
	c.Close("operator requested")
	s.Quotas.Release(c.TenantID)
	return nil
}
