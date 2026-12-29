package handler

import (
	"errors"
	"net/http"

	api "mahasigma/backend/internal/dto/oapi"
)

type strictAPIHandlers struct {
	*AuthHandler
	*ProfileHandler
	*AdminUsersHandler
	*LessonsHandler
	*UniversitiesHandler
	*BlogReviewsHandler
	*PackagesHandler
	*TryoutEngineHandler
	*PaymentsHandler
	*PDFToolsHandler
}

var _ api.StrictServerInterface = strictAPIHandlers{}

func RegisterProfileRoutes(mux *http.ServeMux, authHandler *AuthHandler, profileHandler *ProfileHandler, tryoutEngineHandler *TryoutEngineHandler, paymentsHandlers ...*PaymentsHandler) {
	var paymentsHandler *PaymentsHandler
	if len(paymentsHandlers) > 0 {
		paymentsHandler = paymentsHandlers[0]
	}
	strict := api.NewStrictHandlerWithOptions(strictAPIHandlers{AuthHandler: authHandler, ProfileHandler: profileHandler, TryoutEngineHandler: tryoutEngineHandler, PaymentsHandler: paymentsHandler}, nil, strictServerOptions())
	api.HandlerWithOptions(strict, api.StdHTTPServerOptions{
		BaseRouter:       mux,
		ErrorHandlerFunc: lessonRequestValidationError,
	})
}

func RegisterPublicLessonRoutes(mux *http.ServeMux, lessonsHandler *LessonsHandler) {
	lessonMux := http.NewServeMux()
	strict := api.NewStrictHandlerWithOptions(strictAPIHandlers{LessonsHandler: lessonsHandler}, nil, strictServerOptions())
	api.HandlerWithOptions(strict, api.StdHTTPServerOptions{
		BaseRouter:       lessonMux,
		ErrorHandlerFunc: lessonRequestValidationError,
	})
	lessonMux.HandleFunc("/", func(w http.ResponseWriter, _ *http.Request) {
		_ = WriteError(w, http.StatusNotFound, "NOT_FOUND", "Resource tidak ditemukan")
	})
	lessonRoutes := StrictLessonRequestBodies(lessonMux)
	mux.Handle("/v1/lessons/categories", lessonRoutes)
	mux.Handle("/v1/lessons/", lessonRoutes)
}

func RegisterAdminLessonRoutes(mux *http.ServeMux, lessonsHandler *LessonsHandler) {
	lessonMux := http.NewServeMux()
	strict := api.NewStrictHandlerWithOptions(strictAPIHandlers{LessonsHandler: lessonsHandler}, nil, strictServerOptions())
	api.HandlerWithOptions(strict, api.StdHTTPServerOptions{
		BaseRouter:       lessonMux,
		ErrorHandlerFunc: lessonRequestValidationError,
	})
	lessonMux.HandleFunc("/", func(w http.ResponseWriter, _ *http.Request) {
		_ = WriteError(w, http.StatusNotFound, "NOT_FOUND", "Resource tidak ditemukan")
	})
	lessonRoutes := StrictLessonRequestBodies(lessonMux)
	for _, prefix := range []string{
		"/v1/admin/subtests",
		"/v1/admin/lesson-categories",
		"/v1/admin/chapters",
	} {
		mux.Handle(prefix, lessonRoutes)
		mux.Handle(prefix+"/", lessonRoutes)
	}
}

func RegisterPublicUniversityRoutes(mux *http.ServeMux, universitiesHandler *UniversitiesHandler) {
	universityMux := http.NewServeMux()
	strict := api.NewStrictHandlerWithOptions(strictAPIHandlers{UniversitiesHandler: universitiesHandler}, nil, strictServerOptions())
	api.HandlerWithOptions(strict, api.StdHTTPServerOptions{
		BaseRouter:       universityMux,
		ErrorHandlerFunc: lessonRequestValidationError,
	})
	universityMux.HandleFunc("/", func(w http.ResponseWriter, _ *http.Request) {
		_ = WriteError(w, http.StatusNotFound, "NOT_FOUND", "Resource tidak ditemukan")
	})
	mux.Handle("/v1/kampus", universityMux)
	mux.Handle("/v1/kampus/", universityMux)
}

func RegisterAdminUniversityRoutes(mux *http.ServeMux, universitiesHandler *UniversitiesHandler) {
	universityMux := http.NewServeMux()
	strict := api.NewStrictHandlerWithOptions(strictAPIHandlers{UniversitiesHandler: universitiesHandler}, nil, strictServerOptions())
	api.HandlerWithOptions(strict, api.StdHTTPServerOptions{
		BaseRouter:       universityMux,
		ErrorHandlerFunc: lessonRequestValidationError,
	})
	universityMux.HandleFunc("/", func(w http.ResponseWriter, _ *http.Request) {
		_ = WriteError(w, http.StatusNotFound, "NOT_FOUND", "Resource tidak ditemukan")
	})
	universityRoutes := StrictUniversityRequestBodies(universityMux)
	for _, prefix := range []string{"/v1/admin/universities", "/v1/admin/majors"} {
		mux.Handle(prefix, universityRoutes)
		mux.Handle(prefix+"/", universityRoutes)
	}
}

