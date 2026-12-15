package age

import (
	"testing"
	"time"
)

func TestYears(t *testing.T) {
	birth := time.Date(2000, 3, 10, 0, 0, 0, 0, time.UTC)
	// 9 March in UTC is already 10 March in Jakarta.
	now := time.Date(2026, 3, 9, 20, 0, 0, 0, time.UTC)

	if got := Years(birth, now, "UTC"); got != 25 {
		t.Errorf("Years in UTC = %d, want 25", got)
	}
	if got := Years(birth, now, "Asia/Jakarta"); got != 26 {
		t.Errorf("Years in Jakarta = %d, want 26", got)
	}
}
