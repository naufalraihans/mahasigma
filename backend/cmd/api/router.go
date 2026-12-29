package main

import (
	"log/slog"
	"net/http"
	"path/filepath"

	"mahasigma/backend/internal/handler"
	"mahasigma/backend/internal/middleware"

	"github.com/alexedwards/scs/v2"
)

// routerDeps collects every resource the router needs. Adding a feature
// extends this struct and buildRouter instead of adding positional parameters
// to wrapper helpers.
type routerDeps struct {
	logger              *slog.Logger
	pinger              handler.Pinger
	allowedOrigins      []string
	authHandlers        []*handler.AuthHandler
	profileHandler      *handler.ProfileHandler
	sessions            *scs.SessionManager
	adminUsersHandler   *handler.AdminUsersHandler
	lessonsHandler      *handler.LessonsHandler
	universitiesHandler *handler.UniversitiesHandler
	blogReviewsHandler  *handler.BlogReviewsHandler
	packagesHandler     *handler.PackagesHandler
	uploadDir           string
	tryoutEngineHandler *handler.TryoutEngineHandler
	paymentsHandler     *handler.PaymentsHandler
	pdfToolsHandler     *handler.PDFToolsHandler
}

// The newRouterWith* helpers below are thin test conveniences over buildRouter.

func newRouter(logger *slog.Logger, pinger handler.Pinger, allowedOrigins []string, authHandlers ...*handler.AuthHandler) http.Handler {
	return buildRouter(routerDeps{logger: logger, pinger: pinger, allowedOrigins: allowedOrigins, authHandlers: authHandlers})
}

func newRouterWithProfile(logger *slog.Logger, pinger handler.Pinger, allowedOrigins []string, authHandler *handler.AuthHandler, profileHandler *handler.ProfileHandler, sessions *scs.SessionManager, adminUsersHandler *handler.AdminUsersHandler, lessonsHandlers ...*handler.LessonsHandler) http.Handler {
	var lessonsHandler *handler.LessonsHandler
	if len(lessonsHandlers) > 0 {
		lessonsHandler = lessonsHandlers[0]
	}
	return buildRouter(routerDeps{
		logger: logger, pinger: pinger, allowedOrigins: allowedOrigins,
		authHandlers: []*handler.AuthHandler{authHandler}, profileHandler: profileHandler, sessions: sessions,
		adminUsersHandler: adminUsersHandler, lessonsHandler: lessonsHandler,
	})
}

func newRouterWithUniversities(logger *slog.Logger, pinger handler.Pinger, allowedOrigins []string, authHandler *handler.AuthHandler, profileHandler *handler.ProfileHandler, sessions *scs.SessionManager, adminUsersHandler *handler.AdminUsersHandler, lessonsHandler *handler.LessonsHandler, universitiesHandler *handler.UniversitiesHandler, blogReviewsHandlers ...*handler.BlogReviewsHandler) http.Handler {
	var blogReviewsHandler *handler.BlogReviewsHandler
	if len(blogReviewsHandlers) > 0 {
		blogReviewsHandler = blogReviewsHandlers[0]
	}
	return buildRouter(routerDeps{
		logger: logger, pinger: pinger, allowedOrigins: allowedOrigins,
		authHandlers: []*handler.AuthHandler{authHandler}, profileHandler: profileHandler, sessions: sessions,
		adminUsersHandler: adminUsersHandler, lessonsHandler: lessonsHandler, universitiesHandler: universitiesHandler,
		blogReviewsHandler: blogReviewsHandler,
	})
}

func newRouterWithPackages(logger *slog.Logger, pinger handler.Pinger, allowedOrigins []string, authHandler *handler.AuthHandler, profileHandler *handler.ProfileHandler, sessions *scs.SessionManager, adminUsersHandler *handler.AdminUsersHandler, lessonsHandler *handler.LessonsHandler, universitiesHandler *handler.UniversitiesHandler, blogReviewsHandler *handler.BlogReviewsHandler, packagesHandler *handler.PackagesHandler, uploadDir string) http.Handler {
	return buildRouter(routerDeps{
		logger: logger, pinger: pinger, allowedOrigins: allowedOrigins,
		authHandlers: []*handler.AuthHandler{authHandler}, profileHandler: profileHandler, sessions: sessions,
		adminUsersHandler: adminUsersHandler, lessonsHandler: lessonsHandler, universitiesHandler: universitiesHandler,
		blogReviewsHandler: blogReviewsHandler, packagesHandler: packagesHandler, uploadDir: uploadDir,
	})
}

func newRouterWithTryoutEngine(logger *slog.Logger, pinger handler.Pinger, allowedOrigins []string, authHandler *handler.AuthHandler, profileHandler *handler.ProfileHandler, sessions *scs.SessionManager, adminUsersHandler *handler.AdminUsersHandler, lessonsHandler *handler.LessonsHandler, universitiesHandler *handler.UniversitiesHandler, blogReviewsHandler *handler.BlogReviewsHandler, packagesHandler *handler.PackagesHandler, uploadDir string, tryoutEngineHandler *handler.TryoutEngineHandler) http.Handler {
	return buildRouter(routerDeps{
		logger: logger, pinger: pinger, allowedOrigins: allowedOrigins,
		authHandlers: []*handler.AuthHandler{authHandler}, profileHandler: profileHandler, sessions: sessions,
		adminUsersHandler: adminUsersHandler, lessonsHandler: lessonsHandler, universitiesHandler: universitiesHandler,
		blogReviewsHandler: blogReviewsHandler, packagesHandler: packagesHandler, uploadDir: uploadDir,
		tryoutEngineHandler: tryoutEngineHandler,
	})
}

