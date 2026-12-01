package etl

import (
	"context"
	"database/sql"
	"fmt"
)

// LoadProducts guarda los productos normalizados en MySQL aplicando
// idempotencia mediante UNIQUE KEY (tienda, sku) con ON DUPLICATE KEY UPDATE.
func LoadProducts(ctx context.Context, conn *sql.DB, products []NormalizedProduct) error {
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("iniciando transacción MySQL: %w", err)
	}

	stmt := `
		INSERT INTO productos (store_key, sku, nombre, categoria, precio, stock, descripcion)
		VALUES (?, ?, ?, ?, ?, ?, ?)
		ON DUPLICATE KEY UPDATE
			nombre = VALUES(nombre),
			categoria = VALUES(categoria),
			precio = VALUES(precio),
			stock = VALUES(stock),
			descripcion = VALUES(descripcion)
	`

	for _, p := range products {
		if _, err := tx.ExecContext(ctx, stmt,
			p.Tienda,
			p.SKU,
			p.Nombre,
			p.Categoria,
			p.Precio,
			p.Stock,
			p.Descripcion,
		); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("error insertando producto %s en tienda %s: %w", p.SKU, p.Tienda, err)
		}
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit de carga MySQL: %w", err)
	}

	return nil
}
