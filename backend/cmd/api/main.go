package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"mahasigma/backend/internal/config"
	"mahasigma/backend/internal/database"
	"mahasigma/backend/internal/handler"
	"mahasigma/backend/internal/pdftools"
	"mahasigma/backend/internal/platform/googleoauth"
	"mahasigma/backend/internal/platform/mail"
	"mahasigma/backend/internal/platform/payment"
	"mahasigma/backend/internal/ratelimit"
	"mahasigma/backend/internal/repository"
	"mahasigma/backend/internal/session"
	"mahasigma/backend/internal/timezone"
	"mahasigma/backend/internal/upload"
	"mahasigma/backend/internal/usecase"
)

func main() {
	timezone.UseGMT7()
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	slog.SetDefault(logger)

	cfg, err := config.Load()
	if err != nil {
		slog.Error("load configuration", "error", err)
		os.Exit(1)
	}

	if len(os.Args) > 1 {
		if err := runCommand(cfg, os.Args[1:]); err != nil {
			slog.Error("command failed", "error", redactConnectionString(err.Error(), cfg.PoolConfig.ConnString()))
			os.Exit(1)
		}
		return
	}

	if err := runAPI(cfg, slog.Default()); err != nil {
		slog.Error("HTTP server stopped", "error", redactConnectionString(err.Error(), cfg.PoolConfig.ConnString()))
		os.Exit(1)
	}
}

