package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"time"

	"sistema-e-commerce-aggregator/internal/agente"
	"sistema-e-commerce-aggregator/internal/catalogo"
	"sistema-e-commerce-aggregator/internal/config"
	"sistema-e-commerce-aggregator/internal/db"
	"sistema-e-commerce-aggregator/internal/llm"
	"sistema-e-commerce-aggregator/internal/mcp"
	"sistema-e-commerce-aggregator/internal/notificaciones"
	"sistema-e-commerce-aggregator/internal/ordenes"
	"sistema-e-commerce-aggregator/internal/usuarios"
	"sistema-e-commerce-aggregator/web"
)

func main() {
	// Cargar configuración desde .env/variables de entorno.
	cfg := config.Load()

	// Conectar a MySQL.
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
	if err := db.RunMigrations(context.Background(), conn, migrationDir); err != nil {
		log.Fatalf("error ejecutando migraciones: %v", err)
	}

	// Inicializar dependencias del módulo de usuarios.
	repoUsuarios := usuarios.NewRepository(conn)
	serviceUsuarios := usuarios.NewService(repoUsuarios)
	handlerUsuarios := usuarios.NewHandler(serviceUsuarios)

	// Inicializar dependencias del módulo de catálogo.
	repoCatalogo := catalogo.NewRepository(conn)
	handlerCatalogo := catalogo.NewHandler(repoCatalogo)

	// Inicializar servicio de notificaciones transaccionales (Brevo SMTP).
	emailService := notificaciones.NewEmailService(
		cfg.BrevoSMTPHost,
		cfg.BrevoSMTPPort,
		cfg.BrevoSMTPUser,
		cfg.BrevoSMTPPassword,
		cfg.BrevoSenderEmail,
		cfg.BrevoSenderName,
		cfg.CurrencySymbol,
		log.Default(),
	)

	// Inicializar dependencias del módulo de órdenes.
	repoOrdenes := ordenes.NewRepository(conn)
	serviceOrdenes := ordenes.NewService(repoOrdenes)
	serviceOrdenes.SetNotifier(emailService)
	handlerOrdenes := ordenes.NewHandler(serviceOrdenes)

	// Inicializar dependencias del asistente conversacional (LLM + MCP + agente).
	llmClient := llm.NewClient(cfg.LLMBaseURL, cfg.LLMAPIKey, cfg.LLMModel)
	mcpServer := mcp.NewServer(conn)
	mcpServer.SetOrdenNotifier(emailService)
	agenteService := agente.NewService(llmClient, mcpServer, repoUsuarios, conn, cfg.CurrencySymbol)
	handlerAgente := agente.NewHandler(agenteService)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", healthHandler)
	handlerUsuarios.RegisterRoutes(mux)
	handlerCatalogo.RegisterRoutes(mux)
	handlerOrdenes.RegisterRoutes(mux)
	handlerAgente.RegisterRoutes(mux)

	// Servir la interfaz web embebida (monolítica) en el mismo binario.
	mux.Handle("GET /", http.FileServer(http.FS(web.FS)))

	addr := ":" + cfg.ServerPort
	server := &http.Server{
		Addr:              addr,
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      120 * time.Second,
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
