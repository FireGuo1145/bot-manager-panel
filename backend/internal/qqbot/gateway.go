package qqbot

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"sync"
	"sync/atomic"
	"time"

	"github.com/FireGuo/bot-manager/backend/internal/config"
	"github.com/gorilla/websocket"
)

const (
	opDispatch        = 0
	opHeartbeat       = 1
	opIdentify        = 2
	opResume          = 6
	opReconnect       = 7
	opInvalidSession  = 9
	opHello           = 10
	opHeartbeatACK    = 11
)

// Gateway manages the QQ Official Bot WebSocket connection lifecycle.
type Gateway struct {
	cfg     config.QQBotConfig
	client  BotClient
	handler EventHandler

	mu        sync.Mutex
	sessionID string
	lastSeq   atomic.Int64
	connected atomic.Bool
}

func NewGateway(cfg config.QQBotConfig, client BotClient, handler EventHandler) *Gateway {
	return &Gateway{
		cfg:     cfg,
		client:  client,
		handler: handler,
	}
}

func (g *Gateway) Connected() bool {
	return g.connected.Load()
}

// Run connects to QQ Gateway and automatically reconnects until ctx is cancelled.
func (g *Gateway) Run(ctx context.Context) {
	backoff := 2 * time.Second
	for {
		if ctx.Err() != nil {
			return
		}
		err := g.connectAndServe(ctx)
		g.connected.Store(false)
		if ctx.Err() != nil {
			return
		}
		log.Printf("[qqbot/ws] disconnected: %v; reconnecting in %s", err, backoff)
		select {
		case <-ctx.Done():
			return
		case <-time.After(backoff):
		}
		if backoff < 30*time.Second {
			backoff *= 2
		}
	}
}

func (g *Gateway) connectAndServe(ctx context.Context) error {
	gwURL, err := g.client.GetGatewayURL(ctx)
	if err != nil {
		return fmt.Errorf("get gateway url: %w", err)
	}
	token, err := g.client.GetAccessToken(ctx)
	if err != nil {
		return fmt.Errorf("get access token: %w", err)
	}

	conn, _, err := websocket.DefaultDialer.DialContext(ctx, gwURL, nil)
	if err != nil {
		return fmt.Errorf("dial gateway: %w", err)
	}
	defer conn.Close()

	var writeMu sync.Mutex
	writeJSON := func(v any) error {
		writeMu.Lock()
		defer writeMu.Unlock()
		return conn.WriteJSON(v)
	}

	// Read Hello (op=10)
	var hello RawGatewayPayload
	if err := conn.ReadJSON(&hello); err != nil {
		return fmt.Errorf("read hello: %w", err)
	}
	if hello.Op != opHello {
		return fmt.Errorf("expected op=10 hello, got op=%d", hello.Op)
	}

	var helloData struct {
		HeartbeatInterval int `json:"heartbeat_interval"`
	}
	_ = json.Unmarshal(hello.D, &helloData)
	interval := time.Duration(helloData.HeartbeatInterval) * time.Millisecond
	if interval <= 0 {
		interval = 30 * time.Second
	}

	// Identify or Resume
	g.mu.Lock()
	sid := g.sessionID
	g.mu.Unlock()

	if sid != "" && g.lastSeq.Load() > 0 {
		resume := map[string]any{
			"op": opResume,
			"d": map[string]any{
				"token":      "QQBot " + token,
				"session_id": sid,
				"seq":        g.lastSeq.Load(),
			},
		}
		if err := writeJSON(resume); err != nil {
			return fmt.Errorf("send resume: %w", err)
		}
	} else {
		identify := map[string]any{
			"op": opIdentify,
			"d": map[string]any{
				"token":   "QQBot " + token,
				"intents": g.cfg.Intents,
				"shard":   []int{0, 1},
			},
		}
		if err := writeJSON(identify); err != nil {
			return fmt.Errorf("send identify: %w", err)
		}
	}

	hbCtx, hbCancel := context.WithCancel(ctx)
	defer hbCancel()
	go func() {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-hbCtx.Done():
				return
			case <-ticker.C:
				seq := g.lastSeq.Load()
				var d any
				if seq > 0 {
					d = seq
				}
				if err := writeJSON(map[string]any{"op": opHeartbeat, "d": d}); err != nil {
					log.Printf("[qqbot/ws] heartbeat error: %v", err)
					return
				}
			}
		}
	}()

	go func() {
		<-ctx.Done()
		_ = conn.Close()
	}()

	g.connected.Store(true)
	log.Printf("[qqbot/ws] connected to %s (intents=%d)", gwURL, g.cfg.Intents)

	for {
		var frame RawGatewayPayload
		if err := conn.ReadJSON(&frame); err != nil {
			return err
		}
		if frame.S > 0 {
			g.lastSeq.Store(frame.S)
		}

		switch frame.Op {
		case opDispatch:
			g.handleDispatch(ctx, frame.ID, frame.T, frame.D)
		case opReconnect:
			return fmt.Errorf("server requested reconnect")
		case opInvalidSession:
			g.mu.Lock()
			g.sessionID = ""
			g.mu.Unlock()
			g.lastSeq.Store(0)
			return fmt.Errorf("invalid session, resetting")
		case opHeartbeatACK:
			// ok
		}
	}
}

