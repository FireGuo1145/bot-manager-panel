package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/FireGuo/bot-manager/backend/internal/model"
	"github.com/FireGuo/bot-manager/backend/internal/qqbot"
	"gorm.io/gorm"
)

type PunishmentService struct {
	db  *gorm.DB
	bot qqbot.BotClient
}

func NewPunishmentService(db *gorm.DB, bot qqbot.BotClient) *PunishmentService {
	return &PunishmentService{db: db, bot: bot}
}

func (s *PunishmentService) GetPolicy(groupOpenID string) (*model.PunishmentPolicy, error) {
	var policy model.PunishmentPolicy
	if err := s.db.Where("group_openid = ?", groupOpenID).First(&policy).Error; err != nil {
		return nil, err
	}
	return &policy, nil
}

func (s *PunishmentService) UpdatePolicy(groupOpenID string, patch *model.PunishmentPolicy) (*model.PunishmentPolicy, error) {
	var policy model.PunishmentPolicy
	if err := s.db.Where("group_openid = ?", groupOpenID).First(&policy).Error; err != nil {
		return nil, err
	}
	policy.Enabled = patch.Enabled
	policy.WindowSeconds = patch.WindowSeconds
	policy.DeleteMessage = patch.DeleteMessage
	policy.NotifyInGroup = patch.NotifyInGroup
	policy.ResetAfterKick = patch.ResetAfterKick
	policy.ExemptAdmins = patch.ExemptAdmins
	policy.CustomWarnTemplate = patch.CustomWarnTemplate
	if err := s.db.Save(&policy).Error; err != nil {
		return nil, err
	}
	return &policy, nil
}

func (s *PunishmentService) ListRules(groupOpenID string) ([]model.PunishmentRule, error) {
	var rules []model.PunishmentRule
	err := s.db.Where("group_openid = ?", groupOpenID).
		Order("threshold ASC, priority ASC, id ASC").
		Find(&rules).Error
	return rules, err
}

func (s *PunishmentService) CreateRule(rule *model.PunishmentRule) error {
	if rule.TriggerType == "" {
		rule.TriggerType = "count"
	}
	if rule.Threshold <= 0 {
		return fmt.Errorf("触发阈值必须大于 0")
	}
	if rule.Action == "" {
		return fmt.Errorf("必须指定惩罚动作")
	}
	return s.db.Create(rule).Error
}

func (s *PunishmentService) UpdateRule(groupOpenID string, id uint, patch *model.PunishmentRule) (*model.PunishmentRule, error) {
	var existing model.PunishmentRule
	if err := s.db.Where("group_openid = ? AND id = ?", groupOpenID, id).First(&existing).Error; err != nil {
		return nil, err
	}
	existing.Name = patch.Name
	existing.TriggerType = patch.TriggerType
	existing.Threshold = patch.Threshold
	existing.Action = patch.Action
	existing.MuteDurationSeconds = patch.MuteDurationSeconds
	existing.ReasonTemplate = patch.ReasonTemplate
	existing.Priority = patch.Priority
	existing.Enabled = patch.Enabled
	if err := s.db.Save(&existing).Error; err != nil {
		return nil, err
	}
	return &existing, nil
}

func (s *PunishmentService) DeleteRule(groupOpenID string, id uint) error {
	return s.db.Where("group_openid = ? AND id = ?", groupOpenID, id).Delete(&model.PunishmentRule{}).Error
}

func (s *PunishmentService) ListViolations(groupOpenID string, limit int) ([]model.ViolationRecord, error) {
	if limit <= 0 || limit > 200 {
		limit = 100
	}
	var records []model.ViolationRecord
	err := s.db.Where("group_openid = ?", groupOpenID).
		Order("id DESC").
		Limit(limit).
		Find(&records).Error
	return records, err
}

func (s *PunishmentService) ResetMemberViolations(groupOpenID, memberOpenID string) error {
	return s.db.Where("group_openid = ? AND member_openid = ?", groupOpenID, memberOpenID).
		Delete(&model.ViolationRecord{}).Error
}

