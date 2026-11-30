package qqbot

import (
	"testing"

	"github.com/FireGuo/bot-manager/backend/internal/config"
)

func TestResolveAPIBaseURLSandbox(t *testing.T) {
	prod := NewOpenAPIClient(config.QQBotConfig{Sandbox: false})
	if prod.BaseURL() != "https://api.sgroup.qq.com" || prod.IsSandbox() {
		t.Fatalf("expected production url, got %s (sandbox=%v)", prod.BaseURL(), prod.IsSandbox())
	}

	sb := NewOpenAPIClient(config.QQBotConfig{Sandbox: true})
	if sb.BaseURL() != "https://sandbox.api.sgroup.qq.com" || !sb.IsSandbox() {
		t.Fatalf("expected sandbox url, got %s (sandbox=%v)", sb.BaseURL(), sb.IsSandbox())
	}

	custom := NewOpenAPIClient(config.QQBotConfig{Sandbox: true, APIBaseURL: "https://custom.qq.local/"})
	if custom.BaseURL() != "https://custom.qq.local" {
		t.Fatalf("expected custom override url, got %s", custom.BaseURL())
	}
}
