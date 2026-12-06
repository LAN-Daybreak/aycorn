package timefmt_test

import (
	"testing"
	"time"

	"github.com/waseem-polus/aycorn/server/internal/timefmt"
)

func TestTimefmt(t *testing.T) {
	cases := []struct {
		in      string
		want    string
		wantErr bool
	}{
		{"2026-08-22T23:59:59.999+02:00", "2026-08-22T21:59:59Z", false},
		{"2026-08-22T23:30:00-05:00", "2026-08-23T04:30:00Z", false},
		{"2026-08-22T21:59:59.123Z", "2026-08-22T21:59:59Z", false},
		{"2026-08-22T21:59:59Z", "2026-08-22T21:59:59Z", false},
		{"2026-08-22 21:59:59", "", true},
		{"not-a-date", "", true},
	}
	for _, tc := range cases {
		got, err := timefmt.Normalize(tc.in)
		if tc.wantErr {
			if err == nil {
				t.Errorf("Normalize(%q): expected error, got %q", tc.in, got)
			}
			continue
		}
		if err != nil || got != tc.want {
			t.Errorf("Normalize(%q) = (%q, %v), want (%q, nil)", tc.in, got, err, tc.want)
		}
	}

	if got := timefmt.Format(nil); got != nil {
		t.Fatalf("Format(nil) = %v, want nil", got)
	}
	loc := time.FixedZone("UTC+2", 2*3600)
	ts := time.Date(2026, 8, 22, 23, 59, 59, 999_000_000, loc)
	if got := timefmt.Format(&ts); got != "2026-08-22T21:59:59Z" {
		t.Fatalf("Format(ts) = %v, want 2026-08-22T21:59:59Z", got)
	}
}
