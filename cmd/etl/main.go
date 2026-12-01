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
	cfg := config.Load()

	urls := etl.GetURLsFromEnv()
	if len(urls) == 0 {
		fmt.Fprintln(os.Stderr, "Error: no se definieron URLs de tiendas. Setear la variable URLS_TIENDAS")
		os.Exit(1)
	}

	ctx := context.Background()

	raws, err := etl.Scrape(ctx, &cfg, urls)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error en scrape: %v\n", err)
		os.Exit(1)
	}

	products := etl.NormalizeAll(raws)

	outPath := os.Getenv("INTERMEDIARY_JSON")
	if outPath == "" {
		outPath = "data/productos_normalizados.json"
	}
	if err := etl.WriteUnifiedJSON(outPath, products); err != nil {
		fmt.Fprintf(os.Stderr, "Error escribiendo JSON unificado: %v\n", err)
		os.Exit(1)
	}

	conn, err := db.Connect(&cfg)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error conectando a MySQL: %v\n", err)
		os.Exit(1)
	}
	defer func() { _ = conn.Close() }()

	migrationPath := os.Getenv("SQL_MIGRATIONS_PATH")
	if migrationPath == "" {
		migrationPath = "sql"
	}

	if err := etl.RunMigrations(ctx, conn, migrationPath); err != nil {
		fmt.Fprintf(os.Stderr, "Error aplicando migraciones: %v\n", err)
		os.Exit(1)
	}

	if err := etl.LoadProducts(ctx, conn, products); err != nil {
		fmt.Fprintf(os.Stderr, "Error cargando productos a MySQL: %v\n", err)
		os.Exit(1)
	}

	fmt.Println("ETL Módulo B finalizado")
}
