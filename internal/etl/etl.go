package etl

import (
	"fmt"

	"sistema-e-commerce-aggregator/internal/config"
	"sistema-e-commerce-aggregator/internal/db"
)

// Run establece la conexión a la base de datos MySQL y la mantiene viva
// durante el ciclo de vida del proceso.
func Run(cfg *config.Config) error {
	fmt.Printf("Conectando a MySQL -> host=%s port=%s db=%s user=%s\n",
		cfg.Host, cfg.Port, cfg.Name, cfg.User)

	conn, err := db.Connect(cfg)
	if err != nil {
		return fmt.Errorf("error conectando a la base de datos MySQL: %w", err)
	}

	defer func() { _ = conn.Close() }()

	fmt.Println("Conexión a la base de datos MySQL establecida correctamente")
	return nil
}
