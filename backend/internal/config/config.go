package config

import (
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	Server   ServerConfig
	Database DatabaseConfig
	Auth     AuthConfig
	QQBot    QQBotConfig
}

type ServerConfig struct {
	Addr         string
	AllowOrigins string
}

type DatabaseConfig struct {
	Driver      string // "sqlite" or "postgres"
	DSN         string // SQLite file path or Postgres DSN
	AutoMigrate bool
}

type AuthConfig struct {
	JWTSecret           string
	JWTTTL              time.Duration
	LoginCodeTTL        time.Duration
	VerifyCodeTTL       time.Duration
	AllowNoSlashCommand bool
}

type QQBotConfig struct {
	AppID       string
	AppSecret   string
	Sandbox     bool
	Mode        string // "websocket" (default) | "mock"
	APIBaseURL  string
	AuthURL     string
	Intents     int
	SuperAdmins string // Comma-separated member_openid fallback list
}

func Load() *Config {
	return &Config{
		Server: ServerConfig{
			Addr:         getEnv("SERVER_ADDR", ":8080"),
			AllowOrigins: getEnv("CORS_ALLOW_ORIGINS", "http://localhost:5173"),
		},
		Database: DatabaseConfig{
			Driver:      getEnv("DB_DRIVER", "sqlite"),
			DSN:         getEnv("DB_DSN", "./data/bot-manager.db"),
			AutoMigrate: getEnvBool("DB_AUTO_MIGRATE", true),
		},
		Auth: AuthConfig{
			JWTSecret:           getEnv("JWT_SECRET", "change-me-in-production"),
			JWTTTL:              time.Duration(getEnvInt("JWT_TTL_HOURS", 24)) * time.Hour,
			LoginCodeTTL:        time.Duration(getEnvInt("LOGIN_CODE_TTL_MINUTES", 10)) * time.Minute,
			VerifyCodeTTL:       time.Duration(getEnvInt("VERIFY_CODE_TTL_MINUTES", 5)) * time.Minute,
			AllowNoSlashCommand: getEnvBool("ALLOW_NO_SLASH_COMMAND", true),
		},
		QQBot: QQBotConfig{
			AppID:       getEnv("QQ_BOT_APP_ID", ""),
			AppSecret:   getEnv("QQ_BOT_APP_SECRET", ""),
			Sandbox:     getEnvBool("QQ_BOT_SANDBOX", false),
			Mode:        getEnv("QQ_BOT_MODE", "websocket"),
			APIBaseURL:  getEnv("QQ_BOT_API_BASE", ""),
			AuthURL:     getEnv("QQ_BOT_AUTH_URL", "https://bots.qq.com/app/getAppAccessToken"),
			Intents:     getEnvInt("QQ_BOT_INTENTS", (1<<24)|(1<<25)|(1<<26)), // GROUP_MEMBER_EVENT | GROUP_AND_C2C_EVENT | INTERACTION
			SuperAdmins: getEnv("QQ_BOT_SUPER_ADMINS", ""),
		},
	}
}

func getEnv(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func getEnvBool(key string, fallback bool) bool {
	v := os.Getenv(key)
	if v == "" {
		return fallback
	}
	b, err := strconv.ParseBool(v)
	if err != nil {
		return fallback
	}
	return b
}

func getEnvInt(key string, fallback int) int {
	v := os.Getenv(key)
	if v == "" {
		return fallback
	}
	i, err := strconv.Atoi(v)
	if err != nil {
		return fallback
	}
	return i
}
