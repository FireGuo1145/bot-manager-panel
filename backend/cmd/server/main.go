package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/FireGuo/bot-manager/backend/internal/api"
	"github.com/FireGuo/bot-manager/backend/internal/api/handler"
	"github.com/FireGuo/bot-manager/backend/internal/config"
	"github.com/FireGuo/bot-manager/backend/internal/database"
	"github.com/FireGuo/bot-manager/backend/internal/qqbot"
	"github.com/FireGuo/bot-manager/backend/internal/service"
	"github.com/joho/godotenv"
)

func main() {
	_ = godotenv.Load(".env")
	_ = godotenv.Load("backend/.env")
	cfg := config.Load()

	db, err := database.Open(cfg.Database)
	if err != nil {
		log.Fatalf("failed to initialize database: %v", err)
	}

	var botClient qqbot.BotClient
	var mockBot *qqbot.MockBotClient
	var gateway *qqbot.Gateway

	useMock := strings.EqualFold(cfg.QQBot.Mode, "mock") || (cfg.QQBot.AppID == "" || cfg.QQBot.AppSecret == "")
	if useMock {
		mockBot = qqbot.NewMockBotClient()
		botClient = mockBot
		log.Printf("[qqbot] running in local simulator/mock mode (set QQ_BOT_APP_ID & QQ_BOT_APP_SECRET to connect to QQ OpenAPI v2 WebSocket)")
	} else {
		openAPI := qqbot.NewOpenAPIClient(cfg.QQBot)
		botClient = openAPI
		envLabel := "production"
		if openAPI.IsSandbox() {
			envLabel = "sandbox"
		}
		log.Printf("[qqbot] OpenAPI v2 initialized (env=%s, api_base=%s, mode=%s)", envLabel, openAPI.BaseURL(), cfg.QQBot.Mode)
	}

	authSvc := service.NewAuthService(db, cfg, botClient)
	wordSvc := service.NewWordFilterService(db)
	punishSvc := service.NewPunishmentService(db, botClient)
	captchaSvc := service.NewCaptchaService(db, botClient)
	joinReqSvc := service.NewJoinRequestService(db, botClient, authSvc)
	dispatcher := service.NewBotDispatcher(db, cfg, botClient, authSvc, wordSvc, punishSvc, captchaSvc, joinReqSvc)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	if !useMock && strings.EqualFold(cfg.QQBot.Mode, "websocket") {
		gateway = qqbot.NewGateway(cfg.QQBot, botClient, dispatcher)
		go gateway.Run(ctx)
	}

	// Background captcha timeout sweeper
	go func() {
		ticker := time.NewTicker(15 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				captchaSvc.SweepExpiredSessions(ctx)
			}
		}
	}()

	h := handler.NewHandlers(cfg, db, authSvc, wordSvc, punishSvc, captchaSvc, joinReqSvc, dispatcher, mockBot, gateway)
	router := api.NewRouter(cfg, h)

	srv := &http.Server{
		Addr:    cfg.Server.Addr,
		Handler: router,
	}

	go func() {
		log.Printf("bot-manager server listening on %s (db=%s, qq_mode=%s)", cfg.Server.Addr, cfg.Database.Driver, cfg.QQBot.Mode)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("server exited with error: %v", err)
		}
	}()

	<-ctx.Done()
	stop()
	log.Printf("shutting down bot-manager server...")

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Printf("graceful shutdown error: %v", err)
	}
	log.Printf("bot-manager stopped")
}
