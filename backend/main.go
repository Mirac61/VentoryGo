package main

import (
	"context"
	"log"
	"os"

	"github.com/Mirac61/VentoryGo/backend/internal/auth"
	"github.com/Mirac61/VentoryGo/backend/internal/customer"
	"github.com/Mirac61/VentoryGo/backend/internal/db"
	"github.com/Mirac61/VentoryGo/backend/internal/invoice"
	"github.com/Mirac61/VentoryGo/backend/internal/invoice/pdf"
)

func main() {
	ctx := context.Background()

	connString := os.Getenv("DATABASE_URL")
	pool, err := db.NewPool(ctx, connString)
	if err != nil {
		log.Fatalf("failed to connect to database: %v", err)
	}
	defer pool.Close()
	log.Println("connected to database successfully")

	if err := migrateDatabase(pool); err != nil {
		log.Fatalf("failed to migrate database: %v", err)
	}

	cookieSecure, err := auth.CookieSecureFromEnv()
	if err != nil {
		log.Fatalf("failed to read cookie config: %v", err)
	}

	sessionTTL, err := auth.SessionTTLFromEnv()
	if err != nil {
		log.Fatalf("failed to read session config: %v", err)
	}

	repo := invoice.NewPostgresRepository(pool)
	service := invoice.NewService(repo)
	handler := invoice.NewHandler(service, func(inv invoice.Invoice) ([]byte, error) {
		return pdf.Generate(inv, pdf.Default)
	})
	customerService := customer.NewService(customer.NewPostgresRepository(pool))
	service.UseCustomers(customerService)
	customerHandler := customer.NewHandler(customerService)
	hashConcurrency, err := auth.HashConcurrencyFromEnv()
	if err != nil {
		log.Fatalf("invalid hash concurrency: %v", err)
	}
	hasher, err := auth.NewHasher(hashConcurrency)
	if err != nil {
		log.Fatalf("failed to create password hasher: %v", err)
	}
	log.Printf("password hashing limited to %d concurrent requests", hashConcurrency)

	authRepo := auth.NewPostgresRepository(pool)
	sessionStore := auth.NewPostgresSessionStore(pool)
	membershipStore := auth.NewPostgresMembershipStore(pool)
	authService := auth.NewServiceWithSessionTTL(authRepo, sessionStore, sessionTTL, hasher)
	rateLimits, err := auth.RateLimitsFromEnv()
	if err != nil {
		log.Fatalf("failed to read rate limit config: %v", err)
	}
	if rateLimits == nil {
		log.Print("WARNING: rate limiting is disabled (RATE_LIMIT_ENABLED=false)")
	}
	authHandler := auth.NewHandler(authService, cookieSecure, rateLimits)

	r := newRouter(handler, customerHandler, authHandler, sessionStore, membershipStore, sessionTTL, cookieSecure)

	if err := setTrustedProxies(r, os.Getenv("TRUSTED_PROXIES")); err != nil {
		log.Fatalf("invalid TRUSTED_PROXIES: %v", err)
	}

	log.Print("server started")
	if err := r.Run(":8080"); err != nil {
		log.Fatalf("server failed: %v", err)
	}
}
