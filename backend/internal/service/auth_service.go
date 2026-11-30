package service

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"strings"
	"time"

	"github.com/FireGuo/bot-manager/backend/internal/config"
	"github.com/FireGuo/bot-manager/backend/internal/model"
	"github.com/FireGuo/bot-manager/backend/internal/qqbot"
	"github.com/golang-jwt/jwt/v5"
	"gorm.io/gorm"
)

type PanelClaims struct {
	GroupOpenID  string `json:"group_openid"`
	MemberOpenID string `json:"member_openid"`
	Role         string `json:"role"`
	jwt.RegisteredClaims
}

type loginCodePayload struct {
	GroupOpenID   string `json:"g"`
	CreatorOpenID string `json:"u"`
	Nonce         string `json:"n"`
	ExpiresAt     int64  `json:"e"`
}

type AuthService struct {
	db  *gorm.DB
	cfg *config.Config
	bot qqbot.BotClient
}

func NewAuthService(db *gorm.DB, cfg *config.Config, bot qqbot.BotClient) *AuthService {
	return &AuthService{db: db, cfg: cfg, bot: bot}
}

// EnsureGroupDefaults ensures the group, default punishment policy, and default captcha config exist.
func (s *AuthService) EnsureGroupDefaults(groupOpenID string) error {
	var grp model.Group
	err := s.db.Where("group_openid = ?", groupOpenID).First(&grp).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		grp = model.Group{
			GroupOpenID:   groupOpenID,
			Name:          "QQ群 " + shortID(groupOpenID),
			CommandPrefix: "/",
			AllowNoSlash:  s.cfg.Auth.AllowNoSlashCommand,
			Enabled:       true,
		}
		if err := s.db.Create(&grp).Error; err != nil {
			return err
		}
	} else if err != nil {
		return err
	}

	var policy model.PunishmentPolicy
	if err := s.db.Where("group_openid = ?", groupOpenID).First(&policy).Error; errors.Is(err, gorm.ErrRecordNotFound) {
		policy = model.PunishmentPolicy{
			GroupOpenID:        groupOpenID,
			Enabled:            true,
			WindowSeconds:      86400,
			DeleteMessage:      true,
			NotifyInGroup:      true,
			ResetAfterKick:     true,
			ExemptAdmins:       true,
			CustomWarnTemplate: "⚠️ 检测到违规词「{word}」，当前累计违规 {count} 次（{points} 分），执行：{action}",
		}
		_ = s.db.Create(&policy).Error

		defaultRules := []model.PunishmentRule{
			{GroupOpenID: groupOpenID, Name: "首次警告", TriggerType: "count", Threshold: 1, Action: "warn", Priority: 1, Enabled: true},
			{GroupOpenID: groupOpenID, Name: "累计3次禁言10分钟", TriggerType: "count", Threshold: 3, Action: "mute", MuteDurationSeconds: 600, Priority: 2, Enabled: true},
			{GroupOpenID: groupOpenID, Name: "累计5次禁言1小时", TriggerType: "count", Threshold: 5, Action: "mute", MuteDurationSeconds: 3600, Priority: 3, Enabled: true},
			{GroupOpenID: groupOpenID, Name: "累计7次踢出群聊", TriggerType: "count", Threshold: 7, Action: "kick", Priority: 4, Enabled: true},
		}
		_ = s.db.Create(&defaultRules).Error
	}

	var capCfg model.CaptchaConfig
	if err := s.db.Where("group_openid = ?", groupOpenID).First(&capCfg).Error; errors.Is(err, gorm.ErrRecordNotFound) {
		capCfg = model.CaptchaConfig{
			GroupOpenID:    groupOpenID,
			Enabled:        false,
			Mode:           "choice",
			EnabledModes:   "choice,alphanumeric,math,emoji,color_word,sequence,grid_target",
			MuteOnJoin:     true,
			TimeoutSeconds: 180,
			MaxAttempts:    1,
			FailAction:     "kick",
			TimeoutAction:  "kick",
			WelcomeMessage: "👋 欢迎加入本群！请在规定时间内完成人机验证以解除禁言：",
			PassMessage:    "✅ 验证通过，已为您解除禁言，欢迎畅聊！",
			FailMessage:    "❌ 验证失败，已按群规处理。",
			CodeLength:     4,
		}
		_ = s.db.Create(&capCfg).Error
	}
	return nil
}

