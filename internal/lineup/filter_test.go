package lineup

import (
	"testing"
	"time"
)

func TestFilterDayUsesTheFestivalTimezone(t *testing.T) {
	chicago, err := time.LoadLocation("America/Chicago")
	if err != nil {
		t.Fatal(err)
	}
	// 9 PM Friday in Chicago is already Saturday in UTC.
	late := Artist{Name: "late", StartsAt: time.Date(2025, 7, 12, 2, 0, 0, 0, time.UTC)}
	next := Artist{Name: "next", StartsAt: time.Date(2025, 7, 12, 20, 0, 0, 0, time.UTC)}

	got := filterDay([]Artist{late, next}, time.Friday, chicago)
	if len(got) != 1 || got[0].Name != "late" {
		t.Errorf("Friday in Chicago = %+v, want only the late set", got)
	}
}
