package handler

import (
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/FireGuo/bot-manager/backend/internal/config"
	"github.com/FireGuo/bot-manager/backend/internal/model"
	"github.com/FireGuo/bot-manager/backend/internal/qqbot"
	"github.com/FireGuo/bot-manager/backend/internal/service"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

const CtxGroupOpenID = "group_openid"
const CtxMemberOpenID = "member_openid"

type Handlers struct {
	cfg         *config.Config
	db          *gorm.DB
	auth        *service.AuthService
	wordFilter  *service.WordFilterService
	punish      *service.PunishmentService
	captcha     *service.CaptchaService
	joinRequest *service.JoinRequestService
	dispatcher  *service.BotDispatcher
	mockBot     *qqbot.MockBotClient
	gateway     *qqbot.Gateway
}

func NewHandlers(
	cfg *config.Config,
	db *gorm.DB,
	auth *service.AuthService,
	wordFilter *service.WordFilterService,
	punish *service.PunishmentService,
	captcha *service.CaptchaService,
	joinRequest *service.JoinRequestService,
	dispatcher *service.BotDispatcher,
	mockBot *qqbot.MockBotClient,
	gateway *qqbot.Gateway,
) *Handlers {
	return &Handlers{
		cfg:         cfg,
		db:          db,
		auth:        auth,
		wordFilter:  wordFilter,
		punish:      punish,
		captcha:     captcha,
		joinRequest: joinRequest,
		dispatcher:  dispatcher,
		mockBot:     mockBot,
		gateway:     gateway,
	}
}

func (h *Handlers) Health(c *gin.Context) {
	wsConnected := false
	if h.gateway != nil {
		wsConnected = h.gateway.Connected()
	}
	c.JSON(http.StatusOK, gin.H{
		"status":       "ok",
		"db_driver":    h.cfg.Database.Driver,
		"qq_bot_mode":  h.cfg.QQBot.Mode,
		"sandbox":      h.cfg.QQBot.Sandbox,
		"api_base":     qqbot.ResolveAPIBaseURL(h.cfg.QQBot),
		"ws_connected": wsConnected,
		"simulator":    h.mockBot != nil,
	})
}

// --- Auth ---

func (h *Handlers) SubmitLoginCode(c *gin.Context) {
	var req struct {
		LoginCode string `json:"login_code" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请输入登录码"})
		return
	}
	sess, err := h.auth.SubmitLoginCode(req.LoginCode)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"session_id":       sess.ID,
		"group_openid":     sess.GroupOpenID,
		"verify_code":      sess.VerifyCode,
		"verify_expire_at": sess.VerifyExpireAt,
		"status":           sess.Status,
	})
}

func (h *Handlers) AuthStatus(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("session_id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "无效的会话 ID"})
		return
	}
	status, token, sess, err := h.auth.GetSessionStatus(uint(id))
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
		return
	}
	resp := gin.H{
		"status":       status,
		"group_openid": sess.GroupOpenID,
	}
	if token != "" {
		resp["token"] = token
		resp["verified_by"] = sess.VerifiedBy
	}
	c.JSON(http.StatusOK, resp)
}

func (h *Handlers) AuthMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		authHeader := c.GetHeader("Authorization")
		if !strings.HasPrefix(authHeader, "Bearer ") {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "未登录或 Token 缺失"})
			return
		}
		claims, err := h.auth.ParseJWT(strings.TrimPrefix(authHeader, "Bearer "))
		if err != nil {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "登录已失效，请重新验证"})
			return
		}
		c.Set(CtxGroupOpenID, claims.GroupOpenID)
		c.Set(CtxMemberOpenID, claims.MemberOpenID)
		c.Next()
	}
}

// --- Dashboard & Group ---

func (h *Handlers) DashboardStats(c *gin.Context) {
	gid := c.GetString(CtxGroupOpenID)
	var wordCount, ruleCount, violation24h, captchaPassed, captchaFailed, captchaPending int64
	h.db.Model(&model.BlockedWord{}).Where("group_openid = ?", gid).Count(&wordCount)
	h.db.Model(&model.PunishmentRule{}).Where("group_openid = ? AND enabled = ?", gid, true).Count(&ruleCount)
	h.db.Model(&model.ViolationRecord{}).Where("group_openid = ? AND created_at >= ?", gid, time.Now().Add(-24*time.Hour)).Count(&violation24h)
	h.db.Model(&model.CaptchaSession{}).Where("group_openid = ? AND status = ?", gid, "passed").Count(&captchaPassed)
	h.db.Model(&model.CaptchaSession{}).Where("group_openid = ? AND status IN ?", gid, []string{"failed", "timeout"}).Count(&captchaFailed)
	h.db.Model(&model.CaptchaSession{}).Where("group_openid = ? AND status = ?", gid, "pending").Count(&captchaPending)

	c.JSON(http.StatusOK, gin.H{
		"group_openid":    gid,
		"blocked_words":   wordCount,
		"active_rules":    ruleCount,
		"violations_24h":  violation24h,
		"captcha_passed":  captchaPassed,
		"captcha_failed":  captchaFailed,
		"captcha_pending": captchaPending,
	})
}

func (h *Handlers) GetGroup(c *gin.Context) {
	gid := c.GetString(CtxGroupOpenID)
	_ = h.auth.EnsureGroupDefaults(gid)
	var grp model.Group
	if err := h.db.Where("group_openid = ?", gid).First(&grp).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "群不存在"})
		return
	}
	var admins []model.GroupAdmin
	_ = h.db.Where("group_openid = ?", gid).Order("id ASC").Find(&admins).Error
	c.JSON(http.StatusOK, gin.H{"group": grp, "admins": admins})
}

func (h *Handlers) UpdateGroup(c *gin.Context) {
	gid := c.GetString(CtxGroupOpenID)
	var req struct {
		Name                 string `json:"name"`
		AllowNoSlash         bool   `json:"allow_no_slash"`
		JoinBroadcastEnabled bool   `json:"join_broadcast_enabled"`
		JoinRejectReason     string `json:"join_reject_reason"`
		Enabled              bool   `json:"enabled"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	var grp model.Group
	if err := h.db.Where("group_openid = ?", gid).First(&grp).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "群不存在"})
		return
	}
	if req.Name != "" {
		grp.Name = req.Name
	}
	grp.AllowNoSlash = req.AllowNoSlash
	grp.JoinBroadcastEnabled = req.JoinBroadcastEnabled
	if strings.TrimSpace(req.JoinRejectReason) != "" {
		grp.JoinRejectReason = strings.TrimSpace(req.JoinRejectReason)
	}
	grp.Enabled = req.Enabled
	if err := h.db.Save(&grp).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, grp)
}

