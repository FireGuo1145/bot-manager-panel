package api

import (
	"net/http"
	"strings"

	"github.com/FireGuo/bot-manager/backend/internal/api/handler"
	"github.com/FireGuo/bot-manager/backend/internal/config"
	"github.com/FireGuo/bot-manager/backend/internal/webui"
	"github.com/gin-gonic/gin"
)

func NewRouter(cfg *config.Config, h *handler.Handlers) *gin.Engine {
	r := gin.Default()
	r.Use(corsMiddleware(cfg.Server.AllowOrigins))

	v1 := r.Group("/api/v1")
	{
		v1.GET("/health", h.Health)

		// Two-step /panel auth
		v1.POST("/auth/login-code", h.SubmitLoginCode)
		v1.GET("/auth/status/:session_id", h.AuthStatus)

		// Built-in simulator (active when QQ_BOT_MODE=mock or credentials not yet set)
		sim := v1.Group("/simulator")
		{
			sim.POST("/message", h.SimGroupMessage)
			sim.POST("/join", h.SimMemberJoin)
			sim.POST("/join-request", h.SimJoinRequest)
			sim.POST("/interaction", h.SimInteraction)
			sim.GET("/actions", h.SimGetActions)
			sim.DELETE("/actions", h.SimClearActions)
		}

		// Protected management routes (scoped to authenticated group_openid)
		authed := v1.Group("")
		authed.Use(h.AuthMiddleware())
		{
			authed.GET("/dashboard/stats", h.DashboardStats)

			authed.GET("/group", h.GetGroup)
			authed.PUT("/group", h.UpdateGroup)
			authed.POST("/group/admins", h.AddGroupAdmin)
			authed.DELETE("/group/admins/:id", h.DeleteGroupAdmin)
			authed.GET("/join-requests", h.ListJoinRequests)
			authed.POST("/join-requests/:id/handle", h.HandleJoinRequestDecision)

			authed.GET("/blocked-words", h.ListBlockedWords)
			authed.POST("/blocked-words", h.CreateBlockedWord)
			authed.PUT("/blocked-words/:id", h.UpdateBlockedWord)
			authed.DELETE("/blocked-words/:id", h.DeleteBlockedWord)
			authed.DELETE("/blocked-words", h.ClearBlockedWords)
			authed.POST("/blocked-words/import", h.ImportBlockedWordsTXT)
			authed.GET("/blocked-words/export", h.ExportBlockedWordsTXT)

			authed.GET("/punishments/policy", h.GetPunishmentPolicy)
			authed.PUT("/punishments/policy", h.UpdatePunishmentPolicy)
			authed.GET("/punishments/rules", h.ListPunishmentRules)
			authed.POST("/punishments/rules", h.CreatePunishmentRule)
			authed.PUT("/punishments/rules/:id", h.UpdatePunishmentRule)
			authed.DELETE("/punishments/rules/:id", h.DeletePunishmentRule)
			authed.GET("/punishments/violations", h.ListViolations)
			authed.DELETE("/punishments/violations/:member_openid", h.ResetMemberViolations)

			authed.GET("/captcha/config", h.GetCaptchaConfig)
			authed.PUT("/captcha/config", h.UpdateCaptchaConfig)
			authed.GET("/captcha/questions", h.ListCaptchaQuestions)
			authed.POST("/captcha/questions", h.CreateCaptchaQuestion)
			authed.PUT("/captcha/questions/:id", h.UpdateCaptchaQuestion)
			authed.DELETE("/captcha/questions/:id", h.DeleteCaptchaQuestion)
			authed.GET("/captcha/sessions", h.ListCaptchaSessions)
		}
	}

	// Serve embedded shadcn/Vite frontend SPA
	webui.RegisterSPA(r)

	return r
}

func corsMiddleware(allowOrigins string) gin.HandlerFunc {
	allowed := strings.Split(allowOrigins, ",")
	for i := range allowed {
		allowed[i] = strings.TrimSpace(allowed[i])
	}
	return func(c *gin.Context) {
		origin := c.GetHeader("Origin")
		if origin != "" {
			for _, o := range allowed {
				if o == "*" || o == origin {
					c.Header("Access-Control-Allow-Origin", origin)
					break
				}
			}
			c.Header("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
			c.Header("Access-Control-Allow-Headers", "Origin, Content-Type, Authorization")
			c.Header("Access-Control-Allow-Credentials", "true")
		}
		if c.Request.Method == http.MethodOptions {
			c.AbortWithStatus(http.StatusNoContent)
			return
		}
		c.Next()
	}
}
