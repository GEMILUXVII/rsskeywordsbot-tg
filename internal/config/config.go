package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

// Config holds the application configuration.
type Config struct {
	BotToken     string
	AdminUserIDs []int64
	DBPath       string
	LogLevel     string
	PollInterval time.Duration

	// Default RSS sources to add on first run.
	DefaultSources []string
}

// Load reads configuration from environment variables.
func Load() (*Config, error) {
	token := os.Getenv("BOT_TOKEN")
	if token == "" {
		return nil, fmt.Errorf("BOT_TOKEN environment variable is required")
	}

	dbPath := os.Getenv("DB_PATH")
	if dbPath == "" {
		dbPath = "data/bot.db"
	}

	logLevel := os.Getenv("LOG_LEVEL")
	if logLevel == "" {
		logLevel = "info"
	}

	pollInterval := 60 * time.Second
	if v := os.Getenv("POLL_INTERVAL"); v != "" {
		secs, err := strconv.Atoi(v)
		if err != nil {
			return nil, fmt.Errorf("invalid POLL_INTERVAL %q: %w", v, err)
		}
		pollInterval = time.Duration(secs) * time.Second
	}

	var adminIDs []int64
	adminStr := os.Getenv("ADMIN_USER_IDS")
	if adminStr != "" {
		for _, s := range strings.Split(adminStr, ",") {
			s = strings.TrimSpace(s)
			if s == "" {
				continue
			}
			id, err := strconv.ParseInt(s, 10, 64)
			if err != nil {
				return nil, fmt.Errorf("invalid admin user ID %q: %w", s, err)
			}
			adminIDs = append(adminIDs, id)
		}
	}

	// RSS sources from environment (optional, can also be added via /addsource command).
	var defaultSources []string
	if v := os.Getenv("RSS_SOURCES"); v != "" {
		for _, s := range strings.Split(v, ",") {
			s = strings.TrimSpace(s)
			if s != "" {
				defaultSources = append(defaultSources, s)
			}
		}
	}

	return &Config{
		BotToken:       token,
		AdminUserIDs:   adminIDs,
		DBPath:         dbPath,
		LogLevel:       logLevel,
		PollInterval:   pollInterval,
		DefaultSources: defaultSources,
	}, nil
}

// IsAdmin checks if the given user ID is an admin.
func (c *Config) IsAdmin(userID int64) bool {
	for _, id := range c.AdminUserIDs {
		if id == userID {
			return true
		}
	}
	return false
}
