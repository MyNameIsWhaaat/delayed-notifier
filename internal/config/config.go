package config

import (
	"fmt"
	"os"
	"strconv"
)

type Config struct {
	Mode      string
	DBURL     string
	RabbitURL string

	RedisAddr string
	RedisPass string
	RedisDB   int

	HTTPAddr string
	AppEnv   string

	SMTPHost string
	SMTPPort string
	SMTPFrom string
	SMTPUser string
	SMTPPass string

	TelegramBotToken string
}

func Load() (Config, error) {
	cfg := Config{
		Mode:      getEnv("APP_MODE", "api"),
		DBURL:     os.Getenv("DATABASE_URL"),
		RabbitURL: os.Getenv("RABBITMQ_URL"),

		RedisAddr: os.Getenv("REDIS_ADDR"),
		RedisPass: os.Getenv("REDIS_PASS"),
		RedisDB:   getEnvAsInt("REDIS_DB", 0),

		HTTPAddr: getEnv("HTTP_ADDR", ":8080"),
		AppEnv:   getEnv("APP_ENV", "dev"),

		SMTPHost: os.Getenv("SMTP_HOST"),
		SMTPPort: os.Getenv("SMTP_PORT"),
		SMTPFrom: os.Getenv("SMTP_FROM"),
		SMTPUser: os.Getenv("SMTP_USER"),
		SMTPPass: os.Getenv("SMTP_PASS"),

		TelegramBotToken: os.Getenv("TELEGRAM_BOT_TOKEN"),
	}

	if len(os.Args) > 1 {
		cfg.Mode = os.Args[1]
	}

	if cfg.DBURL == "" {
		return Config{}, fmt.Errorf("DATABASE_URL is not set")
	}

	if cfg.RabbitURL == "" {
		return Config{}, fmt.Errorf("RABBITMQ_URL is not set")
	}

	return cfg, nil
}

func getEnv(key, fallback string) string {
	val := os.Getenv(key)
	if val == "" {
		return fallback
	}
	return val
}

func getEnvAsInt(key string, fallback int) int {
	val := os.Getenv(key)
	if val == "" {
		return fallback
	}

	n, err := strconv.Atoi(val)
	if err != nil {
		return fallback
	}

	return n
}
