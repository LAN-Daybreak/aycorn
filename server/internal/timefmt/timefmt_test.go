package timefmt_test

import (
	"testing"
	"time"

	"github.com/waseem-polus/aycorn/server/internal/timefmt"
)

func TestTimefmt(t *testing.T) {
	for _, tc := range []struct {
		in, want string
		wantErr  bool
	}{
		{"2026-08-22T23:59:59.999+02:00", "2026-08-22T21:59:59Z", false},
		{"2026-08-22T23:30:00-05:00", "2026-08-23T04:30:00Z", false},
		{"2026-08-22 21:59:59", "", true},
	} {
		got, err := timefmt.Normalize(tc.in)
		if (err != nil) != tc.wantErr || (!tc.wantErr && got != tc.want) {
			t.Errorf("Normalize(%q) = (%q, %v), want (%q, err=%v)", tc.in, got, err, tc.want, tc.wantErr)
		}
	}
	ts := time.Date(2026, 8, 22, 23, 59, 59, 999_000_000, time.FixedZone("UTC+2", 2*3600))
	if timefmt.Format(nil) != nil || timefmt.Format(&ts) != "2026-08-22T21:59:59Z" {
		t.Fatalf("Format(nil)=%v Format(ts)=%v", timefmt.Format(nil), timefmt.Format(&ts))
	}
}
