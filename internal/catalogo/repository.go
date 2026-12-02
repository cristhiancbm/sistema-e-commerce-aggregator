package catalogo

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
)

// Repository define las operaciones de consulta del catálogo consolidado.
type Repository struct {
	db *sql.DB
}

// NewRepository crea un nuevo repositorio de catálogo.
func NewRepository(db *sql.DB) *Repository {
	return &Repository{db: db}
}

// FiltrosCatalogo representa los filtros opcionales para consultar el catálogo.
type FiltrosCatalogo struct {
	Q         string
	Tienda    string
	Categoria string
	PrecioMax float64
}

// GetAll retorna los productos consolidados aplicando filtros opcionales.
func (r *Repository) GetAll(ctx context.Context, filtros FiltrosCatalogo) ([]ProductoCatalogo, error) {
	query := `
		SELECT id, store_key, sku, nombre, categoria, precio, stock
		FROM productos
		WHERE 1=1
	`
	args := []any{}

	if strings.TrimSpace(filtros.Q) != "" {
		query += " AND nombre LIKE ?"
		args = append(args, "%"+strings.TrimSpace(filtros.Q)+"%")
	}
	if strings.TrimSpace(filtros.Tienda) != "" {
		query += " AND store_key = ?"
		args = append(args, strings.TrimSpace(filtros.Tienda))
	}
	if strings.TrimSpace(filtros.Categoria) != "" {
		query += " AND categoria = ?"
		args = append(args, strings.TrimSpace(filtros.Categoria))
	}
	if filtros.PrecioMax > 0 {
		query += " AND precio <= ?"
		args = append(args, filtros.PrecioMax)
	}

	query += " ORDER BY id ASC"

	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("error al consultar catálogo: %w", err)
	}
	defer rows.Close()

	productos := []ProductoCatalogo{}
	for rows.Next() {
		var p ProductoCatalogo
		if err := rows.Scan(&p.ID, &p.Tienda, &p.SKU, &p.Nombre, &p.Categoria, &p.Precio, &p.Stock); err != nil {
			return nil, fmt.Errorf("error al escanear producto del catálogo: %w", err)
		}
		p.Disponible = p.Stock > 0
		productos = append(productos, p)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error al iterar catálogo: %w", err)
	}

	return productos, nil
}
