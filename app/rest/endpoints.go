package rest

import (
	"net/http"
	"os"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"
	"github.com/sirupsen/logrus"

	"github.com/riyadennis/identity-server/internal/business/store"
	"github.com/riyadennis/identity-server/internal/foundation"
	customMiddleware "github.com/riyadennis/identity-server/internal/foundation/middleware"
)

const (
	// RegisterEndpoint is to create a new user.
	RegisterEndpoint = "/register"

	// DeleteEndpoint is to delete a user.
	DeleteEndpoint = "/delete/{userID}"

	// UpdateUserEndpoint is to update user data.
	UpdateUserEndpoint = "/update/{userID}"

	// LoginEndPoint creates a token for the  user of credentials are valid.
	LoginEndPoint = "/login"

	// logged-in user with a valid token can access.
	HomeEndPoint = "/home"

	// MeEndPoint returns the profile of the token's subject (mounted under /user).
	MeEndPoint = "/me"

	// LivenessEndPoint is for kubernetes to check when to restart the container.
	LivenessEndPoint = "/liveness"

	// ReadinessEndPoint is for kubernetes to check when the container is read to accept traffic.
	ReadinessEndPoint = "/readiness"
)

// defaultAllowedOrigins is used when ALLOWED_ORIGINS is not set. Only HTTPS
// origins are allowed by default; set ALLOWED_ORIGINS explicitly (e.g. an
// http://localhost origin) for local development over plain HTTP.
var defaultAllowedOrigins = []string{"https://*"}

// LoadRESTEndpoints adds REST endpoints to the router.
func LoadRESTEndpoints(tc *store.TokenConfig, logger *logrus.Logger, st store.Store, auth store.Authenticator) http.Handler {
	r := chi.NewRouter()
	r.Use(middleware.Logger)
	r.Use(middleware.Recoverer)
	r.Use(middleware.RequestID)
	// middleware.RealIP is intentionally omitted: it trusts client-supplied
	// X-Forwarded-For / X-Real-IP headers and is vulnerable to IP spoofing
	// (GHSA-3fxj-6jh8-hvhx). Resolve the real client IP at a trusted proxy
	// instead if needed.

	// Set a timeout value on the request context (ctx) that will signal
	// through ctx.Done() that the request has timed out and further
	// processing should be stopped.
	r.Use(middleware.Timeout(60 * time.Second))
	r.Use(middleware.SetHeader("Content-Type", "application/json"))
	r.Use(cors.Handler(cors.Options{
		// ALLOWED_ORIGINS (comma-separated) restricts the origins, otherwise any http(s) origin is allowed.
		AllowedOrigins: foundation.AllowedOrigins(os.Getenv(foundation.AllowedOriginsEnv), defaultAllowedOrigins),
		// AllowOriginFunc: func(r *http.Request, origin string) bool { return true },
		AllowedMethods:   []string{"GET", "POST", "PUT", "DELETE", "OPTIONS"},
		AllowedHeaders:   []string{"Accept", "Authorization", "Content-Type", "X-CSRF-Token"},
		ExposedHeaders:   []string{"Link"},
		AllowCredentials: true,
		MaxAge:           300, // Maximum value isn't ignored by any of the major browsers
	}))
	r.Get(LivenessEndPoint, Liveness)
	r.Get(ReadinessEndPoint, Ready(st))

	h := NewHandler(st, auth, tc, logger)
	r.Post(RegisterEndpoint, h.Register)
	r.Post(LoginEndPoint, h.Login)
	ac := customMiddleware.AuthConfig{
		TokenConfig: tc,
		Logger:      logger,
	}
	// register routes here
	r.Route("/user", func(r chi.Router) {
		r.Use(ac.Auth)
		r.Get(HomeEndPoint, Home)
		r.Get(MeEndPoint, h.Me)
	})
	r.Route("/admin", func(r chi.Router) {
		r.Use(ac.Auth)
		r.Use(customMiddleware.RequireRole(store.RoleAdmin))
		r.Delete(DeleteEndpoint, h.Delete)
		r.Put(UpdateUserEndpoint, h.UpdateUser)
	})

	return r
}
