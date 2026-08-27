package config

import (
	"fmt"
	"os"
	"strconv"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/acme/multipath-quic-relay/pkg/errors"
)

type Config struct {
	HTTPAddr        string        `yaml:"http_addr"`
	UDPAddr         string        `yaml:"udp_addr"`
	ReadTimeout     time.Duration `yaml:"read_timeout"`
	ShutdownTimeout time.Duration `yaml:"shutdown_timeout"`
	LogLevel        string        `yaml:"log_level"`
}

func Default() Config {
	return Config{HTTPAddr: ":8080", UDPAddr: ":4433", ReadTimeout: 10 * time.Second, ShutdownTimeout: 10 * time.Second, LogLevel: "info"}
}
func Load(path string) (Config, error) {
	c := Default()
	if path != "" {
		b, e := os.ReadFile(path)
		if e != nil {
			return c, errors.New(errors.Classify(e), "config.load", e)
		}
		if e = yaml.Unmarshal(b, &c); e != nil {
			return c, errors.New(errors.Invalid, "config.parse", e)
		}
	}
	if v := os.Getenv("RELAY_HTTP_ADDR"); v != "" {
		c.HTTPAddr = v
	}
	if v := os.Getenv("RELAY_UDP_ADDR"); v != "" {
		c.UDPAddr = v
	}
	if v := os.Getenv("RELAY_READ_TIMEOUT"); v != "" {
		n, e := strconv.Atoi(v)
		if e != nil {
			return c, errors.New(errors.Invalid, "config.parse", e)
		}
		c.ReadTimeout = time.Duration(n) * time.Second
	}
	if c.HTTPAddr == "" || c.UDPAddr == "" {
		return c, errors.New(errors.Invalid, "config.validate", fmt.Errorf("addresses must not be empty"))
	}
	return c, nil
}