func (g *Gateway) handleDispatch(ctx context.Context, eventID, eventType string, raw json.RawMessage) {
	log.Printf("[qqbot/ws] dispatch event=%s id=%s raw=%s", eventType, eventID, string(raw))
	switch eventType {
	case "READY":
		var ready struct {
			SessionID string `json:"session_id"`
		}
		if err := json.Unmarshal(raw, &ready); err == nil && ready.SessionID != "" {
			g.mu.Lock()
			g.sessionID = ready.SessionID
			g.mu.Unlock()
			log.Printf("[qqbot/ws] READY session_id=%s", ready.SessionID)
		}
	case "GROUP_AT_MESSAGE_CREATE", "GROUP_MESSAGE_CREATE":
		var ev GroupAtMessageEvent
		if err := json.Unmarshal(raw, &ev); err != nil {
			log.Printf("[qqbot/ws] unmarshal %s: %v raw=%s", eventType, err, string(raw))
			return
		}
		go func() {
			if err := g.handler.OnGroupAtMessage(ctx, &ev); err != nil {
				log.Printf("[qqbot/ws] OnGroupAtMessage error: %v", err)
			}
		}()
	case "INTERACTION_CREATE":
		var ev InteractionEvent
		if err := json.Unmarshal(raw, &ev); err != nil {
			log.Printf("[qqbot/ws] unmarshal INTERACTION_CREATE: %v", err)
			return
		}
		go func() {
			if err := g.handler.OnInteraction(ctx, &ev); err != nil {
				log.Printf("[qqbot/ws] OnInteraction error: %v", err)
			}
		}()
	case "GROUP_MEMBER_ADD", "GROUP_ADD_MEMBER":
		var ev GroupMemberJoinEvent
		if err := json.Unmarshal(raw, &ev); err != nil {
			log.Printf("[qqbot/ws] unmarshal %s: %v raw=%s", eventType, err, string(raw))
			return
		}
		if ev.EventID == "" {
			ev.EventID = eventID
		}
		go func() {
			if err := g.handler.OnMemberJoin(ctx, &ev); err != nil {
				log.Printf("[qqbot/ws] OnMemberJoin error: %v", err)
			}
		}()
	case "GROUP_JOIN_REQUEST":
		var ev GroupJoinRequestEvent
		if err := json.Unmarshal(raw, &ev); err != nil {
			log.Printf("[qqbot/ws] unmarshal GROUP_JOIN_REQUEST: %v raw=%s", err, string(raw))
			return
		}
		if ev.EventID == "" {
			ev.EventID = eventID
		}
		go func() {
			if err := g.handler.OnJoinRequest(ctx, &ev); err != nil {
				log.Printf("[qqbot/ws] OnJoinRequest error: %v", err)
			}
		}()
	case "GROUP_ADD_ROBOT":
		log.Printf("[qqbot/ws] bot added to group: %s", string(raw))
	}
}
