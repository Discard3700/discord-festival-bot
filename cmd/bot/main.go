package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"syscall"
	_ "time/tzdata" // the scratch image has no timezone database, which FESTIVAL_TZ needs

	"github.com/joho/godotenv"

	"github.com/Discard3700/discord-festival-bot/internal/bot"
	"github.com/Discard3700/discord-festival-bot/internal/config"
	"github.com/Discard3700/discord-festival-bot/internal/db"
)

func main() {
	_ = godotenv.Load()

	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("config: %v", err)
	}

	if err := db.Migrate(cfg.DatabaseURL); err != nil {
		log.Fatalf("migrate: %v", err)
	}

	ctx := context.Background()
	pool, err := db.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("db: %v", err)
	}
	defer pool.Close()

	b, err := bot.New(cfg, pool)
	if err != nil {
		log.Fatalf("bot: %v", err)
	}

	if err := b.Start(); err != nil {
		log.Fatalf("bot start: %v", err)
	}
	defer b.Stop()

	log.Println("bot is running — press Ctrl+C to exit")

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop
}
