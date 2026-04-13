package main

import (
	"context"
	"errors"
	"log"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"go-picpay-simplified/internal/client"
	"go-picpay-simplified/internal/config"
	"go-picpay-simplified/internal/db"
	"go-picpay-simplified/internal/handler"
	"go-picpay-simplified/internal/middleware"
	"go-picpay-simplified/internal/service"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"
	swaggerFiles "github.com/swaggo/files"
	ginSwagger "github.com/swaggo/gin-swagger"

	_ "go-picpay-simplified/docs"
)

// @title           PicPay Simplificado API
// @version         1.0
// @description     REST API for simplified transfers between users and merchants. Every transfer requires an Idempotency-Key header so retries do not duplicate money movement; the first success returns 201, replays return 200 with the same transfer id. Read-only endpoints expose wallet balance and transfer history. GET /health is liveness; GET /ready checks the database.
// @host            localhost:8080
// @BasePath        /

func main() {
	if err := godotenv.Load(); err != nil && !errors.Is(err, os.ErrNotExist) {
		log.Printf("warning: load .env: %v", err)
	}

	cfg, err := config.Load()
	if err != nil {
		log.Fatal(err)
	}

	ctx := context.Background()
	pool, err := pgxpool.New(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("db: %v", err)
	}
	defer pool.Close()

	if err := pool.Ping(ctx); err != nil {
		log.Fatalf("db ping: %v", err)
	}
	if err := db.EnsureTransferIdempotencyTable(ctx, pool); err != nil {
		log.Fatalf("db migrate: %v", err)
	}

	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))

	auth := client.NewAuthorizer(cfg.AuthorizeURL, cfg.HTTPClientTimeout)
	notify := client.NewNotifier(cfg.NotifyURL, cfg.HTTPClientTimeout)
	svc := service.NewTransferService(pool, auth, notify, logger)
	readSvc := service.NewReadService(pool)
	h := handler.NewTransfer(svc)
	readH := handler.NewRead(readSvc)

	r := gin.New()
	r.Use(gin.Recovery())
	r.Use(middleware.RequestID())
	r.Use(middleware.SlogWithRequest(logger))
	r.Use(gin.Logger())
	r.GET("/health", handler.Health)
	r.GET("/ready", handler.Ready(pool))
	r.POST("/transfer", h.PostTransfer)
	r.GET("/users/:userId/wallet", readH.GetWallet)
	r.GET("/users/:userId/transfers", readH.ListTransfers)
	r.GET("/transfers/:id", readH.GetTransfer)
	r.GET("/swagger/*any", ginSwagger.WrapHandler(swaggerFiles.Handler))

	srv := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           r,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
	}

	go func() {
		log.Printf("listening on %s", cfg.HTTPAddr)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("listen: %v", err)
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Printf("shutdown: %v", err)
	}
}