func (h *Handlers) ListJoinRequests(c *gin.Context) {
	gid := c.GetString(CtxGroupOpenID)
	list, err := h.joinRequest.List(gid, 50)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, list)
}

func (h *Handlers) HandleJoinRequestDecision(c *gin.Context) {
	gid := c.GetString(CtxGroupOpenID)
	operator := c.GetString(CtxMemberOpenID)
	id, _ := strconv.ParseUint(c.Param("id"), 10, 64)
	var req struct {
		Action string `json:"action" binding:"required"` // approve | decline | blacklist
		Reason string `json:"reason"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	rec, err := h.joinRequest.ProcessDecision(c.Request.Context(), gid, uint(id), req.Action, operator, req.Reason)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, rec)
}

func (h *Handlers) AddGroupAdmin(c *gin.Context) {
	gid := c.GetString(CtxGroupOpenID)
	var req struct {
		MemberOpenID string `json:"member_openid" binding:"required"`
		Role         string `json:"role"`
		Nickname     string `json:"nickname"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if req.Role != "owner" && req.Role != "admin" {
		req.Role = "admin"
	}
	adm := model.GroupAdmin{
		GroupOpenID:  gid,
		MemberOpenID: strings.TrimSpace(req.MemberOpenID),
		Role:         req.Role,
		Nickname:     req.Nickname,
	}
	if err := h.db.Create(&adm).Error; err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "该管理员已存在或写入失败"})
		return
	}
	c.JSON(http.StatusOK, adm)
}

