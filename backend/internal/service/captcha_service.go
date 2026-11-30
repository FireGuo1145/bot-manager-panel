package service

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"image/color"
	"log"
	"strings"
	"time"

	"github.com/FireGuo/bot-manager/backend/internal/model"
	"github.com/FireGuo/bot-manager/backend/internal/qqbot"
	"gorm.io/gorm"
)

// SupportedCaptchaModes lists all 7 concrete modes plus random pool.
var SupportedCaptchaModes = []string{
	"choice",
	"alphanumeric",
	"math",
	"emoji",
	"color_word",
	"sequence",
	"grid_target",
	"random",
}

type CaptchaService struct {
	db  *gorm.DB
	bot qqbot.BotClient
}

func NewCaptchaService(db *gorm.DB, bot qqbot.BotClient) *CaptchaService {
	return &CaptchaService{db: db, bot: bot}
}

func (s *CaptchaService) GetConfig(groupOpenID string) (*model.CaptchaConfig, error) {
	var cfg model.CaptchaConfig
	if err := s.db.Where("group_openid = ?", groupOpenID).First(&cfg).Error; err != nil {
		return nil, err
	}
	return &cfg, nil
}

func (s *CaptchaService) UpdateConfig(groupOpenID string, patch *model.CaptchaConfig) (*model.CaptchaConfig, error) {
	var cfg model.CaptchaConfig
	if err := s.db.Where("group_openid = ?", groupOpenID).First(&cfg).Error; err != nil {
		return nil, err
	}
	cfg.Enabled = patch.Enabled
	if patch.Mode != "" {
		cfg.Mode = patch.Mode
	}
	if patch.EnabledModes != "" {
		cfg.EnabledModes = patch.EnabledModes
	}
	cfg.MuteOnJoin = patch.MuteOnJoin
	if patch.TimeoutSeconds > 0 {
		cfg.TimeoutSeconds = patch.TimeoutSeconds
	}
	if patch.MaxAttempts > 0 {
		cfg.MaxAttempts = patch.MaxAttempts
	}
	if patch.FailAction != "" {
		cfg.FailAction = patch.FailAction
	}
	if patch.TimeoutAction != "" {
		cfg.TimeoutAction = patch.TimeoutAction
	}
	cfg.WelcomeMessage = patch.WelcomeMessage
	cfg.PassMessage = patch.PassMessage
	cfg.FailMessage = patch.FailMessage
	if patch.CodeLength >= 4 && patch.CodeLength <= 8 {
		cfg.CodeLength = patch.CodeLength
	}
	if err := s.db.Save(&cfg).Error; err != nil {
		return nil, err
	}
	return &cfg, nil
}

func (s *CaptchaService) ListQuestions(groupOpenID string) ([]model.CaptchaQuestion, error) {
	var list []model.CaptchaQuestion
	err := s.db.Where("group_openid = ?", groupOpenID).Order("id DESC").Find(&list).Error
	return list, err
}

func (s *CaptchaService) CreateQuestion(q *model.CaptchaQuestion) error {
	var opts []string
	if err := json.Unmarshal([]byte(q.OptionsJSON), &opts); err != nil || len(opts) < 2 {
		return errors.New("选择题至少需要 2 个选项")
	}
	if q.CorrectIndex < 0 || q.CorrectIndex >= len(opts) {
		return errors.New("正确答案索引超出选项范围")
	}
	return s.db.Create(q).Error
}

func (s *CaptchaService) UpdateQuestion(groupOpenID string, id uint, patch *model.CaptchaQuestion) (*model.CaptchaQuestion, error) {
	var existing model.CaptchaQuestion
	if err := s.db.Where("group_openid = ? AND id = ?", groupOpenID, id).First(&existing).Error; err != nil {
		return nil, err
	}
	var opts []string
	if err := json.Unmarshal([]byte(patch.OptionsJSON), &opts); err != nil || len(opts) < 2 {
		return nil, errors.New("选择题至少需要 2 个选项")
	}
	if patch.CorrectIndex < 0 || patch.CorrectIndex >= len(opts) {
		return nil, errors.New("正确答案索引超出选项范围")
	}
	existing.Prompt = patch.Prompt
	existing.OptionsJSON = patch.OptionsJSON
	existing.CorrectIndex = patch.CorrectIndex
	existing.Enabled = patch.Enabled
	if err := s.db.Save(&existing).Error; err != nil {
		return nil, err
	}
	return &existing, nil
}

