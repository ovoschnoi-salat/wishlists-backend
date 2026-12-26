package config

import (
	"backend/pkg/http"
	"fmt"

	"github.com/caarlos0/env/v11"
)

type Stage string

const (
	DEV  = "dev"
	PROD = "prod"
)

type DatabaseConfig struct {
	DSN string `env:"PG_DSN,required"`
}

type Bot struct {
	Token                      string `env:"BOT_TOKEN"`
	WebAppURL                  string `env:"TELEGRAM_WEBAPP_URL"`
	FriendRequestNotifications bool   `env:"TELEGRAM_FRIEND_REQUEST_NOTIFICATIONS" envDefault:"false"`
}

type Config struct {
	Stage      Stage `env:"STAGE" envDefault:"dev"`
	Database   DatabaseConfig
	Bot        Bot
	HttpServer http.ServerConfig
}

func LoadConfig() (*Config, error) {
	var cfg Config

	//if err := godotenv.Load(".env"); err != nil {
	//	log.Warn().Err(err).Msg("error loading .env file")
	//}

	if err := env.Parse(&cfg); err != nil {
		return nil, fmt.Errorf("failed to parse config from env: %w", err)
	}

	return &cfg, nil
}
