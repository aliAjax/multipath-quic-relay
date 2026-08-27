package errors

import (
	"errors"
	"fmt"
	"net"
	"os"
	"syscall"
)

type Kind string

const (
	Invalid     Kind = "invalid"
	Unsupported Kind = "unsupported"
	Conflict    Kind = "conflict"
	NotFound    Kind = "not_found"
	Exhausted   Kind = "exhausted"
)

type Error struct {
	Kind Kind
	Op   string
	Err  error
}

func (e *Error) Error() string {
	if e.Err == nil {
		return fmt.Sprintf("%s: %s", e.Kind, e.Op)
	}
	return fmt.Sprintf("%s: %s: %v", e.Kind, e.Op, e.Err)
}
func (e *Error) Unwrap() error { return e.Err }

func New(k Kind, op string, err error) *Error { return &Error{Kind: k, Op: op, Err: err} }

// Classify maps a system error to a Kind so callers can branch on category
// rather than parsing error strings. Returns "" for nil and Invalid for
// unrecognized errors, since at startup an unclassifiable bind/config failure
// is overwhelmingly a bad address or port.
func Classify(err error) Kind {
	if err == nil {
		return ""
	}
	if errors.Is(err, os.ErrNotExist) {
		return NotFound
	}
	var addrErr *net.AddrError
	if errors.As(err, &addrErr) {
		return Invalid
	}
	if errors.Is(err, syscall.EADDRINUSE) {
		return Conflict
	}
	if errors.Is(err, syscall.EACCES) {
		return Invalid
	}
	return Invalid
}