func newRouterWithPayments(logger *slog.Logger, pinger handler.Pinger, allowedOrigins []string, authHandler *handler.AuthHandler, profileHandler *handler.ProfileHandler, sessions *scs.SessionManager, adminUsersHandler *handler.AdminUsersHandler, lessonsHandler *handler.LessonsHandler, universitiesHandler *handler.UniversitiesHandler, blogReviewsHandler *handler.BlogReviewsHandler, packagesHandler *handler.PackagesHandler, uploadDir string, tryoutEngineHandler *handler.TryoutEngineHandler, paymentsHandler *handler.PaymentsHandler) http.Handler {
	return buildRouter(routerDeps{
		logger: logger, pinger: pinger, allowedOrigins: allowedOrigins,
		authHandlers: []*handler.AuthHandler{authHandler}, profileHandler: profileHandler, sessions: sessions,
		adminUsersHandler: adminUsersHandler, lessonsHandler: lessonsHandler, universitiesHandler: universitiesHandler,
		blogReviewsHandler: blogReviewsHandler, packagesHandler: packagesHandler, uploadDir: uploadDir,
		tryoutEngineHandler: tryoutEngineHandler, paymentsHandler: paymentsHandler,
	})
}

func buildRouter(deps routerDeps) http.Handler {
	logger := deps.logger
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", handler.Healthz(deps.pinger, logger))
	if deps.paymentsHandler != nil {
		mux.HandleFunc("POST /webhooks/doku", deps.paymentsHandler.ServeDokuWebhook)
	}
	if deps.lessonsHandler != nil {
		handler.RegisterPublicLessonRoutes(mux, deps.lessonsHandler)
	}
	if deps.universitiesHandler != nil {
		handler.RegisterPublicUniversityRoutes(mux, deps.universitiesHandler)
	}
	if deps.blogReviewsHandler != nil {
		handler.RegisterPublicBlogReviewRoutes(mux, deps.blogReviewsHandler)
	}
	var packageRoutes http.Handler
	if deps.packagesHandler != nil {
		packageRoutes = handler.NewPackageRoutes(deps.packagesHandler)
		handler.RegisterPublicPackageRoutes(mux, packageRoutes)
		staticFiles := http.StripPrefix("/uploads/", http.FileServer(http.Dir(filepath.Clean(deps.uploadDir))))
		mux.Handle("GET /uploads/", staticFiles)
	}
	for _, authHandler := range deps.authHandlers {
		authHandler.RegisterRoutes(mux)
	}
	if deps.profileHandler != nil && len(deps.authHandlers) > 0 {
		registerProtectedRoutes(mux, deps, packageRoutes)
	}
	mux.HandleFunc("/", func(w http.ResponseWriter, _ *http.Request) {
		if err := handler.WriteError(w, http.StatusNotFound, "NOT_FOUND", "Resource tidak ditemukan"); err != nil {
			logger.Error("write not found response", "error", err)
		}
	})
	return middleware.Chain(mux, logger, deps.allowedOrigins)
}

func registerProtectedRoutes(mux *http.ServeMux, deps routerDeps, packageRoutes http.Handler) {
	authHandler := deps.authHandlers[0]
	sessions := deps.sessions

	userMux := http.NewServeMux()
	handler.RegisterProfileRoutes(userMux, authHandler, deps.profileHandler, deps.tryoutEngineHandler, deps.paymentsHandler)
	userMux.HandleFunc("/", func(w http.ResponseWriter, _ *http.Request) {
		_ = handler.WriteError(w, http.StatusNotFound, "NOT_FOUND", "Resource tidak ditemukan")
	})
	userRoutes := sessions.LoadAndSave(middleware.RequireAuth(sessions, authHandler, middleware.RequireVerified(handler.StrictPaymentsRequestBodies(handler.StrictTryoutEngineRequestBodies(userMux)))))
	mux.Handle("/v1/user", userRoutes)
	mux.Handle("/v1/user/", userRoutes)

	adminMux := http.NewServeMux()
	if deps.adminUsersHandler != nil {
		handler.RegisterAdminUserRoutes(adminMux, authHandler, deps.profileHandler, deps.adminUsersHandler)
	}
	if deps.lessonsHandler != nil {
		handler.RegisterAdminLessonRoutes(adminMux, deps.lessonsHandler)
	}
	if deps.universitiesHandler != nil {
		handler.RegisterAdminUniversityRoutes(adminMux, deps.universitiesHandler)
	}
	if deps.blogReviewsHandler != nil {
		handler.RegisterAdminBlogReviewRoutes(adminMux, deps.blogReviewsHandler)
	}
	if packageRoutes != nil {
		handler.RegisterAdminPackageRoutes(adminMux, packageRoutes)
	}
	if deps.tryoutEngineHandler != nil {
		handler.RegisterTryoutEngineRoutes(adminMux, deps.tryoutEngineHandler)
	}
	if deps.paymentsHandler != nil {
		handler.RegisterPaymentsRoutes(adminMux, deps.paymentsHandler)
	}
	if deps.pdfToolsHandler != nil {
		handler.RegisterAdminPDFToolsRoutes(adminMux, deps.pdfToolsHandler)
	}
	adminMux.HandleFunc("/", func(w http.ResponseWriter, _ *http.Request) {
		_ = handler.WriteError(w, http.StatusNotFound, "NOT_FOUND", "Resource tidak ditemukan")
	})
	adminRoutes := sessions.LoadAndSave(middleware.RequireAuth(sessions, authHandler, middleware.RequireAdmin(adminMux)))
	mux.Handle("/v1/admin", adminRoutes)
	mux.Handle("/v1/admin/", adminRoutes)
}
