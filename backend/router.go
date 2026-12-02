package main

import (
	"time"

	"github.com/Mirac61/VentoryGo/backend/internal/auth"
	"github.com/Mirac61/VentoryGo/backend/internal/httperror"
	"github.com/Mirac61/VentoryGo/backend/internal/invoice"
	"github.com/gin-gonic/gin"
)

func newRouter(
	invoices *invoice.Handler,
	authHandler *auth.Handler,
	sessions auth.SessionStore,
	memberships auth.MembershipStore,
	sessionTTL time.Duration,
	cookieSecure bool,
) *gin.Engine {
	r := gin.New()
	r.Use(gin.Logger(), gin.Recovery(), httperror.RequestID())

	grp := r.Group("/api/invoices", auth.RequireAuth(sessions, memberships, sessionTTL, cookieSecure))
	grp.GET("", invoices.GetAll)
	grp.GET("/:id", invoices.GetByID)
	grp.GET("/:id/pdf", invoices.DownloadPDF)
	grp.POST("", invoices.Create)
	grp.POST("/:id/issue", invoices.Issue)
	grp.DELETE("/:id", invoices.Delete)
	grp.PUT("/:id", invoices.Update)
	grp.PATCH("/:id", invoices.PartialUpdate)

	tenant := r.Group("/api/tenant", auth.RequireAuth(sessions, memberships, sessionTTL, cookieSecure))
	tenant.GET("", invoices.GetTenantProfile)
	tenant.PUT("", auth.RequireOwner(), invoices.UpdateTenantProfile)

	r.POST("/api/auth/register", authHandler.Register)
	r.POST("/api/auth/login", authHandler.Login)
	r.POST("/api/auth/logout", authHandler.Logout)
	r.GET("/api/auth/me", auth.RequireAuth(sessions, memberships, sessionTTL, cookieSecure), authHandler.Me)
	return r
}
