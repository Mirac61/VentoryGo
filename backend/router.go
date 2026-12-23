package main

import (
	"strings"
	"time"

	"github.com/Mirac61/VentoryGo/backend/internal/auth"
	"github.com/Mirac61/VentoryGo/backend/internal/customer"
	"github.com/Mirac61/VentoryGo/backend/internal/httperror"
	"github.com/Mirac61/VentoryGo/backend/internal/invoice"
	"github.com/gin-gonic/gin"
)

// setTrustedProxies expects comma-separated IPs or CIDR ranges.
func setTrustedProxies(r *gin.Engine, value string) error {
	if value == "" {
		return r.SetTrustedProxies(nil)
	}
	proxies := strings.Split(value, ",")
	for i := range proxies {
		proxies[i] = strings.TrimSpace(proxies[i])
	}
	return r.SetTrustedProxies(proxies)
}

func newRouter(
	invoices *invoice.Handler,
	customers *customer.Handler,
	authHandler *auth.Handler,
	sessions auth.SessionStore,
	memberships auth.MembershipStore,
	sessionTTL time.Duration,
	cookieSecure bool,
) *gin.Engine {
	r := gin.New()
	// Gin trusts every proxy by default, so a forged X-Forwarded-For would bypass
	// the IP limit.
	_ = r.SetTrustedProxies(nil)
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

	cust := r.Group("/api/customers", auth.RequireAuth(sessions, memberships, sessionTTL, cookieSecure))
	cust.GET("", customers.List)
	cust.GET("/:id", customers.GetByID)
	cust.POST("", customers.Create)
	cust.PUT("/:id", customers.Update)
	cust.DELETE("/:id", customers.Delete)

	tenant := r.Group("/api/tenant", auth.RequireAuth(sessions, memberships, sessionTTL, cookieSecure))
	tenant.GET("", invoices.GetTenantProfile)
	tenant.PUT("", auth.RequireOwner(), invoices.UpdateTenantProfile)

	r.POST("/api/auth/register", authHandler.LimitIP, authHandler.Register)
	r.POST("/api/auth/login", authHandler.LimitIP, authHandler.Login)
	r.POST("/api/auth/logout", authHandler.Logout)
	r.GET("/api/auth/me", auth.RequireAuth(sessions, memberships, sessionTTL, cookieSecure), authHandler.Me)
	return r
}
