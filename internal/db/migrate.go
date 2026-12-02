package db

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// RunMigrations aplica las migraciones SQL disponibles en un directorio.
// Cada archivo *.sql dentro del directorio se ejecuta en orden alfabético
// y se registra en la tabla de control `migrations` para idempotencia.
func RunMigrations(ctx context.Context, conn *sql.DB, dir string) error {
	if dir == "" {
		dir = "sql"
	}

	if _, err := conn.ExecContext(ctx, `
		CREATE TABLE IF NOT EXISTS migrations (
			id INT UNSIGNED NOT NULL AUTO_INCREMENT,
			name VARCHAR(255) NOT NULL,
			applied_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
			PRIMARY KEY (id),
			UNIQUE KEY uq_migrations_name (name)
		)
	`); err != nil {
		return fmt.Errorf("error creando tabla de control migrations: %w", err)
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		return fmt.Errorf("error leyendo directorio de migraciones: %w", err)
	}

	var files []string
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		if strings.HasSuffix(e.Name(), ".sql") {
			files = append(files, e.Name())
		}
	}
	sort.Strings(files)

	for _, name := range files {
		applied, err := isMigrationApplied(ctx, conn, name)
		if err != nil {
			return fmt.Errorf("error consultando migracion %s: %w", name, err)
		}
		if applied {
			continue
		}

		content, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			return fmt.Errorf("error leyendo migracion %s: %w", name, err)
		}

		for _, stmt := range strings.Split(string(content), ";") {
			stmt = stripSQLComments(stmt)
			stmt = strings.TrimSpace(stmt)
			if stmt == "" {
				continue
			}
			if _, err := conn.ExecContext(ctx, stmt); err != nil {
				return fmt.Errorf("error aplicando migracion %s: %w", name, err)
			}
		}

		if _, err := conn.ExecContext(ctx, "INSERT INTO migrations (name) VALUES (?)", name); err != nil {
			return fmt.Errorf("error registrando migracion %s: %w", name, err)
		}
		log.Printf("migración aplicada: %s", name)
	}

	return nil
}

func isMigrationApplied(ctx context.Context, conn *sql.DB, name string) (bool, error) {
	var count int
	if err := conn.QueryRowContext(ctx, "SELECT COUNT(*) FROM migrations WHERE name = ?", name).Scan(&count); err != nil {
		return false, err
	}
	return count > 0, nil
}

// stripSQLComments elimina líneas de comentario SQL (-- y #) de un bloque.
func stripSQLComments(stmt string) string {
	var lines []string
	for _, line := range strings.Split(stmt, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "--") || strings.HasPrefix(trimmed, "#") {
			continue
		}
		lines = append(lines, line)
	}
	return strings.Join(lines, "\n")
}