package controllers

import (
	"testing"
	"time"
)

func TestWeekStartIsMonday(t *testing.T) {
	// a Wednesday
	got := weekStart(time.Date(2026, 12, 9, 15, 4, 5, 0, time.UTC))
	want := time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC)
	if !got.Equal(want) {
		t.Errorf("weekStart = %s, want %s", got, want)
	}
}

func TestWeekStartOnAMondayIsThatDay(t *testing.T) {
	got := weekStart(time.Date(2026, 12, 7, 23, 59, 0, 0, time.UTC))
	want := time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC)
	if !got.Equal(want) {
		t.Errorf("weekStart = %s, want %s", got, want)
	}
}

func TestWeekStartOnASundayIsTheMondayBefore(t *testing.T) {
	// Go's week starts on Sunday; a weekly budget read on Sunday evening must still
	// belong to the week that began six days earlier
	got := weekStart(time.Date(2026, 12, 13, 22, 0, 0, 0, time.UTC))
	want := time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC)
	if !got.Equal(want) {
		t.Errorf("weekStart = %s, want %s", got, want)
	}
}

func TestWeekStartIsInUTC(t *testing.T) {
	zone := time.FixedZone("elsewhere", 11*3600)
	got := weekStart(time.Date(2026, 12, 8, 9, 0, 0, 0, zone))
	want := time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC)
	if !got.Equal(want) {
		t.Errorf("weekStart = %s, want %s", got, want)
	}
}

func TestGrantNameChangesWithTheRole(t *testing.T) {
	reader := grantName("chainee-project-reader", "mary")
	maintainer := grantName("chainee-project-maintainer", "mary")
	if reader == maintainer {
		t.Fatal("both roles produce the same binding, so a demotion would keep its powers")
	}
	if reader != "chainee-reader-mary" || maintainer != "chainee-maintainer-mary" {
		t.Errorf("names = %q, %q", reader, maintainer)
	}
}