// CheckAdminRole checks whether a member is owner or admin via event role, QQ v2 API, env super admins, or local GroupAdmin cache.
func (s *AuthService) CheckAdminRole(ctx context.Context, groupOpenID, memberOpenID, eventRole string) (bool, string) {
	role := strings.ToLower(strings.TrimSpace(eventRole))
	if role == "owner" || role == "admin" {
		s.upsertAdminCache(groupOpenID, memberOpenID, role)
		return true, role
	}

	if s.cfg.QQBot.SuperAdmins != "" {
		for _, id := range strings.Split(s.cfg.QQBot.SuperAdmins, ",") {
			if strings.TrimSpace(id) == memberOpenID {
				s.upsertAdminCache(groupOpenID, memberOpenID, "owner")
				return true, "owner"
			}
		}
	}

	if s.bot != nil {
		info, err := s.bot.GetGroupMember(ctx, groupOpenID, memberOpenID)
		if err == nil && info != nil {
			r := strings.ToLower(strings.TrimSpace(info.MemberRole))
			if r == "owner" || r == "admin" {
				s.upsertAdminCache(groupOpenID, memberOpenID, r)
				return true, r
			}
		} else if err != nil {
			fmt.Printf("[auth] GetGroupMember(%s, %s) failed: %v\n", groupOpenID, memberOpenID, err)
		}
	}

	var cached model.GroupAdmin
	if err := s.db.Where("group_openid = ? AND member_openid = ?", groupOpenID, memberOpenID).First(&cached).Error; err == nil {
		r := strings.ToLower(cached.Role)
		if r == "owner" || r == "admin" {
			return true, r
		}
	}
	return false, "member"
}

func (s *AuthService) upsertAdminCache(groupOpenID, memberOpenID, role string) {
	var existing model.GroupAdmin
	err := s.db.Where("group_openid = ? AND member_openid = ?", groupOpenID, memberOpenID).First(&existing).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		_ = s.db.Create(&model.GroupAdmin{
			GroupOpenID:  groupOpenID,
			MemberOpenID: memberOpenID,
			Role:         role,
		}).Error
		return
	}
	if err == nil && existing.Role != role {
		_ = s.db.Model(&existing).Update("role", role).Error
	}
}

// GenerateLoginCode creates a signed login_code embedding group_openid and creator info.
func (s *AuthService) GenerateLoginCode(groupOpenID, creatorOpenID string) (*model.PanelLoginSession, error) {
	if err := s.EnsureGroupDefaults(groupOpenID); err != nil {
		return nil, err
	}

	nonceBytes := make([]byte, 8)
	if _, err := rand.Read(nonceBytes); err != nil {
		return nil, err
	}
	expiresAt := time.Now().Add(s.cfg.Auth.LoginCodeTTL)
	payload := loginCodePayload{
		GroupOpenID:   groupOpenID,
		CreatorOpenID: creatorOpenID,
		Nonce:         hex.EncodeToString(nonceBytes),
		ExpiresAt:     expiresAt.Unix(),
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	encoded := base64.RawURLEncoding.EncodeToString(raw)
	sig := s.sign(encoded)
	loginCode := fmt.Sprintf("BM1.%s.%s", encoded, sig)

	sess := &model.PanelLoginSession{
		LoginCode:      loginCode,
		GroupOpenID:    groupOpenID,
		CreatorOpenID:  creatorOpenID,
		Status:         "pending_login",
		LoginExpiresAt: expiresAt,
	}
	if err := s.db.Create(sess).Error; err != nil {
		return nil, err
	}
	return sess, nil
}

// SubmitLoginCode validates login_code and issues a 6-digit verify_code to be sent in the group.
func (s *AuthService) SubmitLoginCode(loginCode string) (*model.PanelLoginSession, error) {
	loginCode = strings.TrimSpace(loginCode)
	parts := strings.Split(loginCode, ".")
	if len(parts) != 3 || parts[0] != "BM1" {
		return nil, errors.New("登录码格式无效")
	}
	if !hmac.Equal([]byte(s.sign(parts[1])), []byte(parts[2])) {
		return nil, errors.New("登录码签名校验失败")
	}
	raw, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return nil, errors.New("登录码解析失败")
	}
	var payload loginCodePayload
	if err := json.Unmarshal(raw, &payload); err != nil {
		return nil, errors.New("登录码数据损坏")
	}
	if time.Now().Unix() > payload.ExpiresAt {
		return nil, errors.New("登录码已过期，请在群内重新发送 /panel 获取")
	}

	var sess model.PanelLoginSession
	if err := s.db.Where("login_code = ?", loginCode).First(&sess).Error; err != nil {
		return nil, errors.New("登录码不存在或已失效")
	}
	if sess.Status == "verified" {
		return nil, errors.New("该登录码已被使用")
	}
	if time.Now().After(sess.LoginExpiresAt) {
		_ = s.db.Model(&sess).Update("status", "expired").Error
		return nil, errors.New("登录码已过期")
	}

	// If already pending_verify and still valid, reuse existing verify_code.
	if sess.Status == "pending_verify" && sess.VerifyCode != "" && sess.VerifyExpireAt != nil && time.Now().Before(*sess.VerifyExpireAt) {
		return &sess, nil
	}

	code, err := randomSixDigits()
	if err != nil {
		return nil, err
	}
	verifyExp := time.Now().Add(s.cfg.Auth.VerifyCodeTTL)
	sess.VerifyCode = code
	sess.Status = "pending_verify"
	sess.VerifyExpireAt = &verifyExp
	if err := s.db.Save(&sess).Error; err != nil {
		return nil, err
	}
	return &sess, nil
}

