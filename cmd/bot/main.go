package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"syscall"

	"keywordsbot/internal/bot"
	"keywordsbot/internal/config"
	"keywordsbot/internal/matcher"
	"keywordsbot/internal/poller"
	"keywordsbot/internal/store"
)

func main() {
	log.SetFlags(log.LstdFlags | log.Lshortfile)

	// Load configuration.
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("failed to load config: %v", err)
	}

	// Initialize database.
	db, err := store.New(cfg.DBPath)
	if err != nil {
		log.Fatalf("failed to initialize store: %v", err)
	}
	defer db.Close()

	log.Printf("database initialized at %s", cfg.DBPath)

	// Seed default RSS sources.
	for _, src := range cfg.DefaultSources {
		if err := db.AddSource(src, src); err != nil {
			log.Printf("warning: failed to add default source %s: %v", src, err)
		}
	}

	// Create bot.
	b, err := bot.New(cfg, db)
	if err != nil {
		log.Fatalf("failed to create bot: %v", err)
	}

	// Create poller.
	m := matcher.New()
	p := poller.New(b.API, db, m, cfg.PollInterval)

	// Setup context with graceful shutdown.
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)

	// Start poller in background.
	go p.Run(ctx)

	// Start bot in background.
	go b.Run()

	// Wait for shutdown signal.
	sig := <-sigCh
	log.Printf("received signal %v, shutting down...", sig)
	cancel()
}
