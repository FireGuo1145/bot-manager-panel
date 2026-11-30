package service

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/FireGuo/bot-manager/backend/internal/model"
	"github.com/FireGuo/bot-manager/backend/internal/qqbot"
	"gorm.io/gorm"
)

type JoinRequestService struct {
	db   *gorm.DB
	bot  qqbot.BotClient
	auth *AuthService
}

func NewJoinRequestService(db *gorm.DB, bot qqbot.BotClient, auth *AuthService) *JoinRequestService {
	return &JoinRequestService{db: db, bot: bot, auth: auth}
}

func (s *JoinRequestService) List(groupOpenID string, limit int) ([]model.JoinRequestRecord, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	var list []model.JoinRequestRecord
	err := s.db.Where("group_openid = ?", groupOpenID).Order("id DESC").Limit(limit).Find(&list).Error
	return list, err
}

// HandleJoinRequest saves the incoming GROUP_JOIN_REQUEST and broadcasts an approval card with admin callback buttons.
func (s *JoinRequestService) HandleJoinRequest(ctx context.Context, ev *qqbot.GroupJoinRequestEvent) (*model.JoinRequestRecord, error) {
	if ev.GroupOpenID == "" || ev.MemberOpenID == "" {
		return nil, nil
	}
	_ = s.auth.EnsureGroupDefaults(ev.GroupOpenID)

	var grp model.Group
	if err := s.db.Where("group_openid = ?", ev.GroupOpenID).First(&grp).Error; err != nil {
		return nil, err
	}

	verifyText := formatVerifyInfo(ev.VerifyInfo)
	rec := &model.JoinRequestRecord{
		Token:         randomHexToken(10),
		GroupOpenID:   ev.GroupOpenID,
		MemberOpenID:  ev.MemberOpenID,
		Username:      ev.Username,
		JoinRequestID: ev.JoinRequestID,
		ApplySource:   ev.ApplySource,
		VerifyMessage: verifyText,
		Status:        "pending",
	}
	if err := s.db.Create(rec).Error; err != nil {
		return nil, err
	}

	if !grp.JoinBroadcastEnabled {
		log.Printf("[join_request] recorded request id=%d for group=%s (broadcast disabled)", rec.ID, ev.GroupOpenID)
		return rec, nil
	}

	if s.bot == nil {
		return rec, nil
	}

	displayName := ev.Username
	if displayName == "" {
		displayName = shortID(ev.MemberOpenID)
	}
	sourceLabel := "主动申请"
	if ev.ApplySource == "invited" {
		sourceLabel = "成员邀请"
	}

	md := fmt.Sprintf(
		"📩 **收到新的入群申请**\n\n- **申请人**：%s\n- **来源**：%s\n- **申请信息**：%s\n\n仅群主/管理员可点击下方按钮审批：",
		displayName, sourceLabel, verifyText,
	)

	row := qqbot.ButtonRow{
		Buttons: []qqbot.Button{
			qqbot.NewAdminCallbackButton("jr-approve", "✅ 同意入群", fmt.Sprintf("jr:%s:approve", rec.Token), 1),
			qqbot.NewAdminCallbackButton("jr-decline", "❌ 拒绝申请", fmt.Sprintf("jr:%s:decline", rec.Token), 0),
			qqbot.NewAdminCallbackButton("jr-blacklist", "🚫 拒绝并拉黑", fmt.Sprintf("jr:%s:blacklist", rec.Token), 0),
		},
	}

	outMsg := &qqbot.OutgoingGroupMessage{
		MsgType:  2,
		Markdown: &qqbot.MessageMarkdown{Content: md},
		Keyboard: &qqbot.MessageKeyboard{Content: &qqbot.InlineKeyboard{Rows: []qqbot.ButtonRow{row}}},
		EventID:  ev.EventID,
		MsgSeq:   1,
	}

	if err := s.bot.SendGroupMessage(ctx, ev.GroupOpenID, outMsg); err != nil {
		log.Printf("[join_request] broadcast markdown failed: %v", err)
		if outMsg.EventID != "" {
			outMsg.EventID = ""
			if errRetry := s.bot.SendGroupMessage(ctx, ev.GroupOpenID, outMsg); errRetry == nil {
				return rec, nil
			} else {
				log.Printf("[join_request] retry without event_id failed: %v", errRetry)
			}
		}
		_ = s.bot.SendGroupMessage(ctx, ev.GroupOpenID, &qqbot.OutgoingGroupMessage{
			Content: md,
			MsgType: 0,
			MsgSeq:  2,
		})
	}
	return rec, nil
}