// VerifyGroupCode confirms a 6-digit verify code sent by a group owner/admin in the target group.
func (s *AuthService) VerifyGroupCode(groupOpenID, memberOpenID, code string) (*model.PanelLoginSession, error) {
	code = strings.TrimSpace(code)
	if len(code) != 6 {
		return nil, errors.New("校验码必须为 6 位数字")
	}

	var sess model.PanelLoginSession
	err := s.db.Where("group_openid = ? AND verify_code = ? AND status = ?", groupOpenID, code, "pending_verify").
		Order("id DESC").
		First(&sess).Error
	if err != nil {
		return nil, errors.New("未找到匹配的待验证会话，请确认校验码和群聊是否正确")
	}
	if sess.VerifyExpireAt == nil || time.Now().After(*sess.VerifyExpireAt) {
		_ = s.db.Model(&sess).Update("status", "expired").Error
		return nil, errors.New("校验码已过期，请刷新后台登录页重试")
	}

	now := time.Now()
	sess.Status = "verified"
	sess.VerifiedBy = memberOpenID
	sess.VerifiedAt = &now
	if err := s.db.Save(&sess).Error; err != nil {
		return nil, err
	}
	return &sess, nil
}

// GetSessionStatus checks session state and issues a JWT when verified.
func (s *AuthService) GetSessionStatus(sessionID uint) (status string, token string, sess *model.PanelLoginSession, err error) {
	var rec model.PanelLoginSession
	if err := s.db.First(&rec, sessionID).Error; err != nil {
		return "", "", nil, errors.New("会话不存在")
	}
	if rec.Status == "pending_verify" && rec.VerifyExpireAt != nil && time.Now().After(*rec.VerifyExpireAt) {
		rec.Status = "expired"
		_ = s.db.Model(&rec).Update("status", "expired").Error
	}
	if rec.Status == "verified" {
		tok, err := s.IssueJWT(rec.GroupOpenID, rec.VerifiedBy, "admin")
		if err != nil {
			return "", "", nil, err
		}
		return rec.Status, tok, &rec, nil
	}
	return rec.Status, "", &rec, nil
}

func (s *AuthService) IssueJWT(groupOpenID, memberOpenID, role string) (string, error) {
	claims := PanelClaims{
		GroupOpenID:  groupOpenID,
		MemberOpenID: memberOpenID,
		Role:         role,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(s.cfg.Auth.JWTTTL)),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
			Issuer:    "bot-manager",
		},
	}
	tok := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return tok.SignedString([]byte(s.cfg.Auth.JWTSecret))
}

func (s *AuthService) ParseJWT(tokenStr string) (*PanelClaims, error) {
	tok, err := jwt.ParseWithClaims(tokenStr, &PanelClaims{}, func(t *jwt.Token) (any, error) {
		if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("unexpected signing method")
		}
		return []byte(s.cfg.Auth.JWTSecret), nil
	})
	if err != nil {
		return nil, err
	}
	claims, ok := tok.Claims.(*PanelClaims)
	if !ok || !tok.Valid {
		return nil, errors.New("invalid token")
	}
	return claims, nil
}

func (s *AuthService) sign(data string) string {
	mac := hmac.New(sha256.New, []byte(s.cfg.Auth.JWTSecret))
	mac.Write([]byte(data))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil)[:16])
}

func randomSixDigits() (string, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(1000000))
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%06d", n.Int64()), nil
}

func shortID(id string) string {
	if len(id) <= 8 {
		return id
	}
	return id[:8]
}
