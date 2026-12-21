package handlers

import (
	"context"
	"errors"
	"fmt"
	"log"
	"time"

	"github.com/bwmarrin/discordgo"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Discard3700/discord-festival-bot/internal/lineup"
)

type options = []*discordgo.ApplicationCommandInteractionDataOption

var festivalOption = &discordgo.ApplicationCommandOption{
	Type:        discordgo.ApplicationCommandOptionString,
	Name:        "festival",
	Description: "Festival slug (defaults to active/upcoming festival)",
	Required:    false,
}

var lineupCommand = &discordgo.ApplicationCommand{
	Name:        "lineup",
	Description: "Browse the festival lineup",
	Options: []*discordgo.ApplicationCommandOption{
		{
			Type:        discordgo.ApplicationCommandOptionSubCommand,
			Name:        "now",
			Description: "What's playing right now",
			Options:     []*discordgo.ApplicationCommandOption{festivalOption},
		},
		{
			Type:        discordgo.ApplicationCommandOptionSubCommand,
			Name:        "next",
			Description: "Sets starting in the next hour",
			Options:     []*discordgo.ApplicationCommandOption{festivalOption},
		},
		{
			Type:        discordgo.ApplicationCommandOptionSubCommand,
			Name:        "day",
			Description: "All sets on a given festival day",
			Options: []*discordgo.ApplicationCommandOption{
				{
					Type:        discordgo.ApplicationCommandOptionString,
					Name:        "day",
					Description: "Day name (e.g. Friday, Saturday)",
					Required:    true,
				},
				{
					Type:        discordgo.ApplicationCommandOptionString,
					Name:        "stage",
					Description: "Filter by stage name",
					Required:    false,
				},
				festivalOption,
			},
		},
		{
			Type:        discordgo.ApplicationCommandOptionSubCommand,
			Name:        "schedule",
			Description: "Full schedule for a festival, grouped by day",
			Options:     []*discordgo.ApplicationCommandOption{festivalOption},
		},
		{
			Type:        discordgo.ApplicationCommandOptionSubCommand,
			Name:        "artist",
			Description: "Look up a specific artist's set time",
			Options: []*discordgo.ApplicationCommandOption{
				{
					Type:        discordgo.ApplicationCommandOptionString,
					Name:        "name",
					Description: "Artist name (partial match)",
					Required:    true,
				},
				festivalOption,
			},
		},
	},
}

func lineupHandler(ctx context.Context, s *discordgo.Session, i *discordgo.InteractionCreate, pool *pgxpool.Pool) {
	sub := i.ApplicationCommandData().Options[0]
	switch sub.Name {
	case "now":
		lineupNow(ctx, s, i, pool, sub.Options)
	case "next":
		lineupNext(ctx, s, i, pool, sub.Options)
	case "day":
		lineupDay(ctx, s, i, pool, sub.Options)
	case "schedule":
		lineupSchedule(ctx, s, i, pool, sub.Options)
	case "artist":
		lineupArtist(ctx, s, i, pool, sub.Options)
	default:
		respond(s, i, "Unknown subcommand.")
	}
}

// resolveFestival looks up the festival option, or the default festival if it
// wasn't given. If that fails it tells the user and returns false.
func resolveFestival(ctx context.Context, s *discordgo.Session, i *discordgo.InteractionCreate, pool *pgxpool.Pool, opts options) (*lineup.Festival, bool) {
	var fest *lineup.Festival
	var err error
	notFound := "❌ No festivals found — run `make import` first."
	if slug := optString(opts, "festival"); slug != "" {
		notFound = fmt.Sprintf("❌ Festival %q not found.", slug)
		fest, err = lineup.FestivalBySlug(ctx, pool, slug)
	} else {
		fest, err = lineup.DefaultFestival(ctx, pool)
	}

	switch {
	case err == nil:
		return fest, true
	case errors.Is(err, lineup.ErrNoFestival):
		respond(s, i, notFound)
	default:
		log.Printf("resolve festival: %v", err)
		respond(s, i, "Failed to look up the festival.")
	}
	return nil, false
}

