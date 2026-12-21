package handlers

import (
	"context"
	"log"
	"time"

	"github.com/bwmarrin/discordgo"
	"github.com/jackc/pgx/v5/pgxpool"
)

// queryTimeout bounds a command's database work. Discord drops an interaction
// that isn't answered within 3 seconds, so this leaves time to report a failure.
const queryTimeout = 2 * time.Second

type handler func(ctx context.Context, s *discordgo.Session, i *discordgo.InteractionCreate, pool *pgxpool.Pool)

var registry = map[string]handler{
	"ping":      pingHandler,
	"lineup":    lineupHandler,
	"remind":    remindHandler,
	"countdown": countdownHandler,
}

var commandDefs = []*discordgo.ApplicationCommand{
	pingCommand,
	lineupCommand,
	remindCommand,
	countdownCommand,
}

func Commands() []*discordgo.ApplicationCommand {
	return commandDefs
}

// Router returns a discordgo-compatible handler with the pool closed over.
func Router(pool *pgxpool.Pool) func(*discordgo.Session, *discordgo.InteractionCreate) {
	return func(s *discordgo.Session, i *discordgo.InteractionCreate) {
		if i.Type != discordgo.InteractionApplicationCommand {
			return
		}
		name := i.ApplicationCommandData().Name
		h, ok := registry[name]
		if !ok {
			log.Printf("unknown command: %s", name)
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), queryTimeout)
		defer cancel()
		h(ctx, s, i, pool)
	}
}