func (s *CaptchaService) DeleteQuestion(groupOpenID string, id uint) error {
	return s.db.Where("group_openid = ? AND id = ?", groupOpenID, id).Delete(&model.CaptchaQuestion{}).Error
}

func (s *CaptchaService) ListSessions(groupOpenID string, limit int) ([]model.CaptchaSession, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	var list []model.CaptchaSession
	err := s.db.Where("group_openid = ?", groupOpenID).Order("id DESC").Limit(limit).Find(&list).Error
	return list, err
}

// StartChallenge initiates human verification for a joining member.
func (s *CaptchaService) StartChallenge(ctx context.Context, groupOpenID, memberOpenID string, forceMode string, eventID ...string) (*model.CaptchaSession, error) {
	cfg, err := s.GetConfig(groupOpenID)
	if err != nil {
		return nil, err
	}
	if !cfg.Enabled && forceMode == "" {
		log.Printf("[captcha] skipped for member=%s group=%s (captcha is disabled in group settings)", memberOpenID, groupOpenID)
		return nil, nil
	}

	// Expire any previous pending sessions for this member in this group
	_ = s.db.Model(&model.CaptchaSession{}).
		Where("group_openid = ? AND member_openid = ? AND status = ?", groupOpenID, memberOpenID, "pending").
		Update("status", "expired").Error

	// Mute member on join if enabled
	if cfg.MuteOnJoin && s.bot != nil {
		muteSec := cfg.TimeoutSeconds + 60
		if muteSec < 120 {
			muteSec = 120
		}
		if err := s.bot.MuteGroupMember(ctx, groupOpenID, memberOpenID, muteSec); err != nil {
			log.Printf("[captcha] mute on join failed group=%s member=%s: %v", groupOpenID, memberOpenID, err)
		}
	}

	mode := cfg.Mode
	if forceMode != "" {
		mode = forceMode
	}
	if mode == "random" {
		pool := parseModePool(cfg.EnabledModes)
		mode = pool[cryptoRandInt(len(pool))]
	}

	token := randomHexToken(12)
	timeout := cfg.TimeoutSeconds
	if timeout <= 0 {
		timeout = 180
	}
	maxAttempts := cfg.MaxAttempts
	if maxAttempts <= 0 {
		maxAttempts = 1
	}

	sess := &model.CaptchaSession{
		Token:        token,
		GroupOpenID:  groupOpenID,
		MemberOpenID: memberOpenID,
		Mode:         mode,
		MaxAttempts:  maxAttempts,
		Status:       "pending",
		ExpiresAt:    time.Now().Add(time.Duration(timeout) * time.Second),
	}

	var outMsg *qqbot.OutgoingGroupMessage
	switch mode {
	case "alphanumeric":
		outMsg, err = s.buildAlphanumericChallenge(cfg, sess)
	case "math":
		outMsg, err = s.buildMathChallenge(cfg, sess)
	case "emoji":
		outMsg, err = s.buildEmojiChallenge(cfg, sess)
	case "color_word":
		outMsg, err = s.buildColorWordChallenge(cfg, sess)
	case "sequence":
		outMsg, err = s.buildSequenceChallenge(cfg, sess)
	case "grid_target":
		outMsg, err = s.buildGridTargetChallenge(cfg, sess)
	default: // "choice"
		sess.Mode = "choice"
		outMsg, err = s.buildChoiceChallenge(cfg, sess)
	}
	if err != nil {
		return nil, err
	}

	if err := s.db.Create(sess).Error; err != nil {
		return nil, err
	}
	if s.bot != nil && outMsg != nil {
		plainText := outMsg.Content
		if plainText == "" && outMsg.Markdown != nil {
			plainText = outMsg.Markdown.Content
		}
		// QQ OpenAPI v2: msg_type=2 (markdown) should not carry top-level content field
		if outMsg.MsgType == 2 {
			outMsg.Content = ""
		}
		if len(eventID) > 0 && eventID[0] != "" {
			outMsg.EventID = eventID[0]
		}
		if outMsg.MsgSeq == 0 {
			outMsg.MsgSeq = 1
		}
		if err := s.bot.SendGroupMessage(ctx, groupOpenID, outMsg); err != nil {
			log.Printf("[captcha] send challenge (msg_type=%d, event_id=%q) failed: %v", outMsg.MsgType, outMsg.EventID, err)
			// Retry without event_id (active message) in case event_id is not accepted for this event
			if outMsg.EventID != "" {
				outMsg.EventID = ""
				if errRetry := s.bot.SendGroupMessage(ctx, groupOpenID, outMsg); errRetry == nil {
					return sess, nil
				} else {
					log.Printf("[captcha] retry without event_id failed: %v", errRetry)
				}
			}
			// Final fallback to plain text
			fallback := &qqbot.OutgoingGroupMessage{
				Content: plainText,
				MsgType: 0,
				MsgSeq:  2,
			}
			if err2 := s.bot.SendGroupMessage(ctx, groupOpenID, fallback); err2 != nil {
				log.Printf("[captcha] plain text fallback also failed: %v", err2)
			}
		}
	}
	return sess, nil
}

