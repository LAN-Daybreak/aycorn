package timefmt_test

import (
	"testing"
	"time"

	"github.com/waseem-polus/aycorn/server/internal/timefmt"
)

func TestTimefmt(t *testing.T) {
	if got, err := timefmt.Normalize("2026-08-22T23:30:00.999-05:00"); err != nil || got != "2026-08-23T04:30:00Z" {
		t.Fatalf("Normalize valid = (%q, %v)", got, err)
	}
	if _, err := timefmt.Normalize("2026-08-22 21:59:59"); err == nil {
		t.Fatal("Normalize should reject space-separated timestamp")
	}
	ts := time.Date(2026, 8, 22, 23, 59, 59, 999_000_000, time.FixedZone("UTC+2", 2*3600))
	if timefmt.Format(nil) != nil || timefmt.Format(&ts) != "2026-08-22T21:59:59Z" {
		t.Fatalf("Format(nil)=%v Format(ts)=%v", timefmt.Format(nil), timefmt.Format(&ts))
	}
}
