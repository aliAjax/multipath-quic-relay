package config_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/acme/multipath-quic-relay/internal/config"
	"github.com/acme/multipath-quic-relay/internal/observability"
	pkgerrors "github.com/acme/multipath-quic-relay/pkg/errors"
)

func TestConfigReadErrorChain(t *testing.T) {
	_, err := config.Load(filepath.Join(t.TempDir(), "missing.yaml"))
	if !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("read error should be os.ErrNotExist via errors.Is, got %v", err)
	}
}

func TestConfigYAMLErrorChain(t *testing.T) {
	bad := filepath.Join(t.TempDir(), "bad.yaml")
	if e := os.WriteFile(bad, []byte(": not valid"), 0644); e != nil {
		t.Fatal(e)
	}
	_, err := config.Load(bad)
	var pe *pkgerrors.Error
	if !errors.As(err, &pe) || pe.Kind != pkgerrors.Invalid {
		t.Fatalf("yaml error should be typed Invalid, got %v", err)
	}
}

func TestConfigEnvErrorChain(t *testing.T) {
	t.Setenv("RELAY_READ_TIMEOUT", "abc")
	_, err := config.Load("")
	var pe *pkgerrors.Error
	if !errors.As(err, &pe) || pe.Kind != pkgerrors.Invalid {
		t.Fatalf("env error should be typed Invalid, got %v", err)
	}
}

func TestConfigLogLevelClassify(t *testing.T) {
	err := pkgerrors.New(pkgerrors.NotFound, "config.Load", os.ErrNotExist)
	if got := observability.New().Level(err); got != "warn" {
		t.Fatalf("wrapped not-exist should be warn, got %s", got)
	}
}