func lineupNow(ctx context.Context, s *discordgo.Session, i *discordgo.InteractionCreate, pool *pgxpool.Pool, opts options) {
	fest, ok := resolveFestival(ctx, s, i, pool, opts)
	if !ok {
		return
	}
	artists, err := lineup.NowPlaying(ctx, pool, fest.ID)
	if err != nil {
		log.Printf("lineup now: %v", err)
		respond(s, i, "Failed to fetch lineup.")
		return
	}
	if len(artists) == 0 {
		respond(s, i, fmt.Sprintf("Nothing is playing right now at **%s**.", fest.Name))
		return
	}
	loc := festivalLoc()
	respondEmbed(s, i, &discordgo.MessageEmbed{
		Title: fmt.Sprintf("🎵 Now Playing — %s", fest.Name),
		Color: 0x1DB954,
		Description: formatList(artists, func(a lineup.Artist) string {
			return fmt.Sprintf("**%s** — %s *(until %s)*", a.Name, a.Stage, fmtTime(a.EndsAt, loc))
		}),
	})
}

func lineupNext(ctx context.Context, s *discordgo.Session, i *discordgo.InteractionCreate, pool *pgxpool.Pool, opts options) {
	fest, ok := resolveFestival(ctx, s, i, pool, opts)
	if !ok {
		return
	}
	artists, err := lineup.NextPlaying(ctx, pool, fest.ID)
	if err != nil {
		log.Printf("lineup next: %v", err)
		respond(s, i, "Failed to fetch lineup.")
		return
	}
	if len(artists) == 0 {
		respond(s, i, fmt.Sprintf("Nothing starting in the next hour at **%s**.", fest.Name))
		return
	}
	loc := festivalLoc()
	respondEmbed(s, i, &discordgo.MessageEmbed{
		Title: fmt.Sprintf("⏭️ Up Next — %s", fest.Name),
		Color: 0xF59E0B,
		Description: formatList(artists, func(a lineup.Artist) string {
			return fmt.Sprintf("**%s** — %s *(at %s)*", a.Name, a.Stage, fmtTime(a.StartsAt, loc))
		}),
	})
}

func lineupDay(ctx context.Context, s *discordgo.Session, i *discordgo.InteractionCreate, pool *pgxpool.Pool, opts options) {
	dayStr := optString(opts, "day")
	stage := optString(opts, "stage")

	day, ok := lineup.ParseWeekday(dayStr)
	if !ok {
		respond(s, i, fmt.Sprintf("Unknown day %q. Try Friday, Saturday, etc.", dayStr))
		return
	}

	fest, ok := resolveFestival(ctx, s, i, pool, opts)
	if !ok {
		return
	}

	loc := festivalLoc()
	artists, err := lineup.ByDay(ctx, pool, fest.ID, day, stage, loc)
	if err != nil {
		log.Printf("lineup day: %v", err)
		respond(s, i, "Failed to fetch lineup.")
		return
	}

	dayTitle := day.String()
	if len(artists) == 0 {
		msg := fmt.Sprintf("No sets found for **%s** at %s.", dayTitle, fest.Name)
		if stage != "" {
			msg = fmt.Sprintf("No sets found for **%s** on %s at %s.", dayTitle, stage, fest.Name)
		}
		respond(s, i, msg)
		return
	}

	title := fmt.Sprintf("📅 %s — %s", dayTitle, fest.Name)
	if stage != "" {
		title = fmt.Sprintf("📅 %s · %s — %s", dayTitle, stage, fest.Name)
	}
	respondEmbed(s, i, &discordgo.MessageEmbed{
		Title:  title,
		Color:  0x6366F1,
		Fields: embedFields(dayGroups(artists, loc)),
	})
}

func lineupArtist(ctx context.Context, s *discordgo.Session, i *discordgo.InteractionCreate, pool *pgxpool.Pool, opts options) {
	name := optString(opts, "name")

	fest, ok := resolveFestival(ctx, s, i, pool, opts)
	if !ok {
		return
	}

	artists, err := lineup.ByArtist(ctx, pool, fest.ID, name)
	if err != nil {
		log.Printf("lineup artist: %v", err)
		respond(s, i, "Failed to fetch lineup.")
		return
	}
	if len(artists) == 0 {
		respond(s, i, fmt.Sprintf("No artists matching %q at **%s**.", name, fest.Name))
		return
	}

	loc := festivalLoc()
	respondEmbed(s, i, &discordgo.MessageEmbed{
		Title: fmt.Sprintf("🎤 Artist Search — %s", fest.Name),
		Color: 0xEC4899,
		Description: formatList(artists, func(a lineup.Artist) string {
			return fmt.Sprintf("**%s** — %s\n%s – %s (%s)",
				a.Name, a.Stage,
				fmtTime(a.StartsAt, loc), fmtTime(a.EndsAt, loc),
				a.StartsAt.In(loc).Format("Monday"),
			)
		}),
	})
}

