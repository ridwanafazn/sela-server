package conversation

import "testing"

func TestCleanTitle(t *testing.T) {
	cases := map[string]string{
		`"Revisi Malam Hari."`:                  "revisi malam hari",
		"rencana pindah kos yang baru sekali\n": "rencana pindah kos yang",
		"**capek - kuliah**":                    "capek kuliah",
		"halo":                                  "",
		"":                                      "",
	}
	for in, want := range cases {
		if got := cleanTitle(in); got != want {
			t.Errorf("cleanTitle(%q) = %q, want %q", in, got, want)
		}
	}
}
