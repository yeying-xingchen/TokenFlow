package routes

import (
	"github.com/Wei-Shaw/sub2api/internal/handler"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

// RegisterPublicPelicanShowcaseRoutes exposes published snapshots to site API keys.
// Reads do not run tests, call model providers, or consume an API key's balance.
func RegisterPublicPelicanShowcaseRoutes(v1 *gin.RouterGroup, h *handler.Handlers, apiKeyAuth middleware.APIKeyAuthMiddleware, limiter *middleware.PanelRateLimiter) {
	showcase := v1.Group("/public/pelican-showcase")
	showcase.Use(func(c *gin.Context) {
		// Auth failures must never be cached. Successful reads allow only private
		// storage with revalidation, so a CDN cannot bypass API key authentication.
		c.Header("Cache-Control", "no-store")
		c.Writer.Header().Add("Vary", "Authorization, X-API-Key, X-Goog-API-Key")
		c.Next()
	})
	showcase.Use(limiter.PublicIP())
	showcase.Use(gin.HandlerFunc(apiKeyAuth))
	showcase.Use(limiter.Global())
	showcase.GET("", h.PelicanShowcase.PublicList)
	showcase.HEAD("", h.PelicanShowcase.PublicList)
	showcase.GET("/items/:id", h.PelicanShowcase.PublicItem)
	showcase.HEAD("/items/:id", h.PelicanShowcase.PublicItem)
}

func RegisterPelicanShowcaseRoutes(v1 *gin.RouterGroup, h *handler.Handlers, jwtAuth middleware.JWTAuthMiddleware, settings *service.SettingService, limiter *middleware.PanelRateLimiter) {
	showcase := v1.Group("/pelican-showcase")
	showcase.Use(gin.HandlerFunc(jwtAuth))
	showcase.Use(middleware.BackendModeUserGuard(settings))
	showcase.Use(limiter.Global())
	showcase.GET("", h.PelicanShowcase.List)
	showcase.GET("/items/:id", h.PelicanShowcase.GetItem)
}

func registerPelicanAdminRoutes(admin *gin.RouterGroup, h *handler.Handlers) {
	admin.GET("/pelican-group-tests", h.Admin.PelicanGroupTest.ListPlans)
	admin.POST("/pelican-group-tests", h.Admin.PelicanGroupTest.CreatePlan)
	admin.PUT("/pelican-group-tests/:id", h.Admin.PelicanGroupTest.UpdatePlan)
	admin.DELETE("/pelican-group-tests/:id", h.Admin.PelicanGroupTest.DeletePlan)
	admin.POST("/pelican-group-tests/:id/run", h.Admin.PelicanGroupTest.RunPlan)
	admin.GET("/pelican-group-test-results", h.Admin.PelicanGroupTest.ListResults)
	admin.GET("/pelican-group-test-results/:id", h.Admin.PelicanGroupTest.GetResult)
	admin.GET("/pelican-question-bank", h.Admin.PelicanQuestionBank.Get)
	admin.PUT("/pelican-question-bank", h.Admin.PelicanQuestionBank.Update)
	admin.GET("/pelican-showcase/settings", h.PelicanShowcase.GetSettings)
	admin.PUT("/pelican-showcase/settings", h.PelicanShowcase.UpdateSettings)
	admin.DELETE("/pelican-showcase/items/:id", h.PelicanShowcase.DeleteItem)
}
