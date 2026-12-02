package mailer

import "testing"

func TestEnvelopeAddress(t *testing.T) {
	tests := []struct {
		name string
		from string
		want string
	}{
		{
			name: "bare address",
			from: "ridwanafzn@gmail.com",
			want: "ridwanafzn@gmail.com",
		},
		{
			name: "display name",
			from: "SELA <ridwanafzn@gmail.com>",
			want: "ridwanafzn@gmail.com",
		},
		{
			name: "display name with surrounding spaces",
			from: "  SELA <no-reply@example.com>  ",
			want: "no-reply@example.com",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := envelopeAddress(test.from); got != test.want {
				t.Fatalf("envelopeAddress(%q) = %q, want %q", test.from, got, test.want)
			}
		})
	}
}
