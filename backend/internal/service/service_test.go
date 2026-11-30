package service_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/FireGuo/bot-manager/backend/internal/config"
	"github.com/FireGuo/bot-manager/backend/internal/database"
	"github.com/FireGuo/bot-manager/backend/internal/model"
	"github.com/FireGuo/bot-manager/backend/internal/qqbot"
	"github.com/FireGuo/bot-manager/backend/internal/service"
)

func setupTestEnv(t *testing.T) (*config.Config, *qqbot.MockBotClient, *service.AuthService, *service.WordFilterService, *service.PunishmentService, *service.CaptchaService, *service.BotDispatcher) {
	t.Helper()
	cfg := config.Load()
	cfg.Database.Driver = "sqlite"
	cfg.Database.DSN = ":memory:"
	cfg.Auth.JWTSecret = "test-secret-key"
	cfg.Auth.LoginCodeTTL = 10 * time.Minute
	cfg.Auth.VerifyCodeTTL = 5 * time.Minute

	db, err := database.Open(cfg.Database)
	if err != nil {
		t.Fatalf("open test db: %v", err)
	}
	mockBot := qqbot.NewMockBotClient()
	authSvc := service.NewAuthService(db, cfg, mockBot)
	wordSvc := service.NewWordFilterService(db)
	punishSvc := service.NewPunishmentService(db, mockBot)
	captchaSvc := service.NewCaptchaService(db, mockBot)
	joinReqSvc := service.NewJoinRequestService(db, mockBot, authSvc)
	dispatcher := service.NewBotDispatcher(db, cfg, mockBot, authSvc, wordSvc, punishSvc, captchaSvc, joinReqSvc)
	return cfg, mockBot, authSvc, wordSvc, punishSvc, captchaSvc, dispatcher
}