func (h *Handlers) DeleteGroupAdmin(c *gin.Context) {
	gid := c.GetString(CtxGroupOpenID)
	id, _ := strconv.ParseUint(c.Param("id"), 10, 64)
	_ = h.db.Where("group_openid = ? AND id = ?", gid, id).Delete(&model.GroupAdmin{}).Error
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

// --- Blocked Words ---

func (h *Handlers) ListBlockedWords(c *gin.Context) {
	gid := c.GetString(CtxGroupOpenID)
	words, err := h.wordFilter.List(gid, c.Query("q"))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, words)
}

func (h *Handlers) CreateBlockedWord(c *gin.Context) {
	gid := c.GetString(CtxGroupOpenID)
	var req model.BlockedWord
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	req.GroupOpenID = gid
	req.Enabled = true
	if err := h.wordFilter.Create(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, req)
}

func (h *Handlers) UpdateBlockedWord(c *gin.Context) {
	gid := c.GetString(CtxGroupOpenID)
	id, _ := strconv.ParseUint(c.Param("id"), 10, 64)
	var patch map[string]any
	if err := c.ShouldBindJSON(&patch); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	delete(patch, "id")
	delete(patch, "group_openid")
	updated, err := h.wordFilter.Update(gid, uint(id), patch)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, updated)
}

func (h *Handlers) DeleteBlockedWord(c *gin.Context) {
	gid := c.GetString(CtxGroupOpenID)
	id, _ := strconv.ParseUint(c.Param("id"), 10, 64)
	if err := h.wordFilter.Delete(gid, uint(id)); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

func (h *Handlers) ClearBlockedWords(c *gin.Context) {
	gid := c.GetString(CtxGroupOpenID)
	if err := h.wordFilter.ClearAll(gid); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

func (h *Handlers) ImportBlockedWordsTXT(c *gin.Context) {
	gid := c.GetString(CtxGroupOpenID)
	defaultMatchType := c.DefaultPostForm("match_type", "contains")
	defaultCategory := c.PostForm("category")
	defaultWeight, _ := strconv.Atoi(c.DefaultPostForm("weight", "1"))

	var content string
	file, err := c.FormFile("file")
	if err == nil && file != nil {
		f, err := file.Open()
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "无法读取上传文件"})
			return
		}
		defer f.Close()
		b, err := io.ReadAll(io.LimitReader(f, 5<<20)) // 5MB limit
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "读取文件失败"})
			return
		}
		content = string(b)
	} else {
		// Also accept JSON body {content, match_type, category, weight}
		var body struct {
			Content   string `json:"content"`
			MatchType string `json:"match_type"`
			Category  string `json:"category"`
			Weight    int    `json:"weight"`
		}
		if err := c.ShouldBindJSON(&body); err != nil || strings.TrimSpace(body.Content) == "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "请上传 .txt 文件或提供词库文本内容"})
			return
		}
		content = body.Content
		if body.MatchType != "" {
			defaultMatchType = body.MatchType
		}
		if body.Category != "" {
			defaultCategory = body.Category
		}
		if body.Weight > 0 {
			defaultWeight = body.Weight
		}
	}

	res, err := h.wordFilter.ImportTXT(gid, content, defaultMatchType, defaultCategory, defaultWeight)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, res)
}

func (h *Handlers) ExportBlockedWordsTXT(c *gin.Context) {
	gid := c.GetString(CtxGroupOpenID)
	txt, err := h.wordFilter.ExportTXT(gid)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.Header("Content-Disposition", `attachment; filename="blocked-words.txt"`)
	c.Data(http.StatusOK, "text/plain; charset=utf-8", []byte(txt))
}

// --- Punishments ---

func (h *Handlers) GetPunishmentPolicy(c *gin.Context) {
	gid := c.GetString(CtxGroupOpenID)
	_ = h.auth.EnsureGroupDefaults(gid)
	policy, err := h.punish.GetPolicy(gid)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, policy)
}

