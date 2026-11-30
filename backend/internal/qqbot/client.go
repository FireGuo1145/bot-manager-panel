package qqbot

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/FireGuo/bot-manager/backend/internal/config"
)

// OpenAPIClient implements BotClient against QQ Official OpenAPI v2.
type OpenAPIClient struct {
	cfg        config.QQBotConfig
	httpClient *http.Client
	baseURL    string

	mu          sync.Mutex
	accessToken string
	tokenExpiry time.Time
}

func NewOpenAPIClient(cfg config.QQBotConfig) *OpenAPIClient {
	baseURL := ResolveAPIBaseURL(cfg)
	return &OpenAPIClient{
		cfg: cfg,
		httpClient: &http.Client{
			Timeout: 15 * time.Second,
		},
		baseURL: baseURL,
	}
}

// ResolveAPIBaseURL returns the QQ OpenAPI v2 base URL according to QQ_BOT_SANDBOX and QQ_BOT_API_BASE.
func ResolveAPIBaseURL(cfg config.QQBotConfig) string {
	if custom := strings.TrimRight(strings.TrimSpace(cfg.APIBaseURL), "/"); custom != "" {
		return custom
	}
	if cfg.Sandbox {
		return "https://sandbox.api.sgroup.qq.com"
	}
	return "https://api.sgroup.qq.com"
}

func (c *OpenAPIClient) BaseURL() string {
	return c.baseURL
}

func (c *OpenAPIClient) IsSandbox() bool {
	return c.cfg.Sandbox
}