// HandleButtonClick processes QQ INTERACTION_CREATE callback button clicks.
// Callback data formats:
//   - "cap:<token>:ans:<value>"
//   - "cap:<token>:refresh"
func (s *CaptchaService) HandleButtonClick(ctx context.Context, ev *qqbot.InteractionEvent) error {
	if s.bot != nil && ev.ID != "" {
		defer func() {
			_ = s.bot.AckInteraction(ctx, ev.ID, 0)
		}()
	}

	data := strings.TrimSpace(ev.Data.Resolved.ButtonData)
	if !strings.HasPrefix(data, "cap:") {
		return nil
	}
	parts := strings.Split(data, ":")
	if len(parts) < 3 {
		return nil
	}
	token := parts[1]
	action := parts[2]

	var sess model.CaptchaSession
	if err := s.db.Where("token = ?", token).First(&sess).Error; err != nil {
		return nil
	}
	if sess.Status != "pending" {
		return nil
	}
	// Anti-spoofing: only the joining member can click their own captcha buttons
	clicker := ev.GroupMemberOpenID
	if clicker == "" {
		clicker = ev.Data.Resolved.UserID
	}
	if clicker != "" && clicker != sess.MemberOpenID {
		return nil
	}
	if time.Now().After(sess.ExpiresAt) {
		return s.handleTimeout(ctx, &sess)
	}

	if action == "refresh" {
		_, err := s.StartChallenge(ctx, sess.GroupOpenID, sess.MemberOpenID, sess.Mode)
		return err
	}
	if action != "ans" || len(parts) < 4 {
		return nil
	}
	answer := parts[3]

	// Sequence mode requires ordered multi-click progression
	if sess.Mode == "sequence" {
		return s.handleSequenceStep(ctx, &sess, answer)
	}

	return s.evaluateAnswer(ctx, &sess, answer)
}

// HandleTextReply verifies alphanumeric captcha replies sent in the group.
func (s *CaptchaService) HandleTextReply(ctx context.Context, groupOpenID, memberOpenID, text string) (bool, error) {
	var sess model.CaptchaSession
	err := s.db.Where("group_openid = ? AND member_openid = ? AND status = ? AND mode = ?",
		groupOpenID, memberOpenID, "pending", "alphanumeric").
		Order("id DESC").
		First(&sess).Error
	if err != nil {
		return false, nil
	}
	if time.Now().After(sess.ExpiresAt) {
		_ = s.handleTimeout(ctx, &sess)
		return true, nil
	}
	clean := strings.ToUpper(strings.TrimSpace(text))
	if err := s.evaluateAnswer(ctx, &sess, clean); err != nil {
		return true, err
	}
	return true, nil
}

