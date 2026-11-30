package model

import (
	"time"

	"gorm.io/gorm"
)

// Group represents a QQ group managed by the bot.
type Group struct {
	ID                   uint           `gorm:"primaryKey" json:"id"`
	GroupOpenID          string         `gorm:"column:group_openid;uniqueIndex;size:128;not null" json:"group_openid"`
	Name                 string         `gorm:"size:128" json:"name"`
	CommandPrefix        string         `gorm:"size:16;default:/" json:"command_prefix"`
	AllowNoSlash         bool           `gorm:"default:true" json:"allow_no_slash"`
	JoinBroadcastEnabled bool           `gorm:"default:false" json:"join_broadcast_enabled"`
	JoinRejectReason     string         `gorm:"size:255;default:管理员已拒绝您的加群申请" json:"join_reject_reason"`
	Enabled              bool           `gorm:"default:true" json:"enabled"`
	CreatedAt            time.Time      `json:"created_at"`
	UpdatedAt            time.Time      `json:"updated_at"`
	DeletedAt            gorm.DeletedAt `gorm:"index" json:"-"`
}

// JoinRequestRecord stores incoming GROUP_JOIN_REQUEST events for broadcast approval & audit.
type JoinRequestRecord struct {
	ID            uint       `gorm:"primaryKey" json:"id"`
	Token         string     `gorm:"uniqueIndex;size:64;not null" json:"token"` // Short token embedded in callback button data
	GroupOpenID   string     `gorm:"column:group_openid;index;size:128;not null" json:"group_openid"`
	MemberOpenID  string     `gorm:"column:member_openid;index;size:128;not null" json:"member_openid"`
	Username      string     `gorm:"size:128" json:"username"`
	JoinRequestID string     `gorm:"size:512;not null" json:"join_request_id"`
	ApplySource   string     `gorm:"size:64" json:"apply_source"`
	VerifyMessage string     `gorm:"type:text" json:"verify_message"`
	Status        string     `gorm:"index;size:32;default:pending" json:"status"` // pending | approved | declined
	HandledBy     string     `gorm:"size:128" json:"handled_by"`
	HandledAt     *time.Time `json:"handled_at"`
	CreatedAt     time.Time  `json:"created_at"`
	UpdatedAt     time.Time  `json:"updated_at"`
}