func (h *Handlers) UpdatePunishmentPolicy(c *gin.Context) {
	gid := c.GetString(CtxGroupOpenID)
	var req model.PunishmentPolicy
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	updated, err := h.punish.UpdatePolicy(gid, &req)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, updated)
}

func (h *Handlers) ListPunishmentRules(c *gin.Context) {
	gid := c.GetString(CtxGroupOpenID)
	rules, err := h.punish.ListRules(gid)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, rules)
}

func (h *Handlers) CreatePunishmentRule(c *gin.Context) {
	gid := c.GetString(CtxGroupOpenID)
	var req model.PunishmentRule
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	req.GroupOpenID = gid
	if err := h.punish.CreateRule(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, req)
}

func (h *Handlers) UpdatePunishmentRule(c *gin.Context) {
	gid := c.GetString(CtxGroupOpenID)
	id, _ := strconv.ParseUint(c.Param("id"), 10, 64)
	var req model.PunishmentRule
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	updated, err := h.punish.UpdateRule(gid, uint(id), &req)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, updated)
}

func (h *Handlers) DeletePunishmentRule(c *gin.Context) {
	gid := c.GetString(CtxGroupOpenID)
	id, _ := strconv.ParseUint(c.Param("id"), 10, 64)
	if err := h.punish.DeleteRule(gid, uint(id)); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

func (h *Handlers) ListViolations(c *gin.Context) {
	gid := c.GetString(CtxGroupOpenID)
	recs, err := h.punish.ListViolations(gid, 100)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, recs)
}

func (h *Handlers) ResetMemberViolations(c *gin.Context) {
	gid := c.GetString(CtxGroupOpenID)
	member := c.Param("member_openid")
	if err := h.punish.ResetMemberViolations(gid, member); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

// --- Captcha ---

func (h *Handlers) GetCaptchaConfig(c *gin.Context) {
	gid := c.GetString(CtxGroupOpenID)
	_ = h.auth.EnsureGroupDefaults(gid)
	cfg, err := h.captcha.GetConfig(gid)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"config":          cfg,
		"supported_modes": service.SupportedCaptchaModes,
	})
}

func (h *Handlers) UpdateCaptchaConfig(c *gin.Context) {
	gid := c.GetString(CtxGroupOpenID)
	var req model.CaptchaConfig
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	updated, err := h.captcha.UpdateConfig(gid, &req)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, updated)
}

func (h *Handlers) ListCaptchaQuestions(c *gin.Context) {
	gid := c.GetString(CtxGroupOpenID)
	list, err := h.captcha.ListQuestions(gid)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, list)
}

func (h *Handlers) CreateCaptchaQuestion(c *gin.Context) {
	gid := c.GetString(CtxGroupOpenID)
	var req model.CaptchaQuestion
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	req.GroupOpenID = gid
	req.Enabled = true
	if err := h.captcha.CreateQuestion(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, req)
}

func (h *Handlers) UpdateCaptchaQuestion(c *gin.Context) {
	gid := c.GetString(CtxGroupOpenID)
	id, _ := strconv.ParseUint(c.Param("id"), 10, 64)
	var req model.CaptchaQuestion
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	updated, err := h.captcha.UpdateQuestion(gid, uint(id), &req)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, updated)
}

func (h *Handlers) DeleteCaptchaQuestion(c *gin.Context) {
	gid := c.GetString(CtxGroupOpenID)
	id, _ := strconv.ParseUint(c.Param("id"), 10, 64)
	if err := h.captcha.DeleteQuestion(gid, uint(id)); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

func (h *Handlers) ListCaptchaSessions(c *gin.Context) {
	gid := c.GetString(CtxGroupOpenID)
	list, err := h.captcha.ListSessions(gid, 50)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, list)
}

// --- Local Simulator (for testing /panel, word filter, punishments & 7 captcha modes without live QQ) ---

