package observability

import (
	"encoding/json"
	"log"
	"os"
	"time"

	"github.com/acme/multipath-quic-relay/pkg/errors"
)

type Logger struct{ l *log.Logger }

func New() *Logger { return &Logger{log.New(os.Stdout, "", 0)} }
func (x *Logger) Event(level, msg string, fields map[string]any) {
	m := map[string]any{"ts": time.Now().UTC().Format(time.RFC3339Nano), "level": level, "msg": msg}
	for k, v := range fields {
		m[k] = v
	}
	b, _ := json.Marshal(m)
	x.l.Print(string(b))
}
func (x *Logger) Level(err error) string {
	if err == nil {
		return "info"
	}
	if os.IsNotExist(err) {
		return "warn"
	}
	switch errors.Classify(err) {
	case errors.NotFound:
		return "warn"
	case errors.Conflict:
		return "warn"
	case errors.Exhausted:
		return "warn"
	case errors.Invalid, errors.Unsupported:
		return "error"
	default:
		return "error"
	}
}
