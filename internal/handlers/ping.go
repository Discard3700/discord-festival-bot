package handlers

import (
	"context"

	"github.com/bwmarrin/discordgo"
	"github.com/jackc/pgx/v5/pgxpool"
)

var pingCommand = &discordgo.ApplicationCommand{
	Name:        "ping",
	Description: "Check that the bot is alive",
}

func pingHandler(_ context.Context, s *discordgo.Session, i *discordgo.InteractionCreate, _ *pgxpool.Pool) {
	respond(s, i, "🏓 Pong!")
}
