package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"time"

	"sistema-e-commerce-aggregator/internal/config"
	"sistema-e-commerce-aggregator/internal/db"
	"sistema-e-commerce-aggregator/internal/etl"
	"sistema-e-commerce-aggregator/internal/usuarios"
)

func main() {
	cfg := config.Load()

	conn, err := db.Connect(&cfg)
	if err != nil {
		log.Fatalf("error conectando a MySQL: %v", err)
	}
	defer func() { _ = conn.Close() }()

	// Ejecutar migraciones para asegurar que las tablas necesarias existan.
	migrationDir := os.Getenv("SQL_MIGRATIONS_PATH")
	if migrationDir == "" {
		migrationDir = "sql"
	}
	if err := etl.RunMigrations(context.Background(), conn, migrationDir); err != nil {
		log.Fatalf("error ejecutando migraciones: %v", err)
	}

	// Inicializar dependencias del módulo de usuarios.
	repo := usuarios.NewRepository(conn)
	service := usuarios.NewService(repo)
	handler := usuarios.NewHandler(service)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", healthHandler)
	handler.RegisterRoutes(mux)

	addr := ":" + cfg.ServerPort
	server := &http.Server{
		Addr:              addr,
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      10 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	fmt.Printf("Servidor HTTP escuchando en http://localhost%s\n", addr)
	if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatalf("error iniciando servidor: %v", err)
	}
}

// healthHandler responde con el estado del servicio.
func healthHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
}
