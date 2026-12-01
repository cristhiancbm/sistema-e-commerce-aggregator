package db

import (
	"database/sql"
	"fmt"

	"sistema-e-commerce-aggregator/internal/config"

	_ "github.com/go-sql-driver/mysql"
)

// Connect abre la conexión a la base de datos MySQL usando la configuración recibida.
func Connect(cfg *config.Config) (*sql.DB, error) {
	dsn := fmt.Sprintf(
		"%s:%s@tcp(%s:%s)/%s?parseTime=true&charset=utf8mb4",
		cfg.User,
		cfg.Password,
		cfg.Host,
		cfg.Port,
		cfg.Name,
	)

	conn, err := sql.Open("mysql", dsn)
	if err != nil {
		return nil, fmt.Errorf("error al abrir la conexión MySQL: %w", err)
	}

	if err := conn.Ping(); err != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("error al hacer ping a MySQL: %w", err)
	}

	return conn, nil
}
