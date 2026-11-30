package service

import (
	"context"
	"fmt"
	"log"
	"regexp"
	"strings"

	"github.com/FireGuo/bot-manager/backend/internal/config"
	"github.com/FireGuo/bot-manager/backend/internal/model"
	"github.com/FireGuo/bot-manager/backend/internal/qqbot"
	"gorm.io/gorm"
)

var leadingMentionRe = regexp.MustCompile(`^<@!?\w+>\s*`)

// BotDispatcher routes QQ Bot events to auth, captcha, join-request, word-filter, and punishment services.
type BotDispatcher struct {
	db          *gorm.DB
	cfg         *config.Config
	bot         qqbot.BotClient
	auth        *AuthService
	wordFilter  *WordFilterService
	punish      *PunishmentService
	captcha     *CaptchaService
	joinRequest *JoinRequestService
}

func NewBotDispatcher(
	db *gorm.DB,
	cfg *config.Config,
	bot qqbot.BotClient,
	auth *AuthService,
	wordFilter *WordFilterService,
	punish *PunishmentService,
	captcha *CaptchaService,
	joinRequest *JoinRequestService,
) *BotDispatcher {
	return &BotDispatcher{
		db:          db,
		cfg:         cfg,
		bot:         bot,
		auth:        auth,
		wordFilter:  wordFilter,
		punish:      punish,
		captcha:     captcha,
		joinRequest: joinRequest,
	}
}

func (d *BotDispatcher) OnGroupAtMessage(ctx context.Context, ev *qqbot.GroupAtMessageEvent) error {
	groupOpenID := ev.GroupOpenID
	if groupOpenID == "" {
		groupOpenID = ev.GroupID
	}
	memberOpenID := ev.Author.MemberOpenID
	if memberOpenID == "" {
		memberOpenID = ev.Author.ID
	}
	if groupOpenID == "" || memberOpenID == "" {
		return nil
	}

	content := strings.TrimSpace(leadingMentionRe.ReplaceAllString(strings.TrimSpace(ev.Content), ""))
	log.Printf("[bot] group_msg group=%s member=%s role=%q content=%q", groupOpenID, memberOpenID, ev.Author.MemberRole, content)
	if content == "" {
		return nil
	}

	// Determine whether slash-free /panel is allowed for this group
	allowNoSlash := d.cfg.Auth.AllowNoSlashCommand
	var grp model.Group
	if err := d.db.Where("group_openid = ?", groupOpenID).First(&grp).Error; err == nil {
		allowNoSlash = grp.AllowNoSlash
	}

	// 1. Check /panel or panel command (and optional 6-digit verification code)
	if isPanel, verifyCode := parsePanelCommand(content, allowNoSlash); isPanel {
		isAdmin, resolvedRole := d.auth.CheckAdminRole(ctx, groupOpenID, memberOpenID, ev.Author.MemberRole)
		if !isAdmin {
			log.Printf("[bot] ignored panel command from non-admin member=%s group=%s event_role=%q resolved_role=%q (if QQ did not return member_role, add member_openid to QQ_BOT_SUPER_ADMINS)", memberOpenID, groupOpenID, ev.Author.MemberRole, resolvedRole)
			// Requirement: non-admin / non-owner -> complete silence (no response)
			return nil
		}

		if verifyCode == "" {
			sess, err := d.auth.GenerateLoginCode(groupOpenID, memberOpenID)
			if err != nil {
				return err
			}
			reply := fmt.Sprintf("🔐 管理后台登录码已生成（%d 分钟内有效）：\n%s\n\n请在管理后台输入此登录码获取 6 位校验码，再回到本群发送：\npanel <6位校验码>",
				int(d.cfg.Auth.LoginCodeTTL.Minutes()), sess.LoginCode)
			return d.bot.SendGroupMessage(ctx, groupOpenID, &qqbot.OutgoingGroupMessage{
				Content: reply,
				MsgType: 0,
				MsgID:   ev.ID,
				MsgSeq:  1,
			})
		}

		if _, err := d.auth.VerifyGroupCode(groupOpenID, memberOpenID, verifyCode); err != nil {
			return d.bot.SendGroupMessage(ctx, groupOpenID, &qqbot.OutgoingGroupMessage{
				Content: "❌ 校验失败：" + err.Error(),
				MsgType: 0,
				MsgID:   ev.ID,
				MsgSeq:  1,
			})
		}
		return d.bot.SendGroupMessage(ctx, groupOpenID, &qqbot.OutgoingGroupMessage{
			Content: "✅ 校验通过！后台已自动完成登录。",
			MsgType: 0,
			MsgID:   ev.ID,
			MsgSeq:  1,
		})
	}

	// 2. Check pending alphanumeric captcha reply
	if handled, err := d.captcha.HandleTextReply(ctx, groupOpenID, memberOpenID, content); handled {
		return err
	}

	// 3. Blocked words check + flexible punishment engine
	matched, totalPoints, err := d.wordFilter.MatchMessage(groupOpenID, content)
	if err != nil || len(matched) == 0 {
		return err
	}
	isAdmin, _ := d.auth.CheckAdminRole(ctx, groupOpenID, memberOpenID, ev.Author.MemberRole)
	_, err = d.punish.HandleViolation(ctx, groupOpenID, memberOpenID, ev.ID, isAdmin, matched, totalPoints, content)
	return err
}

func (d *BotDispatcher) OnInteraction(ctx context.Context, ev *qqbot.InteractionEvent) error {
	if d.joinRequest != nil {
		if handled, err := d.joinRequest.HandleButtonClick(ctx, ev); handled {
			return err
		}
	}
	return d.captcha.HandleButtonClick(ctx, ev)
}

func (d *BotDispatcher) OnMemberJoin(ctx context.Context, ev *qqbot.GroupMemberJoinEvent) error {
	log.Printf("[bot] member_join group=%s member=%s event_id=%s", ev.GroupOpenID, ev.MemberOpenID, ev.EventID)
	if ev.GroupOpenID == "" || ev.MemberOpenID == "" {
		return nil
	}
	_ = d.auth.EnsureGroupDefaults(ev.GroupOpenID)
	_, err := d.captcha.StartChallenge(ctx, ev.GroupOpenID, ev.MemberOpenID, "", ev.EventID)
	return err
}

func (d *BotDispatcher) OnJoinRequest(ctx context.Context, ev *qqbot.GroupJoinRequestEvent) error {
	log.Printf("[bot] join_request group=%s member=%s username=%q", ev.GroupOpenID, ev.MemberOpenID, ev.Username)
	if d.joinRequest == nil {
		return nil
	}
	_, err := d.joinRequest.HandleJoinRequest(ctx, ev)
	return err
}

// parsePanelCommand matches "/panel", "panel", "/panel 123456", "panel 123456".
func parsePanelCommand(text string, allowNoSlash bool) (matched bool, arg string) {
	fields := strings.Fields(strings.TrimSpace(text))
	if len(fields) == 0 {
		return false, ""
	}
	cmd := strings.ToLower(fields[0])
	isCmd := cmd == "/panel" || (allowNoSlash && cmd == "panel")
	if !isCmd {
		return false, ""
	}
	if len(fields) >= 2 {
		return true, strings.TrimSpace(fields[1])
	}
	return true, ""
}
