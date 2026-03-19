package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"dharmaai/backend/internal/ai"
	"dharmaai/backend/internal/auth"
	"dharmaai/backend/internal/cache"
	"dharmaai/backend/internal/config"
	"dharmaai/backend/internal/db"
	"dharmaai/backend/internal/handlers"
	"dharmaai/backend/internal/jobs"
	"dharmaai/backend/internal/middleware"
	"dharmaai/backend/internal/storage"
	"dharmaai/backend/internal/ws"

	"github.com/gofiber/adaptor/v2"
	"github.com/gofiber/fiber/v2"
	fcompress "github.com/gofiber/fiber/v2/middleware/compress"
	"github.com/gofiber/fiber/v2/middleware/cors"
	flogger "github.com/gofiber/fiber/v2/middleware/logger"
	"github.com/gofiber/fiber/v2/middleware/recover"
	gws "github.com/gofiber/websocket/v2"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

func main() {
	// Structured JSON logging
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
		Level: slog.LevelInfo,
	})))

	cfg := config.Load()

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	// ── PostgreSQL ──────────────────────────────────────────────────────────
	pool, err := db.NewPool(ctx, cfg.PostgresDSN)
	if err != nil {
		slog.Error("PostgreSQL failed", "err", err)
		if !cfg.IsDevelopment {
			os.Exit(1)
		}
		slog.Warn("DEV MODE: continuing without PostgreSQL")
	}
	if pool != nil {
		migCtx, migCancel := context.WithTimeout(context.Background(), 15*time.Second)
		if err := db.RunMigrations(migCtx, pool); err != nil {
			slog.Error("Migrations failed", "err", err)
		}
		migCancel()
	}

	// ── Redis ───────────────────────────────────────────────────────────────
	redisClient, err := cache.NewClient(ctx, cfg.RedisURL)
	if err != nil {
		slog.Error("Redis failed", "err", err)
		if !cfg.IsDevelopment {
			os.Exit(1)
		}
		slog.Warn("DEV MODE: continuing without Redis")
		redisClient = nil
	}

	// ── Firebase Auth ───────────────────────────────────────────────────────
	firebaseClient, err := auth.NewFirebaseClient(
		context.Background(),
		cfg.FirebaseProjectID,
		cfg.FirebaseServiceAccountJSON,
		cfg.IsDevelopment,
	)
	if err != nil {
		slog.Error("Firebase init failed", "err", err)
		os.Exit(1)
	}

	// ── AI Clients ──────────────────────────────────────────────────────────
	embedder := ai.NewEmbedderClient(cfg.EmbeddingServiceURL)
	qdrant := ai.NewQdrantClient(cfg.QdrantURL, cfg.QdrantCollection)
	sarvam := ai.NewSarvamClient(cfg.SarvamAPIKey)
	ragPipeline := ai.NewRAGPipeline(embedder, qdrant, sarvam, redisClient)

	// ── Cloudflare R2 ───────────────────────────────────────────────────────
	r2Client, err := storage.NewR2Client(
		context.Background(),
		cfg.R2AccountID, cfg.R2AccessKey, cfg.R2SecretKey,
		cfg.R2Bucket, cfg.R2Endpoint,
	)
	if err != nil {
		slog.Warn("R2 init failed — audio upload disabled", "err", err)
		r2Client = nil
	}

	// ── WebSocket Hub ───────────────────────────────────────────────────────
	wsHub := ws.NewHub()

	// ── Asynq Voice Worker ─────────────────────────────────────────────────
	voiceHandler := jobs.NewVoiceHandler(sarvam, r2Client, wsHub, pool)
	go func() {
		if err := jobs.StartWorker(cfg.RedisURL, voiceHandler); err != nil {
			slog.Warn("Asynq worker stopped", "err", err)
		}
	}()

	app := fiber.New(fiber.Config{
		AppName:      "Dharma AI Backend",
		ReadTimeout:  30 * time.Second,
		WriteTimeout: 60 * time.Second,
		IdleTimeout:  120 * time.Second,
		ErrorHandler: func(c *fiber.Ctx, err error) error {
			// Handle 404s cleanly (not as 500)
			if e, ok := err.(*fiber.Error); ok {
				return c.Status(e.Code).JSON(fiber.Map{"error": e.Message})
			}
			slog.Error("Unhandled error", "path", c.Path(), "err", err)
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
				"error": "an internal error occurred",
			})
		},
	})

	// Global middleware
	app.Use(recover.New())
	app.Use(flogger.New(flogger.Config{
		Format: "[${time}] ${status} ${method} ${path} ${latency}\n",
	}))
	app.Use(fcompress.New())
	app.Use(cors.New(cors.Config{
		AllowOrigins: "*",
		AllowHeaders: "Origin, Content-Type, Accept, Authorization",
	}))
	app.Use(middleware.RateLimitMiddleware(60)) // 60 req/min per IP

	// ── Routes ──────────────────────────────────────────────────────────────

	// Public
	app.Get("/health", handlers.Health)
	app.Get("/metrics", adaptor.HTTPHandler(promhttp.Handler()))

	// Auth
	authHandler := handlers.NewAuthHandler(firebaseClient, pool)
	authGroup := app.Group("/auth")
	authGroup.Post("/verify", authHandler.Verify)
	authGroup.Post("/language",
		middleware.AuthMiddleware(firebaseClient),
		authHandler.UpdateLanguage,
	)

	// WebSocket
	wsHandler := ws.NewHandler(wsHub, ragPipeline, pool, redisClient, r2Client)
	app.Get("/ws/chat",
		middleware.AuthMiddleware(firebaseClient),
		ws.Upgrade,
		gws.New(wsHandler.Connect),
	)

	// Protected chat API
	chatHandler := handlers.NewChatHandler(ragPipeline, sarvam, pool, redisClient, r2Client)
	apiGroup := app.Group("/api", middleware.AuthMiddleware(firebaseClient))
	apiGroup.Post("/chat/message",
		middleware.ModerationMiddleware,
		chatHandler.Message,
	)
	apiGroup.Post("/chat/voice",
		middleware.ModerationMiddleware,
		chatHandler.Voice,
	)
	apiGroup.Get("/sessions", chatHandler.Sessions)

	// Dev-only endpoints
	if cfg.IsDevelopment {
		dev := app.Group("/dev")
		dev.Get("/ping", func(c *fiber.Ctx) error {
			return c.JSON(fiber.Map{"message": "pong", "env": cfg.AppEnv})
		})
		// Unauthenticated chat for testing (dev only)
		dev.Post("/chat",
			middleware.ModerationMiddleware,
			func(c *fiber.Ctx) error {
				// Inject a fake firebase_uid for dev testing
				c.Locals("firebase_uid", "dev-test-uid")
				return chatHandler.Message(c)
			},
		)
	}

	// 404 catch-all — must be last
	app.Use(func(c *fiber.Ctx) error {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "route not found",
		})
	})

	// ── Graceful Shutdown ───────────────────────────────────────────────────
	shutdownCh := make(chan os.Signal, 1)
	signal.Notify(shutdownCh, syscall.SIGTERM, syscall.SIGINT)

	go func() {
		addr := ":" + cfg.Port
		slog.Info("Dharma AI backend starting", "addr", addr)
		if err := app.Listen(addr); err != nil {
			slog.Error("Server error", "err", err)
		}
	}()

	<-shutdownCh
	slog.Info("Shutdown signal received — draining requests...")

	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer shutdownCancel()

	if err := app.ShutdownWithContext(shutdownCtx); err != nil {
		slog.Error("Graceful shutdown failed", "err", err)
	}

	if pool != nil {
		pool.Close()
	}
	if redisClient != nil {
		_ = redisClient.Close()
	}

	slog.Info("Server stopped cleanly")
}
