package handlers

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/Discard3700/discord-festival-bot/internal/lineup"
)

func TestJoinLines(t *testing.T) {
	lines := []string{"first", "second", "third"}
	if got := joinLines(lines, len("first\nsecond\nthird")); got != "first\nsecond\nthird" {
		t.Errorf("exact fit = %q", got)
	}
	long := []string{strings.Repeat("a", 50), strings.Repeat("b", 50), strings.Repeat("c", 50)}
	if got, want := joinLines(long, 140), long[0]+"\n"+long[1]+"\n"+moreLine; got != want {
		t.Errorf("too long = %q, want %q", got, want)
	}
}

func bigLineup(days, stages, sets int) []lineup.Artist {
	var out []lineup.Artist
	start := time.Date(2025, 7, 11, 12, 0, 0, 0, time.UTC)
	for d := range days {
		for st := range stages {
			for n := range sets {
				at := start.AddDate(0, 0, d).Add(time.Duration(n) * time.Minute)
				out = append(out, lineup.Artist{
					Name: fmt.Sprintf("An Artist With a Långish Name %d", n), Stage: fmt.Sprintf("Stage %d", st),
					StartsAt: at, EndsAt: at.Add(time.Hour),
				})
			}
		}
	}
	return out
}

func TestEmbedFieldsStayWithinDiscordLimits(t *testing.T) {
	for name, groups := range map[string][]lineGroup{
		"long schedule": scheduleGroups(bigLineup(10, 5, 20), time.UTC),
		"many days":     scheduleGroups(bigLineup(40, 1, 5), time.UTC),
		"busy day":      dayGroups(bigLineup(1, 30, 40), time.UTC),
	} {
		fields := embedFields(groups)
		if len(fields) == 0 || len(fields) > 25 {
			t.Errorf("%s: %d fields", name, len(fields))
		}
		total := 0
		for _, f := range fields {
			if f.Value == "" || len(f.Value) > 1024 {
				t.Errorf("%s: field %q is %d bytes", name, f.Name, len(f.Value))
			}
			total += len(f.Name) + len(f.Value)
		}
		if total > maxFieldsTotal {
			t.Errorf("%s: fields total %d", name, total)
		}
	}
}

func TestSmallScheduleIsShownInFull(t *testing.T) {
	fields := embedFields(scheduleGroups(bigLineup(3, 2, 2), time.UTC))
	if len(fields) != 3 || fields[0].Name != "Friday, Jul 11" {
		t.Fatalf("fields = %+v", fields)
	}
	for _, f := range fields {
		if strings.Contains(f.Value, moreLine) || strings.Count(f.Value, "•") != 4 {
			t.Errorf("%s is incomplete: %q", f.Name, f.Value)
		}
	}
}
