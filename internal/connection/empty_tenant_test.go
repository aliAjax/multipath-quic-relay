package connection

import "testing"

func TestConnectionEmptyTenantAddStreamDoesNotPanic(t *testing.T) {
	c := New("x", "")
	c.Establish()
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("empty tenant add stream should not panic: %v", r)
		}
	}()
	if err := c.AddStream(1, 0); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestConnectionEmptyTenantAddPathDoesNotPanic(t *testing.T) {
	c := New("x", "")
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("empty tenant add path should not panic: %v", r)
		}
	}()
	if err := c.AddPath("p", "127.0.0.1:4433"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}