func RegisterPublicBlogReviewRoutes(mux *http.ServeMux, blogReviewsHandler *BlogReviewsHandler) {
	resourceMux := http.NewServeMux()
	strict := api.NewStrictHandlerWithOptions(strictAPIHandlers{BlogReviewsHandler: blogReviewsHandler}, nil, strictServerOptions())
	api.HandlerWithOptions(strict, api.StdHTTPServerOptions{
		BaseRouter:       resourceMux,
		ErrorHandlerFunc: lessonRequestValidationError,
	})
	resourceMux.HandleFunc("/", func(w http.ResponseWriter, _ *http.Request) {
		_ = WriteError(w, http.StatusNotFound, "NOT_FOUND", "Resource tidak ditemukan")
	})
	resourceRoutes := StrictBlogReviewRequestBodies(resourceMux)
	for _, prefix := range []string{"/v1/blog", "/v1/reviews"} {
		mux.Handle(prefix, resourceRoutes)
		mux.Handle(prefix+"/", resourceRoutes)
	}
}

func RegisterAdminBlogReviewRoutes(mux *http.ServeMux, blogReviewsHandler *BlogReviewsHandler) {
	resourceMux := http.NewServeMux()
	strict := api.NewStrictHandlerWithOptions(strictAPIHandlers{BlogReviewsHandler: blogReviewsHandler}, nil, strictServerOptions())
	api.HandlerWithOptions(strict, api.StdHTTPServerOptions{
		BaseRouter:       resourceMux,
		ErrorHandlerFunc: lessonRequestValidationError,
	})
	resourceMux.HandleFunc("/", func(w http.ResponseWriter, _ *http.Request) {
		_ = WriteError(w, http.StatusNotFound, "NOT_FOUND", "Resource tidak ditemukan")
	})
	resourceRoutes := StrictBlogReviewRequestBodies(resourceMux)
	for _, prefix := range []string{"/v1/admin/posts", "/v1/admin/reviews"} {
		mux.Handle(prefix, resourceRoutes)
		mux.Handle(prefix+"/", resourceRoutes)
	}
}

func NewPackageRoutes(packagesHandler *PackagesHandler) http.Handler {
	packageMux := http.NewServeMux()
	strict := api.NewStrictHandlerWithOptions(strictAPIHandlers{PackagesHandler: packagesHandler}, nil, strictServerOptions())
	api.HandlerWithOptions(strict, api.StdHTTPServerOptions{
		BaseRouter:       packageMux,
		ErrorHandlerFunc: lessonRequestValidationError,
	})
	packageMux.HandleFunc("/", func(w http.ResponseWriter, _ *http.Request) {
		_ = WriteError(w, http.StatusNotFound, "NOT_FOUND", "Resource tidak ditemukan")
	})
	return StrictPackageRequestBodies(packageMux)
}

func RegisterPublicPackageRoutes(mux *http.ServeMux, packageRoutes http.Handler) {
	mux.Handle("/v1/shop/packages", packageRoutes)
	mux.Handle("/v1/shop/packages/", packageRoutes)
}

func RegisterAdminPackageRoutes(mux *http.ServeMux, packageRoutes http.Handler) {
	for _, prefix := range []string{"/v1/admin/packages", "/v1/admin/uploads"} {
		mux.Handle(prefix, packageRoutes)
		mux.Handle(prefix+"/", packageRoutes)
	}
}

// RegisterTryoutEngineRoutes builds a strict handler with only the tryout
// engine implementation supplied. The outer auth middleware is intentionally
// kept in main.go so all tryout engine user routes require a verified session
// and all tryout engine admin routes require an admin session.
func RegisterTryoutEngineRoutes(mux *http.ServeMux, tryoutEngineHandler *TryoutEngineHandler) {
	tryoutEngineMux := http.NewServeMux()
	strict := api.NewStrictHandlerWithOptions(strictAPIHandlers{TryoutEngineHandler: tryoutEngineHandler}, nil, strictServerOptions())
	api.HandlerWithOptions(strict, api.StdHTTPServerOptions{
		BaseRouter:       tryoutEngineMux,
		ErrorHandlerFunc: lessonRequestValidationError,
	})
	tryoutEngineMux.HandleFunc("/", func(w http.ResponseWriter, _ *http.Request) {
		_ = WriteError(w, http.StatusNotFound, "NOT_FOUND", "Resource tidak ditemukan")
	})
	routes := StrictTryoutEngineRequestBodies(tryoutEngineMux)
	for _, prefix := range []string{
		"/v1/user/tryouts", "/v1/user/attempts",
		"/v1/admin/tryouts", "/v1/admin/questions",
	} {
		mux.Handle(prefix, routes)
		mux.Handle(prefix+"/", routes)
	}
}

func RegisterPaymentsRoutes(mux *http.ServeMux, paymentsHandler *PaymentsHandler) {
	paymentsMux := http.NewServeMux()
	strict := api.NewStrictHandlerWithOptions(strictAPIHandlers{PaymentsHandler: paymentsHandler}, nil, strictServerOptions())
	api.HandlerWithOptions(strict, api.StdHTTPServerOptions{
		BaseRouter:       paymentsMux,
		ErrorHandlerFunc: lessonRequestValidationError,
	})
	paymentsMux.HandleFunc("/", func(w http.ResponseWriter, _ *http.Request) {
		_ = WriteError(w, http.StatusNotFound, "NOT_FOUND", "Resource tidak ditemukan")
	})
	routes := StrictPaymentsRequestBodies(paymentsMux)
	for _, prefix := range []string{
		"/v1/admin/orders", "/v1/admin/entitlements", "/v1/admin/dashboard",
	} {
		mux.Handle(prefix, routes)
		mux.Handle(prefix+"/", routes)
	}
}

func lessonRequestValidationError(w http.ResponseWriter, _ *http.Request, err error) {
	field := "request"
	var invalidParam *api.InvalidParamFormatError
	if errors.As(err, &invalidParam) {
		field = invalidParam.ParamName
	}
	var requiredParam *api.RequiredParamError
	if errors.As(err, &requiredParam) {
		field = requiredParam.ParamName
	}
	writeAuthValidationError(w, field, "Parameter request tidak valid")
}