// HandleViolation evaluates group policy & escalation rules and executes the resulting punishment.
func (s *PunishmentService) HandleViolation(
	ctx context.Context,
	groupOpenID, memberOpenID, messageID string,
	isAdmin bool,
	matchedWords []model.BlockedWord,
	points int,
	msgDigest string,
) (*model.ViolationRecord, error) {
	policy, err := s.GetPolicy(groupOpenID)
	if err != nil || !policy.Enabled {
		return nil, nil
	}
	if isAdmin && policy.ExemptAdmins {
		return nil, nil
	}

	// Count existing violations within rolling window
	q := s.db.Model(&model.ViolationRecord{}).Where("group_openid = ? AND member_openid = ?", groupOpenID, memberOpenID)
	if policy.WindowSeconds > 0 {
		since := time.Now().Add(-time.Duration(policy.WindowSeconds) * time.Second)
		q = q.Where("created_at >= ?", since)
	}
	var existing []model.ViolationRecord
	_ = q.Find(&existing).Error

	totalCount := len(existing) + 1
	totalPoints := points
	for _, r := range existing {
		totalPoints += r.Points
	}

	// Evaluate enabled rules and pick the highest matching rule
	rules, err := s.ListRules(groupOpenID)
	if err != nil {
		return nil, err
	}

	var chosen *model.PunishmentRule
	for i := range rules {
		r := &rules[i]
		if !r.Enabled {
			continue
		}
		matched := false
		switch r.TriggerType {
		case "points":
			matched = totalPoints >= r.Threshold
		default: // count
			matched = totalCount >= r.Threshold
		}
		if matched {
			if chosen == nil || severityRank(r.Action) > severityRank(chosen.Action) ||
				(severityRank(r.Action) == severityRank(chosen.Action) && r.Threshold >= chosen.Threshold) {
				chosen = r
			}
		}
	}

	actionTaken := "warn"
	muteSeconds := 0
	if chosen != nil {
		actionTaken = chosen.Action
		if actionTaken == "mute" {
			muteSeconds = chosen.MuteDurationSeconds
		}
	}

	wordNames := make([]string, 0, len(matchedWords))
	for _, w := range matchedWords {
		wordNames = append(wordNames, w.Word)
	}

	rec := &model.ViolationRecord{
		GroupOpenID:   groupOpenID,
		MemberOpenID:  memberOpenID,
		MatchedWord:   strings.Join(wordNames, ", "),
		Points:        points,
		ActionTaken:   actionTaken,
		MuteSeconds:   muteSeconds,
		MessageDigest: truncateStr(msgDigest, 200),
	}
	if err := s.db.Create(rec).Error; err != nil {
		return nil, err
	}

	// Execute bot actions
	if s.bot != nil {
		if policy.DeleteMessage && messageID != "" {
			_ = s.bot.RecallGroupMessage(ctx, groupOpenID, messageID)
		}
		switch actionTaken {
		case "mute":
			if muteSeconds > 0 {
				_ = s.bot.MuteGroupMember(ctx, groupOpenID, memberOpenID, muteSeconds)
			}
		case "kick", "ban":
			_ = s.bot.KickGroupMember(ctx, groupOpenID, memberOpenID)
			if policy.ResetAfterKick {
				_ = s.ResetMemberViolations(groupOpenID, memberOpenID)
			}
		}

		if policy.NotifyInGroup {
			tpl := policy.CustomWarnTemplate
			if chosen != nil && strings.TrimSpace(chosen.ReasonTemplate) != "" {
				tpl = chosen.ReasonTemplate
			}
			if tpl == "" {
				tpl = "⚠️ 触发屏蔽词「{word}」，累计违规 {count} 次（{points} 分），执行：{action}"
			}
			msg := strings.NewReplacer(
				"{word}", rec.MatchedWord,
				"{count}", fmt.Sprintf("%d", totalCount),
				"{points}", fmt.Sprintf("%d", totalPoints),
				"{action}", formatActionLabel(actionTaken, muteSeconds),
			).Replace(tpl)
			_ = s.bot.SendGroupMessage(ctx, groupOpenID, &qqbot.OutgoingGroupMessage{
				Content: msg,
				MsgType: 0,
				MsgID:   messageID,
			})
		}
	}

	return rec, nil
}

func severityRank(action string) int {
	switch action {
	case "warn":
		return 1
	case "mute":
		return 2
	case "kick":
		return 3
	case "ban":
		return 4
	default:
		return 0
	}
}

func formatActionLabel(action string, muteSeconds int) string {
	switch action {
	case "warn":
		return "警告提醒"
	case "mute":
		if muteSeconds >= 3600 {
			return fmt.Sprintf("禁言 %d 小时", muteSeconds/3600)
		}
		if muteSeconds >= 60 {
			return fmt.Sprintf("禁言 %d 分钟", muteSeconds/60)
		}
		return fmt.Sprintf("禁言 %d 秒", muteSeconds)
	case "kick":
		return "踢出群聊"
	case "ban":
		return "踢出并拉黑"
	default:
		return action
	}
}

func truncateStr(s string, maxLen int) string {
	r := []rune(s)
	if len(r) <= maxLen {
		return s
	}
	return string(r[:maxLen]) + "..."
}