func lineupSchedule(ctx context.Context, s *discordgo.Session, i *discordgo.InteractionCreate, pool *pgxpool.Pool, opts options) {
	fest, ok := resolveFestival(ctx, s, i, pool, opts)
	if !ok {
		return
	}

	artists, err := lineup.AllArtists(ctx, pool, fest.ID)
	if err != nil {
		log.Printf("lineup schedule: %v", err)
		respond(s, i, "Failed to fetch lineup.")
		return
	}
	if len(artists) == 0 {
		respond(s, i, fmt.Sprintf("No sets found for **%s**. Import a lineup first.", fest.Name))
		return
	}

	respondEmbed(s, i, &discordgo.MessageEmbed{
		Title:  fmt.Sprintf("📋 Full Schedule — %s", fest.Name),
		Color:  0x8B5CF6,
		Fields: embedFields(scheduleGroups(artists, festivalLoc())),
	})
}

// dayGroups lists one day's sets under each stage.
func dayGroups(artists []lineup.Artist, loc *time.Location) []lineGroup {
	groups := groupBy(artists, func(a lineup.Artist) string { return a.Stage })
	out := make([]lineGroup, len(groups))
	for n, stage := range groups {
		out[n].name = stage.key
		for _, a := range stage.artists {
			out[n].lines = append(out[n].lines,
				fmt.Sprintf("**%s** %s–%s", a.Name, fmtTime(a.StartsAt, loc), fmtTime(a.EndsAt, loc)))
		}
	}
	return out
}

// scheduleGroups lists every set under each day, split by stage.
func scheduleGroups(artists []lineup.Artist, loc *time.Location) []lineGroup {
	days := groupBy(artists, func(a lineup.Artist) string { return a.StartsAt.In(loc).Format("Monday, Jan 2") })
	out := make([]lineGroup, len(days))
	for n, day := range days {
		out[n].name = day.key
		for _, stage := range groupBy(day.artists, func(a lineup.Artist) string { return a.Stage }) {
			out[n].lines = append(out[n].lines, "**"+stage.key+"**")
			for _, a := range stage.artists {
				out[n].lines = append(out[n].lines,
					fmt.Sprintf("• %s  %s–%s", a.Name, fmtTime(a.StartsAt, loc), fmtTime(a.EndsAt, loc)))
			}
		}
	}
	return out
}

type artistGroup struct {
	key     string
	artists []lineup.Artist
}

// groupBy splits artists by key, keeping the order in which keys first appear.
func groupBy(artists []lineup.Artist, key func(lineup.Artist) string) []artistGroup {
	var groups []artistGroup
	index := map[string]int{}
	for _, a := range artists {
		k := key(a)
		n, seen := index[k]
		if !seen {
			n = len(groups)
			index[k] = n
			groups = append(groups, artistGroup{key: k})
		}
		groups[n].artists = append(groups[n].artists, a)
	}
	return groups
}

func formatList(artists []lineup.Artist, line func(lineup.Artist) string) string {
	lines := make([]string, len(artists))
	for n, a := range artists {
		lines[n] = line(a)
	}
	return joinLines(lines, maxDescription)
}

func fmtTime(t time.Time, loc *time.Location) string {
	return t.In(loc).Format("3:04 PM")
}

var globalLoc *time.Location

func SetFestivalLoc(loc *time.Location) { globalLoc = loc }

func festivalLoc() *time.Location {
	if globalLoc != nil {
		return globalLoc
	}
	return time.UTC
}

func optString(opts options, name string) string {
	for _, o := range opts {
		if o.Name == name {
			return o.StringValue()
		}
	}
	return ""
}