func (s *CaptchaService) handleSequenceStep(ctx context.Context, sess *model.CaptchaSession, clicked string) error {
	var state struct {
		Target  []string `json:"target"`
		Clicked []string `json:"clicked"`
	}
	_ = json.Unmarshal([]byte(sess.PayloadJSON), &state)

	stepIdx := len(state.Clicked)
	if stepIdx >= len(state.Target) {
		return nil
	}
	if clicked == state.Target[stepIdx] {
		state.Clicked = append(state.Clicked, clicked)
		raw, _ := json.Marshal(state)
		sess.PayloadJSON = string(raw)
		if len(state.Clicked) == len(state.Target) {
			return s.markPassed(ctx, sess)
		}
		_ = s.db.Save(sess).Error
		if s.bot != nil {
			_ = s.bot.SendGroupMessage(ctx, sess.GroupOpenID, &qqbot.OutgoingGroupMessage{
				Content: fmt.Sprintf("✅ 第 %d/%d 步正确（已点：%s），请继续点击下一个按钮。", len(state.Clicked), len(state.Target), strings.Join(state.Clicked, " → ")),
				MsgType: 0,
			})
		}
		return nil
	}

	// Wrong click in sequence
	state.Clicked = nil
	raw, _ := json.Marshal(state)
	sess.PayloadJSON = string(raw)
	return s.recordWrongAttempt(ctx, sess)
}

func (s *CaptchaService) evaluateAnswer(ctx context.Context, sess *model.CaptchaSession, answer string) error {
	if strings.EqualFold(strings.TrimSpace(answer), strings.TrimSpace(sess.ExpectedValue)) {
		return s.markPassed(ctx, sess)
	}
	return s.recordWrongAttempt(ctx, sess)
}

func (s *CaptchaService) markPassed(ctx context.Context, sess *model.CaptchaSession) error {
	now := time.Now()
	sess.Status = "passed"
	sess.CompletedAt = &now
	if err := s.db.Save(sess).Error; err != nil {
		return err
	}

	cfg, _ := s.GetConfig(sess.GroupOpenID)
	if s.bot != nil {
		if cfg != nil && cfg.MuteOnJoin {
			_ = s.bot.MuteGroupMember(ctx, sess.GroupOpenID, sess.MemberOpenID, 0)
		}
		passMsg := "✅ 验证通过，已为您解除禁言！"
		if cfg != nil && cfg.PassMessage != "" {
			passMsg = cfg.PassMessage
		}
		_ = s.bot.SendGroupMessage(ctx, sess.GroupOpenID, &qqbot.OutgoingGroupMessage{
			Content: passMsg,
			MsgType: 0,
		})
	}
	return nil
}

func (s *CaptchaService) recordWrongAttempt(ctx context.Context, sess *model.CaptchaSession) error {
	sess.Attempts++
	if sess.Attempts < sess.MaxAttempts {
		if err := s.db.Save(sess).Error; err != nil {
			return err
		}
		if s.bot != nil {
			_ = s.bot.SendGroupMessage(ctx, sess.GroupOpenID, &qqbot.OutgoingGroupMessage{
				Content: fmt.Sprintf("❌ 回答错误，您还有 %d 次机会，请重试。", sess.MaxAttempts-sess.Attempts),
				MsgType: 0,
			})
		}
		return nil
	}

	now := time.Now()
	sess.Status = "failed"
	sess.CompletedAt = &now
	if err := s.db.Save(sess).Error; err != nil {
		return err
	}

	cfg, _ := s.GetConfig(sess.GroupOpenID)
	if s.bot != nil {
		failAction := "kick"
		failMsg := "❌ 验证失败，已按群规移出群聊。"
		if cfg != nil {
			failAction = cfg.FailAction
			if cfg.FailMessage != "" {
				failMsg = cfg.FailMessage
			}
		}
		if failAction == "kick" {
			_ = s.bot.KickGroupMember(ctx, sess.GroupOpenID, sess.MemberOpenID)
		}
		_ = s.bot.SendGroupMessage(ctx, sess.GroupOpenID, &qqbot.OutgoingGroupMessage{
			Content: failMsg,
			MsgType: 0,
		})
	}
	return nil
}

