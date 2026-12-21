package reminder

import (
	"context"
	"fmt"
	"log"
	"math"
	"sync"
	"time"

	"github.com/bwmarrin/discordgo"
	"github.com/jackc/pgx/v5/pgxpool"
)

const pollInterval = 30 * time.Second

// Poller checks for due reminders every 30 s and posts them to Discord.
type Poller struct {
	session *discordgo.Session
	pool    *pgxpool.Pool
	loc     *time.Location
	cancel  context.CancelFunc
	wg      sync.WaitGroup
}

func NewPoller(session *discordgo.Session, pool *pgxpool.Pool, loc *time.Location) *Poller {
	return &Poller{session: session, pool: pool, loc: loc, cancel: func() {}}
}

func (p *Poller) Start() {
	ctx, cancel := context.WithCancel(context.Background())
	p.cancel = cancel
	p.wg.Go(func() { p.run(ctx) })
}

// Stop waits for a reminder being posted to be marked as sent. Otherwise it
// would be posted again after a restart.
func (p *Poller) Stop() {
	p.cancel()
	p.wg.Wait()
}

func (p *Poller) run(ctx context.Context) {
	p.tick(ctx) // fire immediately to catch anything missed during downtime
	ticker := time.NewTicker(pollInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
			p.tick(ctx)
		case <-ctx.Done():
			return
		}
	}
}

func (p *Poller) tick(ctx context.Context) {
	due, err := Due(ctx, p.pool)
	if err != nil {
		if ctx.Err() == nil {
			log.Printf("reminder poller: %v", err)
		}
		return
	}
	for _, r := range due {
		if ctx.Err() != nil {
			return
		}
		if now := time.Now(); now.Before(r.EndsAt) {
			if _, err := p.session.ChannelMessageSendEmbed(r.ChannelID, embed(r, now, p.loc)); err != nil {
				log.Printf("reminder post id=%d: %v", r.ID, err)
				continue // try again on the next tick
			}
		} else {
			log.Printf("reminder id=%d dropped: %s's set is already over", r.ID, r.ArtistName)
		}
		if err := MarkSent(context.WithoutCancel(ctx), p.pool, r.ID); err != nil {
			log.Printf("reminder mark sent id=%d: %v", r.ID, err)
		}
	}
}

// embed is the message for a reminder whose set isn't over at now.
func embed(r WithArtist, now time.Time, loc *time.Location) *discordgo.MessageEmbed {
	// Rounded, since polling makes a "30 minutes before" reminder up to 30 s late.
	mins := int(math.Round(r.StartsAt.Sub(now).Minutes()))

	title := fmt.Sprintf("🔔 Starting in %d minutes", mins)
	desc := fmt.Sprintf("**%s** — %s at **%s**", r.ArtistName, r.Stage, r.StartsAt.In(loc).Format("3:04 PM"))
	switch {
	case mins <= 0:
		title = "🎵 On Stage Now!"
		desc = fmt.Sprintf("**%s** is playing on **%s** until **%s**",
			r.ArtistName, r.Stage, r.EndsAt.In(loc).Format("3:04 PM"))
	case mins == 1:
		title = "🔔 Starting in 1 minute"
	}

	return &discordgo.MessageEmbed{
		Title:       title,
		Description: desc,
		Color:       0xFF6B35,
		Footer:      &discordgo.MessageEmbedFooter{Text: r.FestivalName},
	}
}
