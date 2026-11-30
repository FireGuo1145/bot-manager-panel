package qqbot

import (
	"context"
	"encoding/base64"
	"sync"
	"time"
)

// MockAction records an action performed by the bot during local dev or tests.
type MockAction struct {
	ID           int              `json:"id"`
	Type         string           `json:"type"` // message | mute | unmute | kick | recall | ack_interaction
	GroupOpenID  string           `json:"group_openid"`
	MemberOpenID string           `json:"member_openid,omitempty"`
	Content      string           `json:"content,omitempty"`
	Markdown     string           `json:"markdown,omitempty"`
	Keyboard     *MessageKeyboard `json:"keyboard,omitempty"`
	ImageBase64  string           `json:"image_base64,omitempty"`
	MuteSeconds  int              `json:"mute_seconds,omitempty"`
	MessageID    string           `json:"message_id,omitempty"`
	Timestamp    time.Time        `json:"timestamp"`
}

// MockBotClient is an in-memory BotClient used for local simulation and unit testing.
type MockBotClient struct {
	mu      sync.Mutex
	members map[string]*GroupMemberInfo // key: groupOpenID + ":" + memberOpenID
	actions []MockAction
	nextID  int
}

func NewMockBotClient() *MockBotClient {
	return &MockBotClient{
		members: make(map[string]*GroupMemberInfo),
	}
}

func (m *MockBotClient) SetMemberRole(groupOpenID, memberOpenID, role, nickname string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.members[groupOpenID+":"+memberOpenID] = &GroupMemberInfo{
		MemberOpenID: memberOpenID,
		MemberRole:   role,
		Nickname:     nickname,
	}
}

func (m *MockBotClient) Actions() []MockAction {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]MockAction, len(m.actions))
	copy(out, m.actions)
	return out
}

func (m *MockBotClient) ClearActions() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.actions = nil
}

func (m *MockBotClient) record(a MockAction) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.nextID++
	a.ID = m.nextID
	a.Timestamp = time.Now()
	m.actions = append(m.actions, a)
	if len(m.actions) > 200 {
		m.actions = m.actions[len(m.actions)-200:]
	}
}

func (m *MockBotClient) GetGatewayURL(_ context.Context) (string, error) {
	return "wss://mock.local/gateway", nil
}

func (m *MockBotClient) GetAccessToken(_ context.Context) (string, error) {
	return "mock-access-token", nil
}

func (m *MockBotClient) GetGroupMember(_ context.Context, groupOpenID, memberOpenID string) (*GroupMemberInfo, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if info, ok := m.members[groupOpenID+":"+memberOpenID]; ok {
		return info, nil
	}
	return &GroupMemberInfo{
		MemberOpenID: memberOpenID,
		MemberRole:   "member",
	}, nil
}

func (m *MockBotClient) SendGroupMessage(_ context.Context, groupOpenID string, msg *OutgoingGroupMessage) error {
	act := MockAction{
		Type:        "message",
		GroupOpenID: groupOpenID,
		Content:     msg.Content,
		Keyboard:    msg.Keyboard,
	}
	if msg.Markdown != nil {
		act.Markdown = msg.Markdown.Content
	}
	if len(msg.ImagePNG) > 0 {
		act.ImageBase64 = "data:image/png;base64," + base64.StdEncoding.EncodeToString(msg.ImagePNG)
	}
	m.record(act)
	return nil
}

func (m *MockBotClient) AckInteraction(_ context.Context, interactionID string, _ int) error {
	m.record(MockAction{
		Type:      "ack_interaction",
		MessageID: interactionID,
	})
	return nil
}

func (m *MockBotClient) MuteGroupMember(_ context.Context, groupOpenID, memberOpenID string, durationSeconds int) error {
	t := "mute"
	if durationSeconds <= 0 {
		t = "unmute"
	}
	m.record(MockAction{
		Type:         t,
		GroupOpenID:  groupOpenID,
		MemberOpenID: memberOpenID,
		MuteSeconds:  durationSeconds,
	})
	return nil
}

func (m *MockBotClient) KickGroupMember(_ context.Context, groupOpenID, memberOpenID string) error {
	m.record(MockAction{
		Type:         "kick",
		GroupOpenID:  groupOpenID,
		MemberOpenID: memberOpenID,
	})
	return nil
}

func (m *MockBotClient) RecallGroupMessage(_ context.Context, groupOpenID, messageID string) error {
	m.record(MockAction{
		Type:        "recall",
		GroupOpenID: groupOpenID,
		MessageID:   messageID,
	})
	return nil
}

func (m *MockBotClient) ApproveJoinRequest(_ context.Context, groupOpenID, memberOpenID, joinRequestID, op, rejectReason string, addToBlacklist bool) error {
	desc := "op=" + op
	if rejectReason != "" {
		desc += " reason=" + rejectReason
	}
	if addToBlacklist {
		desc += " blacklist=true"
	}
	m.record(MockAction{
		Type:         "join_" + op,
		GroupOpenID:  groupOpenID,
		MemberOpenID: memberOpenID,
		MessageID:    joinRequestID,
		Content:      desc,
	})
	return nil
}