func (s *CaptchaService) handleTimeout(ctx context.Context, sess *model.CaptchaSession) error {
	now := time.Now()
	sess.Status = "timeout"
	sess.CompletedAt = &now
	if err := s.db.Save(sess).Error; err != nil {
		return err
	}
	cfg, _ := s.GetConfig(sess.GroupOpenID)
	if s.bot != nil && (cfg == nil || cfg.TimeoutAction == "kick") {
		_ = s.bot.KickGroupMember(ctx, sess.GroupOpenID, sess.MemberOpenID)
	}
	return nil
}

// SweepExpiredSessions checks for timed-out pending sessions and enforces TimeoutAction.
func (s *CaptchaService) SweepExpiredSessions(ctx context.Context) {
	var expired []model.CaptchaSession
	if err := s.db.Where("status = ? AND expires_at < ?", "pending", time.Now()).Find(&expired).Error; err != nil {
		return
	}
	for i := range expired {
		_ = s.handleTimeout(ctx, &expired[i])
	}
}

// --- Challenge Builders (7 Modes) ---

func (s *CaptchaService) buildChoiceChallenge(cfg *model.CaptchaConfig, sess *model.CaptchaSession) (*qqbot.OutgoingGroupMessage, error) {
	var questions []model.CaptchaQuestion
	_ = s.db.Where("group_openid = ? AND enabled = ?", sess.GroupOpenID, true).Find(&questions).Error

	var prompt string
	var options []string
	var correctIdx int

	if len(questions) > 0 {
		q := questions[cryptoRandInt(len(questions))]
		prompt = q.Prompt
		_ = json.Unmarshal([]byte(q.OptionsJSON), &options)
		correctIdx = q.CorrectIndex
		sess.QuestionID = &q.ID
	} else {
		// Sensible built-in fallback questions
		defaults := []struct {
			q    string
			opts []string
			ans  int
		}{
			{"以下哪一项属于本群禁止行为？", []string{"友好交流", "发送广告刷屏", "分享技术资料", "遵守群规"}, 1},
			{"一年有多少个月？", []string{"10 个月", "11 个月", "12 个月", "14 个月"}, 2},
			{"水的化学式是？", []string{"CO2", "H2O", "O2", "NaCl"}, 1},
		}
		pick := defaults[cryptoRandInt(len(defaults))]
		prompt, options, correctIdx = pick.q, pick.opts, pick.ans
	}

	sess.PromptText = prompt
	sess.ExpectedValue = fmt.Sprintf("%d", correctIdx)

	rows := make([]qqbot.ButtonRow, 0)
	for i := 0; i < len(options); i += 2 {
		row := qqbot.ButtonRow{}
		for j := i; j < i+2 && j < len(options); j++ {
			label := fmt.Sprintf("%c. %s", 'A'+j, options[j])
			row.Buttons = append(row.Buttons, qqbot.NewCallbackButton(
				fmt.Sprintf("opt-%d", j),
				label,
				fmt.Sprintf("cap:%s:ans:%d", sess.Token, j),
				1,
				sess.MemberOpenID,
			))
		}
		rows = append(rows, row)
	}

	md := fmt.Sprintf("%s\n\n**【选择题人机验证】**\n%s\n\n⏱ 请在 %d 秒内点击下方正确选项按钮。", cfg.WelcomeMessage, prompt, cfg.TimeoutSeconds)
	return &qqbot.OutgoingGroupMessage{
		Content:  md,
		MsgType:  2,
		Markdown: &qqbot.MessageMarkdown{Content: md},
		Keyboard: &qqbot.MessageKeyboard{Content: &qqbot.InlineKeyboard{Rows: rows}},
	}, nil
}

