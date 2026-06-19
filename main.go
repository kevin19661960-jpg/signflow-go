package main

import (
	"log"
	"net/http"
	"os"

	"docusign-clone/internal/db"
	"docusign-clone/internal/handlers"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
)

func main() {
	os.MkdirAll("data", 0755)
	os.MkdirAll("uploads", 0755)

	database, err := db.Open("./data/app.db")
	if err != nil {
		log.Fatalf("db open: %v", err)
	}

	authH := &handlers.AuthHandler{DB: database}
	envH := &handlers.EnvelopeHandler{DB: database}
	signH := &handlers.SignHandler{DB: database}
	pdfH := &handlers.PDFHandler{DB: database}

	r := chi.NewRouter()
	r.Use(middleware.Logger)
	r.Use(middleware.Recoverer)
	r.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Access-Control-Allow-Origin", "*")
			w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type")
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
			if r.Method == http.MethodOptions {
				w.WriteHeader(http.StatusNoContent)
				return
			}
			next.ServeHTTP(w, r)
		})
	})

	// Frontend pages
	r.Get("/", serveFile("frontend/index.html"))
	r.Get("/dashboard", serveFile("frontend/dashboard.html"))
	r.Get("/envelope/new", serveFile("frontend/send.html"))
	r.Get("/envelope/{id}", serveFile("frontend/envelope.html"))
	r.Get("/sign/{token}", serveFile("frontend/sign.html"))

	// Static files
	r.Handle("/static/*", http.StripPrefix("/static/", http.FileServer(http.Dir("static"))))

	// API routes
	r.Route("/api", func(r chi.Router) {
		r.Post("/auth/register", authH.Register)
		r.Post("/auth/login", authH.Login)
		r.With(handlers.AuthMiddleware).Get("/auth/me", authH.Me)

		r.Route("/envelopes", func(r chi.Router) {
			r.Use(handlers.AuthMiddleware)
			r.Get("/", envH.List)
			r.Post("/", envH.Create)
			r.Route("/{id}", func(r chi.Router) {
				r.Get("/", envH.Get)
				r.Delete("/", envH.Delete)
				r.Post("/send", envH.Send)
				r.Post("/void", envH.Void)
				r.Get("/document", envH.GetDocument)
				r.Get("/download", pdfH.Download)
				r.Get("/audit", envH.GetAudit)
				r.Post("/recipients", envH.AddRecipient)
				r.Delete("/recipients/{rid}", envH.DeleteRecipient)
				r.Post("/fields", envH.AddField)
				r.Delete("/fields/{fid}", envH.DeleteField)
			})
		})

		// Public sign routes
		r.Get("/sign/{token}", signH.GetSignPage)
		r.Get("/sign/{token}/document", signH.GetDocument)
		r.Post("/sign/{token}", signH.Submit)
		r.Post("/sign/{token}/decline", signH.Decline)
	})

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	log.Printf("Listening on :%s", port)
	http.ListenAndServe(":"+port, r)
}

func serveFile(path string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		http.ServeFile(w, r, path)
	}
}
