package pgvector

import "testing"

func TestFormat(t *testing.T) {
	got := Format([]float32{1, -0.5, 0.25})
	if got != "[1,-0.5,0.25]" {
		t.Fatalf("Format = %q", got)
	}
	if got := Format(nil); got != "[]" {
		t.Fatalf("Format(nil) = %q", got)
	}
}
