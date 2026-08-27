package connection

import "errors"

var (
	ErrNotEstablished = errors.New("connection is not established")
	ErrStreamExists   = errors.New("stream already exists")
	ErrStreamLimit    = errors.New("stream limit exceeded")
	ErrFlowControl    = errors.New("flow control limit exceeded")
)