// HandleButtonClick handles "jr:<token>:<approve|decline|blacklist>" callback buttons from admins/owners.
func (s *JoinRequestService) HandleButtonClick(ctx context.Context, ev *qqbot.InteractionEvent) (bool, error) {
	data := strings.TrimSpace(ev.Data.Resolved.ButtonData)
	if !strings.HasPrefix(data, "jr:") {
		return false, nil
	}

	if s.bot != nil && ev.ID != "" {
		defer func() {
			_ = s.bot.AckInteraction(ctx, ev.ID, 0)
		}()
	}

	parts := strings.Split(data, ":")
	if len(parts) < 3 {
		return true, nil
	}
	token := parts[1]
	action := parts[2]

	var rec model.JoinRequestRecord
	if err := s.db.Where("token = ?", token).First(&rec).Error; err != nil {
		return true, nil
	}

	clicker := ev.GroupMemberOpenID
	if clicker == "" {
		clicker = ev.Data.Resolved.UserID
	}

	// Verify clicker is group owner or admin
	isAdmin, _ := s.auth.CheckAdminRole(ctx, rec.GroupOpenID, clicker, "")
	if !isAdmin {
		log.Printf("[join_request] ignored button click from non-admin member=%s group=%s", clicker, rec.GroupOpenID)
		return true, nil
	}

	if rec.Status != "pending" {
		if s.bot != nil {
			_ = s.bot.SendGroupMessage(ctx, rec.GroupOpenID, &qqbot.OutgoingGroupMessage{
				Content: fmt.Sprintf("ℹ️ 该入群申请（%s）已被处理过（当前状态：%s）。", rec.Username, rec.Status),
				MsgType: 0,
				MsgSeq:  1,
			})
		}
		return true, nil
	}

	_, err := s.ProcessDecision(ctx, rec.GroupOpenID, rec.ID, action, clicker, "")
	return true, err
}

// ProcessDecision approves or declines a join request (used by both QQ callback buttons and the web panel).
func (s *JoinRequestService) ProcessDecision(ctx context.Context, groupOpenID string, id uint, action, operatorOpenID, customReason string) (*model.JoinRequestRecord, error) {
	var rec model.JoinRequestRecord
	if err := s.db.Where("group_openid = ? AND id = ?", groupOpenID, id).First(&rec).Error; err != nil {
		return nil, errors.New("申请记录不存在")
	}
	if rec.Status != "pending" {
		return nil, errors.New("该申请已处理")
	}

	var grp model.Group
	_ = s.db.Where("group_openid = ?", groupOpenID).First(&grp).Error

	op := "approve"
	blacklist := false
	status := "approved"
	reason := ""
	resultLabel := "✅ 已同意入群申请"

	switch action {
	case "approve":
		op = "approve"
		status = "approved"
		resultLabel = "✅ 已同意入群申请"
	case "decline":
		op = "decline"
		status = "declined"
		reason = customReason
		if reason == "" {
			reason = grp.JoinRejectReason
		}
		resultLabel = "❌ 已拒绝入群申请"
	case "blacklist":
		op = "decline"
		blacklist = true
		status = "declined"
		reason = customReason
		if reason == "" {
			reason = grp.JoinRejectReason
		}
		resultLabel = "🚫 已拒绝入群申请并加入黑名单"
	default:
		return nil, errors.New("不支持的审批操作")
	}

	if s.bot != nil {
		if err := s.bot.ApproveJoinRequest(ctx, rec.GroupOpenID, rec.MemberOpenID, rec.JoinRequestID, op, reason, blacklist); err != nil {
			log.Printf("[join_request] ApproveJoinRequest failed (op=%s): %v", op, err)
			return nil, fmt.Errorf("调用 QQ 审批接口失败: %w", err)
		}
	}

	now := time.Now()
	rec.Status = status
	rec.HandledBy = operatorOpenID
	rec.HandledAt = &now
	if err := s.db.Save(&rec).Error; err != nil {
		return nil, err
	}

	if s.bot != nil && grp.JoinBroadcastEnabled {
		displayName := rec.Username
		if displayName == "" {
			displayName = shortID(rec.MemberOpenID)
		}
		_ = s.bot.SendGroupMessage(ctx, rec.GroupOpenID, &qqbot.OutgoingGroupMessage{
			Content: fmt.Sprintf("%s：%s", resultLabel, displayName),
			MsgType: 0,
			MsgSeq:  1,
		})
	}
	return &rec, nil
}

func formatVerifyInfo(info *qqbot.JoinRequestVerifyInfo) string {
	if info == nil {
		return "（无附加验证信息）"
	}
	if len(info.ReviewQAList) > 0 {
		lines := make([]string, 0, len(info.ReviewQAList))
		for _, qa := range info.ReviewQAList {
			lines = append(lines, fmt.Sprintf("问：%s / 答：%s", qa.Question, qa.Answer))
		}
		return strings.Join(lines, "；")
	}
	if strings.TrimSpace(info.VerifyMessage) != "" {
		return strings.TrimSpace(info.VerifyMessage)
	}
	return "（无附加验证信息）"
}