// GroupAdmin caches/stores group owners and admins for permission verification.
type GroupAdmin struct {
	ID           uint      `gorm:"primaryKey" json:"id"`
	GroupOpenID  string    `gorm:"column:group_openid;uniqueIndex:idx_group_member;size:128;not null" json:"group_openid"`
	MemberOpenID string    `gorm:"column:member_openid;uniqueIndex:idx_group_member;size:128;not null" json:"member_openid"`
	Role         string    `gorm:"size:32;not null" json:"role"` // "owner" or "admin"
	Nickname     string    `gorm:"size:128" json:"nickname"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

// PanelLoginSession tracks the two-step /panel login & 6-digit verification flow.
type PanelLoginSession struct {
	ID             uint       `gorm:"primaryKey" json:"id"`
	LoginCode      string     `gorm:"uniqueIndex;size:256;not null" json:"login_code"` // Signed/encoded payload containing group_openid, creator_openid, nonce
	GroupOpenID    string     `gorm:"column:group_openid;index;size:128;not null" json:"group_openid"`
	CreatorOpenID  string     `gorm:"column:creator_openid;size:128;not null" json:"creator_openid"`
	VerifyCode     string     `gorm:"index;size:16" json:"verify_code"` // 6-digit code generated after web submits LoginCode
	VerifiedBy     string     `gorm:"size:128" json:"verified_by"`
	Status         string     `gorm:"index;size:32;not null;default:pending_login" json:"status"` // pending_login -> pending_verify -> verified / expired
	LoginExpiresAt time.Time  `json:"login_expires_at"`
	VerifyExpireAt *time.Time `json:"verify_expire_at"`
	VerifiedAt     *time.Time `json:"verified_at"`
	CreatedAt      time.Time  `json:"created_at"`
	UpdatedAt      time.Time  `json:"updated_at"`
}

// BlockedWord stores per-group filtered keywords.
type BlockedWord struct {
	ID          uint      `gorm:"primaryKey" json:"id"`
	GroupOpenID string    `gorm:"column:group_openid;index;size:128;not null" json:"group_openid"`
	Word        string    `gorm:"size:255;not null" json:"word"`
	MatchType   string    `gorm:"size:32;default:contains" json:"match_type"` // contains | exact | regex
	Weight      int       `gorm:"default:1" json:"weight"`                    // Violation points added per hit
	Category    string    `gorm:"size:64" json:"category"`
	Enabled     bool      `gorm:"default:true" json:"enabled"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// PunishmentPolicy defines group-level violation counting & decay strategy.
type PunishmentPolicy struct {
	ID                 uint      `gorm:"primaryKey" json:"id"`
	GroupOpenID        string    `gorm:"column:group_openid;uniqueIndex;size:128;not null" json:"group_openid"`
	Enabled            bool      `gorm:"default:true" json:"enabled"`
	WindowSeconds      int       `gorm:"default:86400" json:"window_seconds"` // Rolling window for counting violations (0 = permanent)
	DeleteMessage      bool      `gorm:"default:true" json:"delete_message"`  // Attempt to recall offending message
	NotifyInGroup      bool      `gorm:"default:true" json:"notify_in_group"`
	ResetAfterKick     bool      `gorm:"default:true" json:"reset_after_kick"`
	ExemptAdmins       bool      `gorm:"default:true" json:"exempt_admins"`
	CustomWarnTemplate string    `gorm:"size:512" json:"custom_warn_template"`
	CreatedAt          time.Time `json:"created_at"`
	UpdatedAt          time.Time `json:"updated_at"`
}

// PunishmentRule defines flexible escalation tiers (e.g., 1st warn, 3rd mute 10m, 5th mute 1h, 8th kick).
type PunishmentRule struct {
	ID                  uint      `gorm:"primaryKey" json:"id"`
	GroupOpenID         string    `gorm:"column:group_openid;index;size:128;not null" json:"group_openid"`
	Name                string    `gorm:"size:128" json:"name"`
	TriggerType         string    `gorm:"size:32;default:count" json:"trigger_type"` // count | points
	Threshold           int       `gorm:"not null" json:"threshold"`                 // e.g. 3 violations or 5 points
	Action              string    `gorm:"size:32;not null" json:"action"`            // warn | mute | kick | ban
	MuteDurationSeconds int       `gorm:"default:600" json:"mute_duration_seconds"`  // Used when action == mute
	ReasonTemplate      string    `gorm:"size:255" json:"reason_template"`
	Priority            int       `gorm:"default:0" json:"priority"`
	Enabled             bool      `gorm:"default:true" json:"enabled"`
	CreatedAt           time.Time `json:"created_at"`
	UpdatedAt           time.Time `json:"updated_at"`
}

// ViolationRecord logs each triggered violation for auditing and rolling-window computation.
type ViolationRecord struct {
	ID            uint      `gorm:"primaryKey" json:"id"`
	GroupOpenID   string    `gorm:"column:group_openid;index;size:128;not null" json:"group_openid"`
	MemberOpenID  string    `gorm:"column:member_openid;index;size:128;not null" json:"member_openid"`
	MatchedWord   string    `gorm:"size:255" json:"matched_word"`
	Points        int       `gorm:"default:1" json:"points"`
	ActionTaken   string    `gorm:"size:32" json:"action_taken"`
	MuteSeconds   int       `json:"mute_seconds"`
	MessageDigest string    `gorm:"size:255" json:"message_digest"`
	CreatedAt     time.Time `gorm:"index" json:"created_at"`
}

// CaptchaConfig configures per-group human verification settings.
type CaptchaConfig struct {
	ID             uint      `gorm:"primaryKey" json:"id"`
	GroupOpenID    string    `gorm:"column:group_openid;uniqueIndex;size:128;not null" json:"group_openid"`
	Enabled        bool      `gorm:"default:false" json:"enabled"`
	Mode           string    `gorm:"size:32;default:choice" json:"mode"` // choice | alphanumeric | math | emoji | color_word | sequence | grid_target | random
	EnabledModes   string    `gorm:"size:255;default:choice,alphanumeric,math,emoji,color_word,sequence,grid_target" json:"enabled_modes"` // Comma-separated pool used when mode == random
	MuteOnJoin     bool      `gorm:"default:true" json:"mute_on_join"`   // Mute new member until verified
	TimeoutSeconds int       `gorm:"default:180" json:"timeout_seconds"` // Verification deadline
	MaxAttempts    int       `gorm:"default:1" json:"max_attempts"`      // Allowed wrong tries before fail action
	FailAction     string    `gorm:"size:32;default:kick" json:"fail_action"` // kick | keep_muted | none
	TimeoutAction  string    `gorm:"size:32;default:kick" json:"timeout_action"`
	WelcomeMessage string    `gorm:"size:512" json:"welcome_message"`
	PassMessage    string    `gorm:"size:512" json:"pass_message"`
	FailMessage    string    `gorm:"size:512" json:"fail_message"`
	CodeLength     int       `gorm:"default:4" json:"code_length"` // For alphanumeric mode
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}

// CaptchaQuestion stores custom multiple-choice verification questions per group.
type CaptchaQuestion struct {
	ID            uint      `gorm:"primaryKey" json:"id"`
	GroupOpenID   string    `gorm:"column:group_openid;index;size:128;not null" json:"group_openid"`
	Prompt        string    `gorm:"size:512;not null" json:"prompt"`
	OptionsJSON   string    `gorm:"type:text;not null" json:"options_json"` // JSON array of option strings
	CorrectIndex  int       `gorm:"not null" json:"correct_index"`
	Enabled       bool      `gorm:"default:true" json:"enabled"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

// CaptchaSession tracks an active verification challenge for a joining member.
type CaptchaSession struct {
	ID            uint       `gorm:"primaryKey" json:"id"`
	Token         string     `gorm:"uniqueIndex;size:64;not null" json:"token"` // Embedded in callback button data
	GroupOpenID   string     `gorm:"column:group_openid;index;size:128;not null" json:"group_openid"`
	MemberOpenID  string     `gorm:"column:member_openid;index;size:128;not null" json:"member_openid"`
	Mode          string     `gorm:"size:32;not null" json:"mode"` // choice | alphanumeric | math | emoji | color_word | sequence | grid_target
	QuestionID    *uint      `json:"question_id"`
	PromptText    string     `gorm:"size:512" json:"prompt_text"`
	PayloadJSON   string     `gorm:"type:text" json:"payload_json"` // Mode-specific state (e.g., sequence progress, options, grid layout)
	ExpectedValue string     `gorm:"size:128;not null" json:"-"`    // Expected answer / sequence
	Attempts      int        `gorm:"default:0" json:"attempts"`
	MaxAttempts   int        `gorm:"default:1" json:"max_attempts"`
	Status        string     `gorm:"index;size:32;default:pending" json:"status"` // pending | passed | failed | timeout
	ExpiresAt     time.Time  `gorm:"index" json:"expires_at"`
	CompletedAt   *time.Time `json:"completed_at"`
	CreatedAt     time.Time  `json:"created_at"`
	UpdatedAt     time.Time  `json:"updated_at"`
}

// AllModels returns all GORM models for AutoMigrate.
func AllModels() []any {
	return []any{
		&Group{},
		&GroupAdmin{},
		&JoinRequestRecord{},
		&PanelLoginSession{},
		&BlockedWord{},
		&PunishmentPolicy{},
		&PunishmentRule{},
		&ViolationRecord{},
		&CaptchaConfig{},
		&CaptchaQuestion{},
		&CaptchaSession{},
	}
}