func (c *OpenAPIClient) GetAccessToken(ctx context.Context) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.accessToken != "" && time.Now().Add(60*time.Second).Before(c.tokenExpiry) {
		return c.accessToken, nil
	}

	if c.cfg.AppID == "" || c.cfg.AppSecret == "" {
		return "", fmt.Errorf("QQ_BOT_APP_ID and QQ_BOT_APP_SECRET are required")
	}

	reqBody, _ := json.Marshal(map[string]string{
		"appId":        c.cfg.AppID,
		"clientSecret": c.cfg.AppSecret,
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.cfg.AuthURL, bytes.NewReader(reqBody))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("request access token: %w", err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 300 {
		return "", fmt.Errorf("access token error (%d): %s", resp.StatusCode, string(body))
	}

	var parsed struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   any    `json:"expires_in"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return "", fmt.Errorf("parse access token: %w", err)
	}
	if parsed.AccessToken == "" {
		return "", fmt.Errorf("empty access_token in response: %s", string(body))
	}

	ttlSec := 7200
	switch v := parsed.ExpiresIn.(type) {
	case float64:
		ttlSec = int(v)
	case string:
		if n, err := strconv.Atoi(v); err == nil {
			ttlSec = n
		}
	}

	c.accessToken = parsed.AccessToken
	c.tokenExpiry = time.Now().Add(time.Duration(ttlSec) * time.Second)
	return c.accessToken, nil
}

func (c *OpenAPIClient) doJSON(ctx context.Context, method, path string, payload any, out any) error {
	token, err := c.GetAccessToken(ctx)
	if err != nil {
		return err
	}

	var bodyReader io.Reader
	if payload != nil {
		b, err := json.Marshal(payload)
		if err != nil {
			return err
		}
		bodyReader = bytes.NewReader(b)
	}

	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, bodyReader)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "QQBot "+token)
	req.Header.Set("X-Union-Appid", c.cfg.AppID)
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	respBytes, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 300 {
		return fmt.Errorf("qq api %s %s failed (%d): %s", method, path, resp.StatusCode, string(respBytes))
	}

	if out != nil && len(respBytes) > 0 {
		if err := json.Unmarshal(respBytes, out); err != nil {
			return fmt.Errorf("decode qq api response: %w", err)
		}
	}
	return nil
}

func (c *OpenAPIClient) GetGatewayURL(ctx context.Context) (string, error) {
	var resp struct {
		URL string `json:"url"`
	}
	if err := c.doJSON(ctx, http.MethodGet, "/gateway", nil, &resp); err != nil {
		return "", err
	}
	if resp.URL == "" {
		return "", fmt.Errorf("empty gateway url")
	}
	return resp.URL, nil
}

func (c *OpenAPIClient) GetGroupMember(ctx context.Context, groupOpenID, memberOpenID string) (*GroupMemberInfo, error) {
	var info GroupMemberInfo
	path := fmt.Sprintf("/v2/groups/%s/members/%s", groupOpenID, memberOpenID)
	if err := c.doJSON(ctx, http.MethodGet, path, nil, &info); err != nil {
		return nil, err
	}
	return &info, nil
}

func (c *OpenAPIClient) uploadGroupPNG(ctx context.Context, groupOpenID string, pngBytes []byte) (string, error) {
	payload := map[string]any{
		"file_type":    1, // 1 = png/jpg image
		"srv_send_msg": false,
		"file_data":    base64.StdEncoding.EncodeToString(pngBytes),
	}
	var resp struct {
		FileInfo string `json:"file_info"`
	}
	path := fmt.Sprintf("/v2/groups/%s/files", groupOpenID)
	if err := c.doJSON(ctx, http.MethodPost, path, payload, &resp); err != nil {
		return "", err
	}
	return resp.FileInfo, nil
}

func (c *OpenAPIClient) SendGroupMessage(ctx context.Context, groupOpenID string, msg *OutgoingGroupMessage) error {
	if len(msg.ImagePNG) > 0 && msg.Media == nil {
		fileInfo, err := c.uploadGroupPNG(ctx, groupOpenID, msg.ImagePNG)
		if err != nil {
			return fmt.Errorf("upload captcha image: %w", err)
		}
		msg.Media = &MediaInfo{FileInfo: fileInfo}
		if msg.MsgType == 0 {
			msg.MsgType = 7
		}
	}
	path := fmt.Sprintf("/v2/groups/%s/messages", groupOpenID)
	return c.doJSON(ctx, http.MethodPost, path, msg, nil)
}

func (c *OpenAPIClient) AckInteraction(ctx context.Context, interactionID string, code int) error {
	path := fmt.Sprintf("/interactions/%s", interactionID)
	return c.doJSON(ctx, http.MethodPut, path, map[string]int{"code": code}, nil)
}

func (c *OpenAPIClient) MuteGroupMember(ctx context.Context, groupOpenID, memberOpenID string, durationSeconds int) error {
	path := fmt.Sprintf("/v2/groups/%s/restrict_chat_setting", groupOpenID)
	memberOp := map[string]any{
		"member_openid": memberOpenID,
	}
	if durationSeconds <= 0 {
		memberOp["op"] = "del"
	} else {
		memberOp["op"] = "add"
		memberOp["mute_expire_at"] = time.Now().Add(time.Duration(durationSeconds) * time.Second).Format(time.RFC3339)
	}
	payload := map[string]any{
		"members": []map[string]any{memberOp},
	}
	return c.doJSON(ctx, http.MethodPost, path, payload, nil)
}

func (c *OpenAPIClient) KickGroupMember(ctx context.Context, groupOpenID, memberOpenID string) error {
	path := fmt.Sprintf("/v2/groups/%s/batch_remove_members", groupOpenID)
	payload := map[string]any{
		"member_openids": []string{memberOpenID},
	}
	return c.doJSON(ctx, http.MethodPost, path, payload, nil)
}

func (c *OpenAPIClient) RecallGroupMessage(ctx context.Context, groupOpenID, messageID string) error {
	path := fmt.Sprintf("/v2/groups/%s/messages/%s", groupOpenID, messageID)
	return c.doJSON(ctx, http.MethodDelete, path, nil, nil)
}

func (c *OpenAPIClient) ApproveJoinRequest(ctx context.Context, groupOpenID, memberOpenID, joinRequestID, op, rejectReason string, addToBlacklist bool) error {
	path := fmt.Sprintf("/v2/groups/%s/approval_join_request/%s", groupOpenID, memberOpenID)
	payload := map[string]any{
		"op": op, // "approve" or "decline"
	}
	if joinRequestID != "" {
		payload["join_request_id"] = joinRequestID
	}
	if op == "decline" {
		if rejectReason != "" {
			payload["reject_reason"] = rejectReason
		}
		payload["add_to_member_blacklist"] = addToBlacklist
	}
	return c.doJSON(ctx, http.MethodPost, path, payload, nil)
}
