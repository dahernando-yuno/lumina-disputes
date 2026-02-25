package main

import (
	"fmt"
	"log/slog"
	"net/http"
	"os"

	"github.com/dahernando/lumina-disputes/docs"
	"github.com/dahernando/lumina-disputes/internal/alerts"
	"github.com/dahernando/lumina-disputes/internal/api"
	"github.com/dahernando/lumina-disputes/internal/ingestion"
	"github.com/dahernando/lumina-disputes/internal/prediction"
	"github.com/dahernando/lumina-disputes/internal/store"
	seed "github.com/dahernando/lumina-disputes/scripts"
)

func main() {
	// Create store and seed data.
	s := store.New()
	seed.Generate(s)

	slog.Info("seeded store", "chargebacks", s.Count(), "total_transactions", s.GetTotalTransactions())

	// Create services.
	ing := ingestion.NewService(s)
	eng := alerts.NewEngineWithDefaults()
	pred := &prediction.HeuristicPredictor{}

	// Swagger UI and OpenAPI spec handlers.
	docHandler := docs.SwaggerUIHandler()
	specHandler := docs.SpecHandler()

	// Create server.
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	srv := api.NewServer(s, ing, eng, pred, docHandler, specHandler)

	slog.Info("starting server", "port", port)
	fmt.Printf("Lumina Dispute Intelligence API running on http://localhost:%s\n", port)
	fmt.Printf("Endpoints: http://localhost:%s/health\n", port)
	fmt.Printf("API docs:  http://localhost:%s/docs\n", port)

	if err := http.ListenAndServe(":"+port, srv); err != nil {
		slog.Error("server failed", "error", err)
		os.Exit(1)
	}
}