func TestPanelTwoStepAuthFlow(t *testing.T) {
	_, mockBot, authSvc, _, _, _, dispatcher := setupTestEnv(t)
	ctx := context.Background()
	gid := "GROUP_OPENID_001"

	// 1. Regular member sends /panel -> must have NO response
	err := dispatcher.OnGroupAtMessage(ctx, &qqbot.GroupAtMessageEvent{
		ID:          "m1",
		GroupOpenID: gid,
		Content:     "/panel",
		Author:      qqbot.GroupAuthor{MemberOpenID: "USER_NORMAL", MemberRole: "member"},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(mockBot.Actions()) != 0 {
		t.Fatalf("expected 0 actions for regular member, got %d", len(mockBot.Actions()))
	}

	// 2. Admin sends "panel" without slash -> receives login_code
	err = dispatcher.OnGroupAtMessage(ctx, &qqbot.GroupAtMessageEvent{
		ID:          "m2",
		GroupOpenID: gid,
		Content:     "panel",
		Author:      qqbot.GroupAuthor{MemberOpenID: "USER_ADMIN", MemberRole: "admin"},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	acts := mockBot.Actions()
	if len(acts) != 1 || !strings.Contains(acts[0].Content, "BM1.") {
		t.Fatalf("expected login_code message, got: %+v", acts)
	}

	// Extract BM1.xxx.yyy
	var loginCode string
	for _, line := range strings.Split(acts[0].Content, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "BM1.") {
			loginCode = line
			break
		}
	}
	if loginCode == "" {
		t.Fatalf("failed to parse login code from: %s", acts[0].Content)
	}

	// 3. Submit login_code on web panel -> get 6-digit verify code
	sess, err := authSvc.SubmitLoginCode(loginCode)
	if err != nil {
		t.Fatalf("SubmitLoginCode failed: %v", err)
	}
	if len(sess.VerifyCode) != 6 || sess.GroupOpenID != gid {
		t.Fatalf("expected 6-digit code for %s, got %+v", gid, sess)
	}

	// 4. Regular member tries "panel <code>" -> must be ignored
	mockBot.ClearActions()
	_ = dispatcher.OnGroupAtMessage(ctx, &qqbot.GroupAtMessageEvent{
		ID:          "m3",
		GroupOpenID: gid,
		Content:     "panel " + sess.VerifyCode,
		Author:      qqbot.GroupAuthor{MemberOpenID: "USER_NORMAL", MemberRole: "member"},
	})
	if len(mockBot.Actions()) != 0 {
		t.Fatalf("regular member should not be able to verify code")
	}

	// 5. Group owner sends "panel <code>" -> verified & JWT issued
	_ = dispatcher.OnGroupAtMessage(ctx, &qqbot.GroupAtMessageEvent{
		ID:          "m4",
		GroupOpenID: gid,
		Content:     "panel " + sess.VerifyCode,
		Author:      qqbot.GroupAuthor{MemberOpenID: "USER_OWNER", MemberRole: "owner"},
	})
	status, jwtToken, _, err := authSvc.GetSessionStatus(sess.ID)
	if err != nil || status != "verified" || jwtToken == "" {
		t.Fatalf("expected verified + jwt, got status=%s err=%v", status, err)
	}
	claims, err := authSvc.ParseJWT(jwtToken)
	if err != nil || claims.GroupOpenID != gid {
		t.Fatalf("invalid jwt claims: %+v err=%v", claims, err)
	}
}

func TestBlockedWordsTXTImportAndEscalation(t *testing.T) {
	_, mockBot, authSvc, wordSvc, punishSvc, _, dispatcher := setupTestEnv(t)
	ctx := context.Background()
	gid := "GROUP_OPENID_002"
	_ = authSvc.EnsureGroupDefaults(gid)

	txt := `
# 广告屏蔽词
加微信|1|contains|广告
代开发票|5|contains|高危
^测试精确$|1|regex|正则
加微信
`
	res, err := wordSvc.ImportTXT(gid, txt, "contains", "默认", 1)
	if err != nil {
		t.Fatalf("ImportTXT failed: %v", err)
	}
	if res.Imported != 3 || res.Skipped != 1 {
		t.Fatalf("unexpected import result: %+v", res)
	}

	// Add a points-based instant kick rule for >= 5 points
	err = punishSvc.CreateRule(&model.PunishmentRule{
		GroupOpenID: gid,
		Name:        "高危词直接踢出",
		TriggerType: "points",
		Threshold:   5,
		Action:      "kick",
		Priority:    10,
		Enabled:     true,
	})
	if err != nil {
		t.Fatalf("CreateRule failed: %v", err)
	}

	// Member sends high-weight word -> immediate kick
	mockBot.ClearActions()
	_ = dispatcher.OnGroupAtMessage(ctx, &qqbot.GroupAtMessageEvent{
		ID:          "v1",
		GroupOpenID: gid,
		Content:     "需要代开发票请联系我",
		Author:      qqbot.GroupAuthor{MemberOpenID: "BAD_USER", MemberRole: "member"},
	})

	kicked := false
	for _, a := range mockBot.Actions() {
		if a.Type == "kick" && a.MemberOpenID == "BAD_USER" {
			kicked = true
		}
	}
	if !kicked {
		t.Fatalf("expected BAD_USER to be kicked, actions: %+v", mockBot.Actions())
	}
}

func TestAllSevenCaptchaModes(t *testing.T) {
	_, mockBot, authSvc, _, _, captchaSvc, dispatcher := setupTestEnv(t)
	ctx := context.Background()
	gid := "GROUP_OPENID_003"
	_ = authSvc.EnsureGroupDefaults(gid)

	// Enable captcha with mute_on_join=true, max_attempts=1, fail_action=kick
	cfg, _ := captchaSvc.GetConfig(gid)
	cfg.Enabled = true
	cfg.MuteOnJoin = true
	cfg.MaxAttempts = 1
	cfg.FailAction = "kick"
	_, _ = captchaSvc.UpdateConfig(gid, cfg)

	// Add a custom choice question
	optsJSON, _ := json.Marshal([]string{"错误A", "正确B", "错误C"})
	_ = captchaSvc.CreateQuestion(&model.CaptchaQuestion{
		GroupOpenID:  gid,
		Prompt:       "测试选择题",
		OptionsJSON:  string(optsJSON),
		CorrectIndex: 1,
		Enabled:      true,
	})

	modes := []string{"choice", "alphanumeric", "math", "emoji", "color_word", "sequence", "grid_target"}
	for _, mode := range modes {
		mockBot.ClearActions()
		member := "NEW_USER_" + mode
		sess, err := captchaSvc.StartChallenge(ctx, gid, member, mode)
		if err != nil || sess == nil {
			t.Fatalf("StartChallenge(%s) failed: %v", mode, err)
		}

		// Verify muted on join
		muted := false
		for _, a := range mockBot.Actions() {
			if a.Type == "mute" && a.MemberOpenID == member {
				muted = true
			}
		}
		if !muted {
			t.Fatalf("mode %s: expected member to be muted on join", mode)
		}

		// Solve challenge
		switch mode {
		case "alphanumeric":
			_ = dispatcher.OnGroupAtMessage(ctx, &qqbot.GroupAtMessageEvent{
				ID:          "cap-reply",
				GroupOpenID: gid,
				Content:     strings.ToLower(sess.ExpectedValue),
				Author:      qqbot.GroupAuthor{MemberOpenID: member, MemberRole: "member"},
			})
		case "sequence":
			steps := strings.Split(sess.ExpectedValue, ",")
			for _, step := range steps {
				ev := &qqbot.InteractionEvent{
					ID:                "int-" + step,
					Type:              11,
					GroupOpenID:       gid,
					GroupMemberOpenID: member,
				}
				ev.Data.Resolved.ButtonData = "cap:" + sess.Token + ":ans:" + step
				_ = dispatcher.OnInteraction(ctx, ev)
			}
		default:
			ev := &qqbot.InteractionEvent{
				ID:                "int-" + mode,
				Type:              11,
				GroupOpenID:       gid,
				GroupMemberOpenID: member,
			}
			ev.Data.Resolved.ButtonData = "cap:" + sess.Token + ":ans:" + sess.ExpectedValue
			_ = dispatcher.OnInteraction(ctx, ev)
		}

		// Verify unmuted after passing
		unmuted := false
		for _, a := range mockBot.Actions() {
			if a.Type == "unmute" && a.MemberOpenID == member {
				unmuted = true
			}
		}
		if !unmuted {
			t.Fatalf("mode %s: expected member to be unmuted after solving, actions=%+v", mode, mockBot.Actions())
		}
	}

	// Also verify wrong answer triggers kick
	mockBot.ClearActions()
	sess, _ := captchaSvc.StartChallenge(ctx, gid, "BOT_SPAMMER", "choice")
	ev := &qqbot.InteractionEvent{
		ID:                "int-wrong",
		Type:              11,
		GroupOpenID:       gid,
		GroupMemberOpenID: "BOT_SPAMMER",
	}
	ev.Data.Resolved.ButtonData = "cap:" + sess.Token + ":ans:0"
	_ = dispatcher.OnInteraction(ctx, ev)

	kicked := false
	for _, a := range mockBot.Actions() {
		if a.Type == "kick" && a.MemberOpenID == "BOT_SPAMMER" {
			kicked = true
		}
	}
	if !kicked {
		t.Fatalf("expected BOT_SPAMMER to be kicked on wrong answer")
	}
}

func TestJoinRequestBroadcastAndApproval(t *testing.T) {
	cfg := config.Load()
	cfg.Database.Driver = "sqlite"
	cfg.Database.DSN = ":memory:"
	db, err := database.Open(cfg.Database)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	mockBot := qqbot.NewMockBotClient()
	mockBot.SetMemberRole("G_JR", "ADMIN_1", "admin", "管理员")
	authSvc := service.NewAuthService(db, cfg, mockBot)
	wordSvc := service.NewWordFilterService(db)
	punishSvc := service.NewPunishmentService(db, mockBot)
	captchaSvc := service.NewCaptchaService(db, mockBot)
	jrSvc := service.NewJoinRequestService(db, mockBot, authSvc)
	dispatcher := service.NewBotDispatcher(db, cfg, mockBot, authSvc, wordSvc, punishSvc, captchaSvc, jrSvc)

	ctx := context.Background()
	_ = authSvc.EnsureGroupDefaults("G_JR")
	db.Model(&model.Group{}).Where("group_openid = ?", "G_JR").Update("join_broadcast_enabled", true)

	err = dispatcher.OnJoinRequest(ctx, &qqbot.GroupJoinRequestEvent{
		EventID:       "ev-jr-1",
		GroupOpenID:   "G_JR",
		JoinRequestID: "JR_LONG_TOKEN_12345",
		MemberOpenID:  "APPLICANT_1",
		Username:      "小明",
		ApplySource:   "self_apply",
		VerifyInfo: &qqbot.JoinRequestVerifyInfo{
			Method:        "verify_message",
			VerifyMessage: "我是来看资料的",
		},
	})
	if err != nil {
		t.Fatalf("OnJoinRequest failed: %v", err)
	}

	acts := mockBot.Actions()
	if len(acts) != 1 || acts[0].Keyboard == nil || len(acts[0].Keyboard.Content.Rows) != 1 {
		t.Fatalf("expected broadcast card with callback buttons, got %+v", acts)
	}
	approveData := acts[0].Keyboard.Content.Rows[0].Buttons[0].Action.Data

	// Regular member clicks approve -> must NOT approve
	mockBot.ClearActions()
	evNormal := &qqbot.InteractionEvent{
		ID:                "int-normal",
		Type:              11,
		GroupOpenID:       "G_JR",
		GroupMemberOpenID: "NORMAL_USER",
	}
	evNormal.Data.Resolved.ButtonData = approveData
	_ = dispatcher.OnInteraction(ctx, evNormal)
	for _, a := range mockBot.Actions() {
		if a.Type == "join_approve" {
			t.Fatalf("non-admin should not approve join request")
		}
	}

	// Admin clicks approve -> must call ApproveJoinRequest(approve)
	mockBot.ClearActions()
	evAdmin := &qqbot.InteractionEvent{
		ID:                "int-admin",
		Type:              11,
		GroupOpenID:       "G_JR",
		GroupMemberOpenID: "ADMIN_1",
	}
	evAdmin.Data.Resolved.ButtonData = approveData
	_ = dispatcher.OnInteraction(ctx, evAdmin)

	approved := false
	for _, a := range mockBot.Actions() {
		if a.Type == "join_approve" && a.MemberOpenID == "APPLICANT_1" {
			approved = true
		}
	}
	if !approved {
		t.Fatalf("expected APPLICANT_1 join request to be approved, actions=%+v", mockBot.Actions())
	}
}
