package errors

import "fmt"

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
func (e *Error) Unwrap() error               { return e.Err }
func New(k Kind, op string, err error) error { return &Error{Kind: k, Op: op, Err: err} }
