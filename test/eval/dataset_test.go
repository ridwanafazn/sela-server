package eval

import (
	"testing"
)

func TestDatasetShapeAndCoverage(t *testing.T) {
	data, err := Load()
	if err != nil {
		t.Fatalf("load dataset: %v", err)
	}
	if data.Version != "1.0.0" {
		t.Errorf("version = %q, want 1.0.0", data.Version)
	}
	for _, problem := range data.Validate() {
		t.Error(problem)
	}
}