func (s *CaptchaService) buildAlphanumericChallenge(cfg *model.CaptchaConfig, sess *model.CaptchaSession) (*qqbot.OutgoingGroupMessage, error) {
	const charset = "23456789ABCDEFGHJKLMNPQRSTUVWXYZ"
	length := cfg.CodeLength
	if length < 4 || length > 8 {
		length = 4
	}
	b := make([]byte, length)
	for i := range b {
		b[i] = charset[cryptoRandInt(len(charset))]
	}
	code := string(b)
	pngBytes, err := RenderAlphanumericPNG(code)
	if err != nil {
		return nil, err
	}

	sess.PromptText = fmt.Sprintf("请输入图片中的 %d 位数字字母验证码（不区分大小写）", length)
	sess.ExpectedValue = code

	refreshBtn := qqbot.NewCallbackButton("refresh", "🔄 换一张验证码", fmt.Sprintf("cap:%s:refresh", sess.Token), 0, sess.MemberOpenID)
	content := fmt.Sprintf("%s\n\n**【数字字母验证码】**\n请查看下方验证码图片，并在 %d 秒内 @机器人 回复图片中的 %d 位字符（不区分大小写）。", cfg.WelcomeMessage, cfg.TimeoutSeconds, length)
	return &qqbot.OutgoingGroupMessage{
		Content:  content,
		MsgType:  7,
		ImagePNG: pngBytes,
		Keyboard: &qqbot.MessageKeyboard{Content: &qqbot.InlineKeyboard{Rows: []qqbot.ButtonRow{{Buttons: []qqbot.Button{refreshBtn}}}}},
	}, nil
}

func (s *CaptchaService) buildMathChallenge(cfg *model.CaptchaConfig, sess *model.CaptchaSession) (*qqbot.OutgoingGroupMessage, error) {
	a := 5 + cryptoRandInt(30)
	b := 3 + cryptoRandInt(20)
	opIdx := cryptoRandInt(3)
	var expr string
	var ans int
	switch opIdx {
	case 0:
		expr = fmt.Sprintf("%d + %d = ?", a, b)
		ans = a + b
	case 1:
		if a < b {
			a, b = b, a
		}
		expr = fmt.Sprintf("%d - %d = ?", a, b)
		ans = a - b
	default:
		a = 2 + cryptoRandInt(9)
		b = 2 + cryptoRandInt(9)
		expr = fmt.Sprintf("%d × %d = ?", a, b)
		ans = a * b
	}

	// Build 4 unique choices
	opts := []int{ans}
	deltas := []int{-3, -2, -1, 1, 2, 3, 5, -5}
	for len(opts) < 4 {
		cand := ans + deltas[cryptoRandInt(len(deltas))]
		if cand < 0 {
			cand = ans + len(opts) + 2
		}
		dup := false
		for _, o := range opts {
			if o == cand {
				dup = true
				break
			}
		}
		if !dup {
			opts = append(opts, cand)
		}
	}
	// Shuffle
	for i := len(opts) - 1; i > 0; i-- {
		j := cryptoRandInt(i + 1)
		opts[i], opts[j] = opts[j], opts[i]
	}

	sess.PromptText = fmt.Sprintf("请计算：%s", expr)
	sess.ExpectedValue = fmt.Sprintf("%d", ans)

	row := qqbot.ButtonRow{}
	for i, val := range opts {
		row.Buttons = append(row.Buttons, qqbot.NewCallbackButton(
			fmt.Sprintf("m-%d", i),
			fmt.Sprintf("%d", val),
			fmt.Sprintf("cap:%s:ans:%d", sess.Token, val),
			1,
			sess.MemberOpenID,
		))
	}
	md := fmt.Sprintf("%s\n\n**【算术计算人机验证】**\n请计算：`%s`\n\n⏱ 请在 %d 秒内点击正确答案按钮。", cfg.WelcomeMessage, expr, cfg.TimeoutSeconds)
	return &qqbot.OutgoingGroupMessage{
		Content:  md,
		MsgType:  2,
		Markdown: &qqbot.MessageMarkdown{Content: md},
		Keyboard: &qqbot.MessageKeyboard{Content: &qqbot.InlineKeyboard{Rows: []qqbot.ButtonRow{row}}},
	}, nil
}