func (h *Handlers) SimGroupMessage(c *gin.Context) {
	if h.mockBot == nil {
		c.JSON(http.StatusForbidden, gin.H{"error": "模拟器仅在 mock 模式启用"})
		return
	}
	var req struct {
		GroupOpenID  string `json:"group_openid" binding:"required"`
		MemberOpenID string `json:"member_openid" binding:"required"`
		MemberRole   string `json:"member_role"` // owner | admin | member
		Content      string `json:"content" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	ev := &qqbot.GroupAtMessageEvent{
		ID:          "sim-msg-" + strconv.FormatInt(time.Now().UnixNano(), 10),
		GroupOpenID: req.GroupOpenID,
		Content:     req.Content,
		Author: qqbot.GroupAuthor{
			MemberOpenID: req.MemberOpenID,
			MemberRole:   req.MemberRole,
		},
	}
	if err := h.dispatcher.OnGroupAtMessage(c.Request.Context(), ev); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true, "actions": h.mockBot.Actions()})
}

func (h *Handlers) SimMemberJoin(c *gin.Context) {
	if h.mockBot == nil {
		c.JSON(http.StatusForbidden, gin.H{"error": "模拟器仅在 mock 模式启用"})
		return
	}
	var req struct {
		GroupOpenID  string `json:"group_openid" binding:"required"`
		MemberOpenID string `json:"member_openid" binding:"required"`
		ForceMode    string `json:"force_mode"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	_ = h.auth.EnsureGroupDefaults(req.GroupOpenID)
	sess, err := h.captcha.StartChallenge(c.Request.Context(), req.GroupOpenID, req.MemberOpenID, req.ForceMode)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true, "session": sess, "actions": h.mockBot.Actions()})
}

func (h *Handlers) SimJoinRequest(c *gin.Context) {
	if h.mockBot == nil {
		c.JSON(http.StatusForbidden, gin.H{"error": "模拟器仅在 mock 模式启用"})
		return
	}
	var req struct {
		GroupOpenID   string `json:"group_openid" binding:"required"`
		MemberOpenID  string `json:"member_openid" binding:"required"`
		Username      string `json:"username"`
		VerifyMessage string `json:"verify_message"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	ev := &qqbot.GroupJoinRequestEvent{
		EventID:       "sim-jr-" + strconv.FormatInt(time.Now().UnixNano(), 10),
		GroupOpenID:   req.GroupOpenID,
		MemberOpenID:  req.MemberOpenID,
		Username:      req.Username,
		JoinRequestID: "MOCK_JR_" + strconv.FormatInt(time.Now().UnixNano(), 10),
		ApplySource:   "self_apply",
		VerifyInfo: &qqbot.JoinRequestVerifyInfo{
			Method:        "verify_message",
			VerifyMessage: req.VerifyMessage,
		},
	}
	if err := h.dispatcher.OnJoinRequest(c.Request.Context(), ev); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true, "actions": h.mockBot.Actions()})
}

func (h *Handlers) SimInteraction(c *gin.Context) {
	if h.mockBot == nil {
		c.JSON(http.StatusForbidden, gin.H{"error": "模拟器仅在 mock 模式启用"})
		return
	}
	var req struct {
		GroupOpenID  string `json:"group_openid" binding:"required"`
		MemberOpenID string `json:"member_openid" binding:"required"`
		ButtonData   string `json:"button_data" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	ev := &qqbot.InteractionEvent{
		ID:                "sim-int-" + strconv.FormatInt(time.Now().UnixNano(), 10),
		Type:              11,
		GroupOpenID:       req.GroupOpenID,
		GroupMemberOpenID: req.MemberOpenID,
	}
	ev.Data.Resolved.ButtonData = req.ButtonData
	ev.Data.Resolved.UserID = req.MemberOpenID
	if err := h.dispatcher.OnInteraction(c.Request.Context(), ev); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true, "actions": h.mockBot.Actions()})
}

func (h *Handlers) SimGetActions(c *gin.Context) {
	if h.mockBot == nil {
		c.JSON(http.StatusOK, []any{})
		return
	}
	c.JSON(http.StatusOK, h.mockBot.Actions())
}

func (h *Handlers) SimClearActions(c *gin.Context) {
	if h.mockBot != nil {
		h.mockBot.ClearActions()
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}