func runAPI(cfg config.Config, logger *slog.Logger) error {
	pool, err := database.NewPool(context.Background(), cfg.PoolConfig)
	if err != nil {
		return err
	}
	defer pool.Close()
	sessions, stopSessions, err := session.NewManager(pool, cfg.SessionSecret, cfg.AppEnv == "production")
	if err != nil {
		return err
	}
	defer stopSessions()
	sessions.ErrorFunc = func(w http.ResponseWriter, _ *http.Request, _ error) {
		logger.Error("session middleware failed")
		_ = handler.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Terjadi kesalahan internal")
	}
	authRepository := repository.NewAuth(pool)
	googleOAuthClient := googleoauth.NewClient(cfg.GoogleClientID, cfg.GoogleClientSecret, cfg.GoogleRedirectURL, googleoauth.DefaultEndpoints(), nil)
	authUsecase := usecase.NewAuth(authRepository, mail.NewResend(cfg.ResendAPIKey, cfg.EmailFrom), cfg.PublicBaseURL, usecase.WithGoogleOAuth(googleOAuthClient))
	authHandler := handler.NewAuthHandler(authUsecase, sessions, ratelimit.New())
	profileUsecase := usecase.NewProfile(authRepository)
	profileHandler := handler.NewProfileHandler(profileUsecase, sessions)
	adminUsersUsecase := usecase.NewAdminUsers(pool, repository.NewAdminUsers(pool))
	adminUsersHandler := handler.NewAdminUsersHandler(adminUsersUsecase)
	lessonsUsecase := usecase.NewLessons(repository.NewLessons(pool))
	lessonsHandler := handler.NewLessonsHandler(lessonsUsecase)
	universitiesUsecase := usecase.NewUniversities(repository.NewUniversities(pool))
	universitiesHandler := handler.NewUniversitiesHandler(universitiesUsecase)
	blogReviewsUsecase := usecase.NewBlogReviews(repository.NewBlogReviews(pool))
	blogReviewsHandler := handler.NewBlogReviewsHandler(blogReviewsUsecase)
	packageUploadStore, err := upload.NewStore(cfg.UploadDir)
	if err != nil {
		return errors.New("configure upload directory")
	}
	packagesUsecase := usecase.NewPackages(repository.NewPackages(pool))
	packagesHandler := handler.NewPackagesHandler(packagesUsecase, packageUploadStore)
	tryoutEngineHandler := handler.NewTryoutEngineHandler(usecase.NewTryoutEngine(repository.NewTryoutEngine(pool), cfg.ScoreWeights))
	dokuGateway := payment.NewDOKU(cfg.DokuClientID, cfg.DokuSecretKey, cfg.DokuIsProduction)
	paymentsUsecase := usecase.NewPayments(repository.NewPayments(pool), dokuGateway, cfg.PublicBaseURL, cfg.OrderExpiryHours)
	paymentsHandler := handler.NewPaymentsHandler(paymentsUsecase)

	// Admin PDF tools are optional. When PDF_TOOLS_ENABLED=true with usable
	// infrastructure paths, the feature (including provider settings endpoints
	// and the worker) runs even before vision credentials are configured;
	// provider settings live in PostgreSQL (API key encrypted) with env fallback.
	// Disabled/broken-storage setups keep the API running and answer 503.
	pdfToolsHandler := handler.NewPDFToolsHandler(nil, nil, logger)
	var pdfWorker *pdftools.Worker
	if cfg.PDFToolsInfraReady() {
		pdfStore, storeErr := pdftools.NewStore(cfg.PDFToolsDataDir)
		if storeErr != nil {
			logger.Error("initialize PDF tools storage failed; feature unavailable", "error", storeErr)
		} else {
			pdfJobsRepo := repository.NewPDFJobs(pool)
			pdfSettingsRepo := repository.NewPDFToolSettings(pool)
			settingsService := pdftools.NewSettingsService(pdfSettingsRepo, cfg.SessionSecret, cfg.PDFToolsEnvProvider())
			pdfService := pdftools.NewService(pdfJobsRepo, pdfStore)
			pdfService.SetProviderResolver(settingsService)
			pdfWorker = pdftools.NewWorker(pdfJobsRepo, pdfStore, pdftools.WorkerOptions{
				Python:   cfg.PDFToolsPython,
				Script:   cfg.PDFToolsScript,
				Provider: settingsService.EffectiveProvider,
				Logger:   logger,
			})
			pdfService.SetNotifier(pdfWorker.Notify)
			pdfToolsHandler = handler.NewPDFToolsHandler(pdfService, settingsService, logger)
		}
	} else if cfg.PDFToolsEnabled {
		logger.Warn("PDF tools are enabled but infrastructure paths are incomplete; feature unavailable")
	}

	server := &http.Server{
		Addr: cfg.HTTPAddr,
		Handler: buildRouter(routerDeps{
			logger:              logger,
			pinger:              pool,
			allowedOrigins:      cfg.AllowedOrigins,
			authHandlers:        []*handler.AuthHandler{authHandler},
			profileHandler:      profileHandler,
			sessions:            sessions,
			adminUsersHandler:   adminUsersHandler,
			lessonsHandler:      lessonsHandler,
			universitiesHandler: universitiesHandler,
			blogReviewsHandler:  blogReviewsHandler,
			packagesHandler:     packagesHandler,
			uploadDir:           packageUploadStore.Directory(),
			tryoutEngineHandler: tryoutEngineHandler,
			paymentsHandler:     paymentsHandler,
			pdfToolsHandler:     pdfToolsHandler,
		}),
		ReadHeaderTimeout: 5 * time.Second,
	}

	workerCtx, cancelWorker := context.WithCancel(context.Background())
	defer cancelWorker()
	var workerDone chan struct{}
	if pdfWorker != nil {
		workerDone = make(chan struct{})
		go func() {
			defer close(workerDone)
			pdfWorker.Run(workerCtx)
		}()
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)

	shutdownDone := make(chan struct{})
	go func() {
		defer close(shutdownDone)
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdownCtx); err != nil {
			logger.Error("graceful shutdown failed", "error", err)
		}
	}()

	logger.Info("HTTP server listening", "addr", server.Addr, "app_env", cfg.AppEnv)
	listenErr := server.ListenAndServe()
	stop()
	<-shutdownDone
	// Stop the PDF worker only after HTTP handlers stopped accepting new jobs,
	// and wait for it before runAPI returns so the deferred pool.Close runs last.
	cancelWorker()
	if workerDone != nil {
		<-workerDone
	}
	if listenErr != nil && !errors.Is(listenErr, http.ErrServerClosed) {
		return listenErr
	}
	return nil
}