func (s *CaptchaService) buildEmojiChallenge(cfg *model.CaptchaConfig, sess *model.CaptchaSession) (*qqbot.OutgoingGroupMessage, error) {
	items := []struct {
		emoji string
		name  string
	}{
		{"🍎", "苹果"}, {"🚀", "火箭"}, {"🐱", "小猫"}, {"⚡", "闪电"},
		{"🎵", "音符"}, {"🌸", "樱花"}, {"⚽", "足球"}, {"🔑", "钥匙"},
	}
	// Shuffle and pick 4
	for i := len(items) - 1; i > 0; i-- {
		j := cryptoRandInt(i + 1)
		items[i], items[j] = items[j], items[i]
	}
	chosen := items[:4]
	targetIdx := cryptoRandInt(4)

	sess.PromptText = fmt.Sprintf("请点击【%s】对应的图标按钮", chosen[targetIdx].name)
	sess.ExpectedValue = fmt.Sprintf("%d", targetIdx)

	row := qqbot.ButtonRow{}
	for i, it := range chosen {
		row.Buttons = append(row.Buttons, qqbot.NewCallbackButton(
			fmt.Sprintf("e-%d", i),
			it.emoji,
			fmt.Sprintf("cap:%s:ans:%d", sess.Token, i),
			1,
			sess.MemberOpenID,
		))
	}
	md := fmt.Sprintf("%s\n\n**【Emoji 图形识别验证】**\n请点击下方代表 **「%s」** 的图标按钮（限时 %d 秒）。", cfg.WelcomeMessage, chosen[targetIdx].name, cfg.TimeoutSeconds)
	return &qqbot.OutgoingGroupMessage{
		Content:  md,
		MsgType:  2,
		Markdown: &qqbot.MessageMarkdown{Content: md},
		Keyboard: &qqbot.MessageKeyboard{Content: &qqbot.InlineKeyboard{Rows: []qqbot.ButtonRow{row}}},
	}, nil
}

func (s *CaptchaService) buildColorWordChallenge(cfg *model.CaptchaConfig, sess *model.CaptchaSession) (*qqbot.OutgoingGroupMessage, error) {
	colors := []struct {
		key  string
		word string
		cn   string
		rgba color.RGBA
	}{
		{"red", "RED", "红色", color.RGBA{220, 38, 38, 255}},
		{"blue", "BLUE", "蓝色", color.RGBA{37, 99, 235, 255}},
		{"green", "GREEN", "绿色", color.RGBA{22, 163, 74, 255}},
		{"purple", "PURPLE", "紫色", color.RGBA{147, 51, 234, 255}},
	}
	inkIdx := cryptoRandInt(len(colors))
	wordIdx := (inkIdx + 1 + cryptoRandInt(len(colors)-1)) % len(colors) // deliberately conflicting!

	pngBytes, err := RenderColorWordPNG(colors[wordIdx].word, colors[inkIdx].rgba)
	if err != nil {
		return nil, err
	}

	sess.PromptText = "请点击图片中文字的【字体颜色】（忽略英文单词本身含义）"
	sess.ExpectedValue = colors[inkIdx].key

	row := qqbot.ButtonRow{}
	for _, c := range colors {
		row.Buttons = append(row.Buttons, qqbot.NewCallbackButton(
			"c-"+c.key,
			c.cn,
			fmt.Sprintf("cap:%s:ans:%s", sess.Token, c.key),
			1,
			sess.MemberOpenID,
		))
	}
	content := fmt.Sprintf("%s\n\n**【颜色文字辨别验证（Stroop）】**\n请忽略图片中的英文单词字面含义，点击文字实际的 **字体颜色** 按钮（限时 %d 秒）。", cfg.WelcomeMessage, cfg.TimeoutSeconds)
	return &qqbot.OutgoingGroupMessage{
		Content:  content,
		MsgType:  7,
		ImagePNG: pngBytes,
		Keyboard: &qqbot.MessageKeyboard{Content: &qqbot.InlineKeyboard{Rows: []qqbot.ButtonRow{row}}},
	}, nil
}

