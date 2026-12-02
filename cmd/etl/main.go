package main

import (
	"context"
	"fmt"
	"os"

	"sistema-e-commerce-aggregator/internal/config"
	"sistema-e-commerce-aggregator/internal/db"
	"sistema-e-commerce-aggregator/internal/etl"
)

func main() {
	// Cargar configuración desde .env/variables de entorno.
	cfg := config.Load()

	// Obtener las URLs de tiendas a procesar desde URLS_TIENDAS.
	urls := etl.GetURLsFromEnv()
	if len(urls) == 0 {
		fmt.Fprintln(os.Stderr, "Error: no se definieron URLs de tiendas. Setear la variable URLS_TIENDAS")
		os.Exit(1)
	}

	ctx := context.Background()

	// Extraer/parsear productos desde las tiendas usando Lightpanda (CDP/WebSocket).
	raws, err := etl.Scrape(ctx, &cfg, urls)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error en scrape: %v\n", err)
		os.Exit(1)
	}

	// Normalizar y transformar los datos crudos a un modelo unificado.
	products := etl.NormalizeAll(raws)

	// Escribir el artefacto JSON unificado (ruta configurable por INTERMEDIARY_JSON).
	outPath := os.Getenv("INTERMEDIARY_JSON")
	if outPath == "" {
		outPath = "data/productos_normalizados.json"
	}
	if err := etl.WriteUnifiedJSON(outPath, products); err != nil {
		fmt.Fprintf(os.Stderr, "Error escribiendo JSON unificado: %v\n", err)
		os.Exit(1)
	}

	// Conectar a MySQL.
	conn, err := db.Connect(&cfg)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error conectando a MySQL: %v\n", err)
		os.Exit(1)
	}
	defer func() { _ = conn.Close() }()

	// Ejecutar migraciones SQL pendientes (idempotentes, tabla de control migrations).
	migrationPath := os.Getenv("SQL_MIGRATIONS_PATH")
	if migrationPath == "" {
		migrationPath = "sql"
	}
	if err := db.RunMigrations(ctx, conn, migrationPath); err != nil {
		fmt.Fprintf(os.Stderr, "Error aplicando migraciones: %v\n", err)
		os.Exit(1)
	}

	// Cargar productos en MySQL con UPSERT idempotente (store_key + sku).
	if err := etl.LoadProducts(ctx, conn, products); err != nil {
		fmt.Fprintf(os.Stderr, "Error cargando productos a MySQL: %v\n", err)
		os.Exit(1)
	}

	fmt.Println("ETL Módulo B finalizado")
}
