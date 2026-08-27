package pathmanager

import "testing"

func TestPathManagerDefaultAddDoesNotPanic(t *testing.T) {
	m := New()
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("new manager add should not panic: %v", r)
		}
	}()
	if err := m.Add(Path{ID: "p", Address: "127.0.0.1:4433"}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}