func (s *CaptchaService) buildSequenceChallenge(cfg *model.CaptchaConfig, sess *model.CaptchaSession) (*qqbot.OutgoingGroupMessage, error) {
	nums := []string{"1", "2", "3", "4"}
	for i := len(nums) - 1; i > 0; i-- {
		j := cryptoRandInt(i + 1)
		nums[i], nums[j] = nums[j], nums[i]
	}
	target := nums[:3] // Click 3 buttons in order
	stateRaw, _ := json.Marshal(map[string]any{
		"target":  target,
		"clicked": []string{},
	})

	sess.PromptText = fmt.Sprintf("请按顺序依次点击：%s", strings.Join(target, " → "))
	sess.ExpectedValue = strings.Join(target, ",")
	sess.PayloadJSON = string(stateRaw)

	row := qqbot.ButtonRow{}
	for _, n := range []string{"1", "2", "3", "4"} {
		row.Buttons = append(row.Buttons, qqbot.NewCallbackButton(
			"seq-"+n,
			"数字 "+n,
			fmt.Sprintf("cap:%s:ans:%s", sess.Token, n),
			1,
			sess.MemberOpenID,
		))
	}
	md := fmt.Sprintf("%s\n\n**【顺序点击验证】**\n请按顺序依次点击下方按钮：**%s**（限时 %d 秒）。", cfg.WelcomeMessage, strings.Join(target, " → "), cfg.TimeoutSeconds)
	return &qqbot.OutgoingGroupMessage{
		Content:  md,
		MsgType:  2,
		Markdown: &qqbot.MessageMarkdown{Content: md},
		Keyboard: &qqbot.MessageKeyboard{Content: &qqbot.InlineKeyboard{Rows: []qqbot.ButtonRow{row}}},
	}, nil
}

func (s *CaptchaService) buildGridTargetChallenge(cfg *model.CaptchaConfig, sess *model.CaptchaSession) (*qqbot.OutgoingGroupMessage, error) {
	targetCell := cryptoRandInt(9) // 0..8
	targetRow := targetCell/3 + 1
	targetCol := targetCell%3 + 1

	sess.PromptText = fmt.Sprintf("请点击九宫格中 ★ 所在的按钮（第 %d 行第 %d 列）", targetRow, targetCol)
	sess.ExpectedValue = fmt.Sprintf("%d", targetCell)

	rows := make([]qqbot.ButtonRow, 3)
	for r := 0; r < 3; r++ {
		for c := 0; c < 3; c++ {
			idx := r*3 + c
			label := "○"
			style := 0
			if idx == targetCell {
				label = "★"
				style = 1
			}
			rows[r].Buttons = append(rows[r].Buttons, qqbot.NewCallbackButton(
				fmt.Sprintf("g-%d", idx),
				label,
				fmt.Sprintf("cap:%s:ans:%d", sess.Token, idx),
				style,
				sess.MemberOpenID,
			))
		}
	}

	md := fmt.Sprintf("%s\n\n**【九宫格目标点选验证】**\n请点击下方九宫格中的 **★** 按钮（第 %d 行第 %d 列，限时 %d 秒）。", cfg.WelcomeMessage, targetRow, targetCol, cfg.TimeoutSeconds)
	return &qqbot.OutgoingGroupMessage{
		Content:  md,
		MsgType:  2,
		Markdown: &qqbot.MessageMarkdown{Content: md},
		Keyboard: &qqbot.MessageKeyboard{Content: &qqbot.InlineKeyboard{Rows: rows}},
	}, nil
}

func parseModePool(csv string) []string {
	parts := strings.Split(csv, ",")
	valid := make([]string, 0, len(parts))
	allowed := map[string]bool{
		"choice": true, "alphanumeric": true, "math": true,
		"emoji": true, "color_word": true, "sequence": true, "grid_target": true,
	}
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if allowed[p] {
			valid = append(valid, p)
		}
	}
	if len(valid) == 0 {
		return []string{"choice", "math", "emoji"}
	}
	return valid
}

func randomHexToken(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}
