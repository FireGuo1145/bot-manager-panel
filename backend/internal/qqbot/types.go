package qqbot

import (
	"context"
	"encoding/json"
)

// GroupAuthor represents the sender inside GROUP_AT_MESSAGE_CREATE.
type GroupAuthor struct {
	ID           string `json:"id"`
	MemberOpenID string `json:"member_openid"`
	UnionOpenID  string `json:"union_openid,omitempty"`
	MemberRole   string `json:"member_role,omitempty"` // "member" | "admin" | "owner"
	Nickname     string `json:"nickname,omitempty"`
}

// GroupAtMessageEvent represents QQ v2 GROUP_AT_MESSAGE_CREATE payload.
type GroupAtMessageEvent struct {
	ID          string      `json:"id"`
	Content     string      `json:"content"`
	Timestamp   string      `json:"timestamp"`
	GroupOpenID string      `json:"group_openid"`
	GroupID     string      `json:"group_id,omitempty"`
	Author      GroupAuthor `json:"author"`
}

// InteractionData represents the clicked callback button payload.
type InteractionData struct {
	Resolved struct {
		ButtonData string `json:"button_data"`
		ButtonID   string `json:"button_id"`
		UserID     string `json:"user_id"`
	} `json:"resolved"`
	Type int `json:"type"`
}

// InteractionEvent represents QQ v2 INTERACTION_CREATE payload.
type InteractionEvent struct {
	ID           string          `json:"id"`
	ApplicationID string         `json:"application_id,omitempty"`
	Type         int             `json:"type"` // 11 = button click
	Scene        string          `json:"scene,omitempty"`
	ChatType     int             `json:"chat_type,omitempty"`
	GroupOpenID  string          `json:"group_openid"`
	GroupMemberOpenID string     `json:"group_member_openid"`
	Timestamp    string          `json:"timestamp,omitempty"`
	Data         InteractionData `json:"data"`
}

// GroupMemberJoinEvent represents a new member joining a group (GROUP_MEMBER_ADD).
type GroupMemberJoinEvent struct {
	EventID      string `json:"event_id,omitempty"`
	GroupOpenID  string `json:"group_openid"`
	MemberOpenID string `json:"member_openid"`
	Nickname     string `json:"nickname,omitempty"`
	Timestamp    any    `json:"timestamp,omitempty"`
}

// GroupMemberInfo represents GET /v2/groups/{group_openid}/members/{member_openid}.
type GroupMemberInfo struct {
	MemberOpenID string `json:"member_openid"`
	MemberRole   string `json:"member_role"` // "member" | "admin" | "owner"
	JoinedAt     string `json:"joined_at,omitempty"`
	Nickname     string `json:"nickname,omitempty"`
}

// ButtonAction defines a QQ Official Keyboard button action.
type ButtonAction struct {
	Type       int    `json:"type"`                 // 1 = callback button, 2 = command
	Permission struct {
		Type           int      `json:"type"` // 0 = specify user, 1 = admin, 2 = everyone
		SpecifyUserIDs []string `json:"specify_user_ids,omitempty"`
	} `json:"permission"`
	Data               string `json:"data"`
	UnsupportTips      string `json:"unsupport_tips,omitempty"`
	ClickLimit         int    `json:"click_limit,omitempty"`
	Reply              bool   `json:"reply,omitempty"`
	Enter              bool   `json:"enter,omitempty"`
}

// ButtonRenderData defines display labels for a keyboard button.
type ButtonRenderData struct {
	Label        string `json:"label"`
	VisitedLabel string `json:"visited_label,omitempty"`
	Style        int    `json:"style"` // 0 = gray, 1 = blue
}

// Button is a single interactive button in a keyboard row.
type Button struct {
	ID         string           `json:"id,omitempty"`
	RenderData ButtonRenderData `json:"render_data"`
	Action     ButtonAction     `json:"action"`
}

// ButtonRow is a horizontal row of buttons (max 5 per row in QQ Bot).
type ButtonRow struct {
	Buttons []Button `json:"buttons"`
}

// InlineKeyboard is the content of a custom keyboard.
type InlineKeyboard struct {
	Rows []ButtonRow `json:"rows"`
}

// MessageKeyboard wraps custom keyboard or template keyboard.
type MessageKeyboard struct {
	ID      string          `json:"id,omitempty"`
	Content *InlineKeyboard `json:"content,omitempty"`
}

// MessageMarkdown represents markdown content in QQ v2 message API.
type MessageMarkdown struct {
	Content          string `json:"content,omitempty"`
	CustomTemplateID string `json:"custom_template_id,omitempty"`
}

// MediaInfo holds uploaded media file_info for rich media messages.
type MediaInfo struct {
	FileInfo string `json:"file_info"`
}

// OutgoingGroupMessage is the payload for POST /v2/groups/{group_openid}/messages.
type OutgoingGroupMessage struct {
	Content  string           `json:"content,omitempty"`
	MsgType  int              `json:"msg_type"` // 0 = text, 2 = markdown, 7 = media
	Markdown *MessageMarkdown `json:"markdown,omitempty"`
	Keyboard *MessageKeyboard `json:"keyboard,omitempty"`
	Media    *MediaInfo       `json:"media,omitempty"`
	MsgID    string           `json:"msg_id,omitempty"`
	EventID  string           `json:"event_id,omitempty"`
	MsgSeq   int              `json:"msg_seq,omitempty"`
	// ImagePNG is an internal helper (not sent raw); client uploads it if present.
	ImagePNG []byte `json:"-"`
}

// EventHandler handles dispatched events from WebSocket or simulator.
type EventHandler interface {
	OnGroupAtMessage(ctx context.Context, ev *GroupAtMessageEvent) error
	OnInteraction(ctx context.Context, ev *InteractionEvent) error
	OnMemberJoin(ctx context.Context, ev *GroupMemberJoinEvent) error
}

// BotClient abstracts QQ OpenAPI v2 calls so production and mock/test share the same contract.
type BotClient interface {
	GetGatewayURL(ctx context.Context) (string, error)
	GetAccessToken(ctx context.Context) (string, error)
	GetGroupMember(ctx context.Context, groupOpenID, memberOpenID string) (*GroupMemberInfo, error)
	SendGroupMessage(ctx context.Context, groupOpenID string, msg *OutgoingGroupMessage) error
	AckInteraction(ctx context.Context, interactionID string, code int) error
	MuteGroupMember(ctx context.Context, groupOpenID, memberOpenID string, durationSeconds int) error
	KickGroupMember(ctx context.Context, groupOpenID, memberOpenID string) error
	RecallGroupMessage(ctx context.Context, groupOpenID, messageID string) error
}

// Helper to build a callback button cleanly.
func NewCallbackButton(id, label, data string, style int, specifyUsers ...string) Button {
	b := Button{
		ID: id,
		RenderData: ButtonRenderData{
			Label:        label,
			VisitedLabel: label,
			Style:        style,
		},
		Action: ButtonAction{
			Type:          1,
			Data:          data,
			UnsupportTips: "请升级 QQ 客户端以使用人机验证按钮",
		},
	}
	if len(specifyUsers) > 0 {
		b.Action.Permission.Type = 0
		b.Action.Permission.SpecifyUserIDs = specifyUsers
	} else {
		b.Action.Permission.Type = 2
	}
	return b
}

// RawGatewayPayload is the standard QQ WebSocket frame.
type RawGatewayPayload struct {
	ID string          `json:"id,omitempty"`
	Op int             `json:"op"`
	D  json.RawMessage `json:"d,omitempty"`
	S  int64           `json:"s,omitempty"`
	T  string          `json:"t,omitempty"`
}
