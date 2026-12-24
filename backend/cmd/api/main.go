// Command api sirve la API REST. Composition root: cablea las implementaciones concretas.
package main

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/cassa10/kaizen-gaucho/backend/internal/adapters/crypto"
	adapterhttp "github.com/cassa10/kaizen-gaucho/backend/internal/adapters/http"
	"github.com/cassa10/kaizen-gaucho/backend/internal/adapters/postgres"
	"github.com/cassa10/kaizen-gaucho/backend/internal/app/area"
	"github.com/cassa10/kaizen-gaucho/backend/internal/app/dailyplan"
	"github.com/cassa10/kaizen-gaucho/backend/internal/app/goal"
	"github.com/cassa10/kaizen-gaucho/backend/internal/app/habit"
	"github.com/cassa10/kaizen-gaucho/backend/internal/app/identidad"
	"github.com/cassa10/kaizen-gaucho/backend/internal/app/inbox"
	"github.com/cassa10/kaizen-gaucho/backend/internal/app/kanban"
	"github.com/cassa10/kaizen-gaucho/backend/internal/app/monthlyreview"
	"github.com/cassa10/kaizen-gaucho/backend/internal/app/reading"
	"github.com/cassa10/kaizen-gaucho/backend/internal/app/resource"
	"github.com/cassa10/kaizen-gaucho/backend/internal/app/settings"
	"github.com/cassa10/kaizen-gaucho/backend/internal/app/vision"
	"github.com/cassa10/kaizen-gaucho/backend/internal/app/weeklyreview"
	"github.com/cassa10/kaizen-gaucho/backend/internal/platform/clock"
	"github.com/cassa10/kaizen-gaucho/backend/internal/platform/config"
	"github.com/cassa10/kaizen-gaucho/backend/internal/platform/ids"
	"github.com/cassa10/kaizen-gaucho/backend/internal/platform/log"
)

const shutdownTimeout = 10 * time.Second

func main() {
	// api no tiene subcomandos ni flags: un argumento suele ser un error de uso (p. ej. docker compose run api /app/kaizen).
	if len(os.Args) > 1 {
		fmt.Fprintln(os.Stderr, "api: no acepta argumentos")
		os.Exit(2)
	}
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "api:", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load(os.LookupEnv)
	if err != nil {
		return err
	}
	logger := log.New(os.Stdout, cfg.LogLevel)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	pool, err := postgres.NewPool(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()

	clk := clock.System{}
	tokens := crypto.NewTokenIssuer([]byte(cfg.JWTSigningKey))
	identity, err := identidad.NewService(
		postgres.NewUserRepository(pool),
		postgres.NewRefreshTokenRepository(pool),
		crypto.PasswordHasher{},
		tokens,
		crypto.NewTokenHMAC([]byte(cfg.TokenHMACKey)),
		crypto.RandomToken{},
		ids.Generator{},
		clk,
	)
	if err != nil {
		return err
	}

	inboxSvc := inbox.NewService(postgres.NewInboxRepository(pool, ids.Generator{}), ids.Generator{}, clk)
	kanbanSvc := kanban.NewService(postgres.NewKanbanRepository(pool, ids.Generator{}), ids.Generator{}, clk)
	dailyPlanSvc := dailyplan.NewService(postgres.NewDailyPlanRepository(pool, ids.Generator{}), ids.Generator{}, clk)
	settingsSvc := settings.NewService(postgres.NewSettingsRepository(pool), clk)
	weeklyReviewSvc := weeklyreview.NewService(postgres.NewWeeklyReviewRepository(pool, ids.Generator{}), ids.Generator{}, clk)

	srv := &http.Server{
		Addr: cfg.HTTPAddr,
		Handler: adapterhttp.NewRouter(adapterhttp.RouterDeps{
			Logger:         logger,
			Ready:          postgres.NewReadiness(pool),
			Creations:      postgres.Creations{Pool: pool},
			Version:        config.Version,
			Auth:           adapterhttp.AuthDeps{Identity: identity, Tokens: tokens, Clock: clk},
			Inbox:          inboxSvc,
			Kanban:         kanbanSvc,
			DailyPlans:     dailyPlanSvc,
			Settings:       settingsSvc,
			Areas:          area.NewService(postgres.NewAreaRepository(pool)),
			Resources:      resource.NewService(postgres.NewResourceRepository(pool)),
			Readings:       reading.NewService(postgres.NewReadingRepository(pool)),
			Habits:         habit.NewService(postgres.NewHabitRepository(pool), clk),
			Goals:          goal.NewService(postgres.NewGoalRepository(pool)),
			Visions:        vision.NewService(postgres.NewVisionRepository(pool), clk),
			WeeklyReviews:  weeklyReviewSvc,
			MonthlyReviews: monthlyreview.NewService(postgres.NewMonthlyReviewRepository(pool), clk),
		}),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	errCh := make(chan error, 1)
	go func() { errCh <- srv.ListenAndServe() }()
	logger.Info("api listening")

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
	}

	logger.Info("api shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	return srv.Shutdown(shutdownCtx)
}
