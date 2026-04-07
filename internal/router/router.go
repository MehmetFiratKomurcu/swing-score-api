package router

import (
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	chimiddleware "github.com/go-chi/chi/v5/middleware"
	"github.com/rs/zerolog"
	"github.com/swingscore/swing-score-api/internal/config"
	"github.com/swingscore/swing-score-api/internal/handlers"
	"github.com/swingscore/swing-score-api/internal/middleware"
	"gorm.io/gorm"
)

func loggerMiddleware(log zerolog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()
			ww := chimiddleware.NewWrapResponseWriter(w, r.ProtoMajor)
			defer func() {
				log.Info().
					Str("method", r.Method).
					Str("path", r.URL.Path).
					Int("status", ww.Status()).
					Dur("duration", time.Since(start)).
					Msg("request")
			}()
			next.ServeHTTP(ww, r)
		})
	}
}

func New(db *gorm.DB, cfg *config.Config, log zerolog.Logger) http.Handler {
	r := chi.NewRouter()

	r.Use(middleware.CORS(cfg.CORSOrigins))
	r.Use(chimiddleware.RealIP)
	r.Use(chimiddleware.RequestID)
	r.Use(middleware.RequestID)
	r.Use(loggerMiddleware(log))
	r.Use(chimiddleware.Recoverer)

	r.Get("/healthz", handlers.Healthz)
	r.Get("/readyz", handlers.Readyz(db))

	authHandler := &handlers.AuthHandler{DB: db, Config: cfg, Log: log}

	eventsHandler := &handlers.EventsHandler{DB: db}
	eventJudgesHandler := &handlers.EventJudgesHandler{DB: db}
	competitionsHandler := &handlers.CompetitionsHandler{DB: db}
	competitorsHandler := &handlers.CompetitorsHandler{DB: db}
	judgesHandler := &handlers.JudgesHandler{DB: db}
	prelimHandler := &handlers.PrelimHandler{DB: db}
	finalHandler := &handlers.FinalHandler{DB: db}

	r.Route("/api", func(r chi.Router) {
		r.Post("/auth/login", authHandler.Login)
		r.Post("/auth/forgot-password", authHandler.ForgotPassword)
		r.Post("/auth/reset-password", authHandler.ResetPassword)

		r.Group(func(r chi.Router) {
			r.Use(middleware.JWTAuth(cfg.JWTSecret))

			r.Get("/events", eventsHandler.List)
			r.Post("/events", eventsHandler.Create)
			r.Get("/events/{id}", eventsHandler.GetByID)
			r.Patch("/events/{id}", eventsHandler.Update)
			r.Put("/events/{id}", eventsHandler.Update)
			r.Get("/events/{eventId}/judges", eventJudgesHandler.List)
			r.Post("/events/{eventId}/judges", eventJudgesHandler.Create)
			r.Get("/events/{eventId}/judges/import/template", eventJudgesHandler.DownloadJudgesImportTemplate)
			r.Post("/events/{eventId}/judges/import", eventJudgesHandler.ImportJudges)
			r.Patch("/events/{eventId}/judges/{judgeId}", eventJudgesHandler.Update)
			r.Delete("/events/{eventId}/judges/{judgeId}", eventJudgesHandler.Delete)
			r.Get("/events/{eventId}/competitions", competitionsHandler.ListByEvent)
			r.Post("/events/{eventId}/competitions", competitionsHandler.Create)
			r.Get("/competitions/{id}", competitionsHandler.GetByID)
			r.Delete("/competitions/{id}", competitionsHandler.Delete)

			r.Get("/competitions/{competitionId}/competitors", competitorsHandler.List)
			r.Post("/competitions/{competitionId}/competitors", competitorsHandler.Create)
			r.Get("/competitions/{competitionId}/competitors/import/template", competitorsHandler.DownloadImportTemplate)
			r.Post("/competitions/{competitionId}/competitors/import", competitorsHandler.ImportCompetitors)
			r.Patch("/competitions/{competitionId}/competitors/{id}", competitorsHandler.Update)
			r.Delete("/competitions/{competitionId}/competitors/{id}", competitorsHandler.Delete)

			r.Route("/competitions/{competitionId}/judges", func(r chi.Router) {
				r.Get("/", judgesHandler.ListForCompetition)
				r.Post("/", judgesHandler.Assign)
				r.Patch("/{judgeId}", judgesHandler.Update)
				r.Delete("/{judgeId}", judgesHandler.Unassign)
			})

			r.Get("/competitions/{competitionId}/prelim", prelimHandler.Get)
			r.Put("/competitions/{competitionId}/prelim/config", prelimHandler.PutConfig)
			r.Post("/competitions/{competitionId}/prelim/heats/generate", prelimHandler.GenerateHeats)
			r.Post("/competitions/{competitionId}/prelim/heats/re-randomize", prelimHandler.ReRandomize)
			r.Put("/competitions/{competitionId}/prelim/heat-slots", prelimHandler.PutHeatSlots)
			r.Put("/competitions/{competitionId}/prelim/scores", prelimHandler.PutScores)
			r.Get("/competitions/{competitionId}/prelim/results", prelimHandler.GetResults)
			r.Post("/competitions/{competitionId}/prelim/advance", prelimHandler.Advance)

			r.Get("/competitions/{competitionId}/final", finalHandler.Get)
			r.Post("/competitions/{competitionId}/final/partnerships", finalHandler.PostPartnerships)
			r.Put("/competitions/{competitionId}/final/scores", finalHandler.PutScores)
			r.Get("/competitions/{competitionId}/final/results", finalHandler.GetResults)
			r.Get("/competitions/{competitionId}/final/export", finalHandler.Export)
		})
	})

	return r
}
