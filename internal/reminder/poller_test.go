package reminder

import (
	"strings"
	"testing"
	"time"
)

func TestEmbed(t *testing.T) {
	start := time.Date(2025, 7, 11, 20, 0, 0, 0, time.UTC)
	r := WithArtist{ArtistName: "Artist", Stage: "Main", StartsAt: start, EndsAt: start.Add(time.Hour)}
	for _, c := range []struct {
		before time.Duration
		want   string
	}{
		{30*time.Minute - 25*time.Second, "in 30 minutes"}, // posted late in the polling interval
		{time.Minute, "in 1 minute"},
		{0, "On Stage Now"},
		{-10 * time.Minute, "On Stage Now"},
	} {
		if got := embed(r, start.Add(-c.before), time.UTC).Title; !strings.HasSuffix(strings.TrimSuffix(got, "!"), c.want) {
			t.Errorf("%v before the set: title = %q, want it to end with %q", c.before, got, c.want)
		}
	}
}
