package main

import (
	"backend/internal/config"
	"backend/internal/middlewares"
	"backend/internal/middlewares/uuid"
	"backend/internal/notifications"
	"backend/internal/service"
	"backend/internal/store"
	"backend/pkg/graceful"
	"backend/pkg/http"
	"context"
	"database/sql"
	"os"
	"time"

	_ "backend/docs"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"github.com/rs/zerolog/log"
	swaggerfiles "github.com/swaggo/files"
	ginSwagger "github.com/swaggo/gin-swagger"
)

//	@title			Wishlists backend API
//	@version		1.0
//	@description	Backend service for wishlists app

//	@host		localhost:8080

//	@securityDefinitions.apikey	ApiKeyAuth
//	@in			header
//	@name		Authorization

func main() {
	cfg, err := config.LoadConfig()
	if err != nil {
		log.Fatal().Err(err).Msg("error loading config")
	}

	ctx := context.Background()
	dsn := os.Getenv("PG_DSN")

	dbCfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		log.Fatal().Err(err).Msg("error parsing database dsn")
	}
	dbCfg.MinIdleConns = 1

	pool, err := pgxpool.NewWithConfig(ctx, dbCfg)
	if err != nil {
		log.Fatal().Err(err).Msg("error connecting to database")
	}

	if err := upMigrations(pool); err != nil {
		log.Fatal().Err(err).Msg("error upgrading migrations")
	}

	storeObj := store.New(pool)

	var friendNotifier *notifications.FriendRequestNotifier
	if cfg.Bot.FriendRequestNotifications {
		friendNotifier = notifications.NewFriendRequestNotifier(cfg.Bot.Token, notifications.TelegramBotAPIURL)
	}
	serviceObj := service.NewService(storeObj, friendNotifier)

	prometheus := middlewares.NewPrometheus()

	corsMiddleware := cors.New(cors.Config{
		AllowMethods:     []string{"GET", "POST", "PUT", "PATCH", "DELETE", "HEAD", "OPTIONS"},
		AllowHeaders:     []string{"Origin", "Content-Length", "Content-Type", "Authorization"},
		AllowCredentials: false,
		MaxAge:           12 * time.Hour,
		AllowAllOrigins:  true,
	})

	gin.SetMode(gin.ReleaseMode)
	router := gin.New()
	prometheus.RegisterGinPrometheusHandler(router)
	router.Use(uuid.Generator, middlewares.Logger, prometheus.Middleware, corsMiddleware, gin.Recovery())

	router.Use() // All origins allowed by default

	if cfg.Stage == config.DEV {
		router.GET("/api/swagger/*any", ginSwagger.WrapHandler(swaggerfiles.Handler))
	}

	authGroup := router.Group("", middlewares.NewTgAuthMiddleware(cfg.Bot.Token, storeObj, cfg.Stage))

	//if cfg.Stage == config.DEV {
	//	authGroup.Use(middlewares.ErrorGenerator)
	//}

	serviceObj.RegisterHandlers(authGroup)

	httpServer := http.NewServer(cfg.HttpServer, router)

	runner := graceful.DefaultConfig().GetRunner()
	err = runner.Run(httpServer)
	if err != nil {
		log.Fatal().Err(err).Msg("error running app")
	}
}

func upMigrations(pool *pgxpool.Pool) error {
	db := stdlib.OpenDBFromPool(pool)

	defer func(db *sql.DB) {
		err := db.Close()
		if err != nil {
			log.Error().Err(err).Msg("error closing db")
		}
	}(db)

	if err := goose.SetDialect("postgres"); err != nil {
		return err
	}

	if err := goose.Up(db, "migrations"); err != nil {
		return err
	}

	return nil
}
