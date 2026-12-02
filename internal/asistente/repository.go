package asistente

import (
	"context"
	"database/sql"
	"strings"
)

// Repository define las operaciones de acceso a datos para el asistente.
type Repository struct {
	db *sql.DB
}

// NewRepository crea un nuevo repositorio de asistente.
func NewRepository(db *sql.DB) *Repository {
	return &Repository{db: db}
}

// BuscarProductos busca productos en el catálogo usando palabras clave.
func (r *Repository) BuscarProductos(ctx context.Context, keywords []string) ([]ProductoResumen, error) {
	query := `SELECT id, nombre, store_key, precio, stock FROM productos WHERE 1=1`
	args := []any{}

	for _, kw := range keywords {
		query += " AND (LOWER(nombre) LIKE ? OR LOWER(categoria) LIKE ? OR LOWER(store_key) LIKE ? OR LOWER(descripcion) LIKE ?)"
		like := "%" + strings.ToLower(kw) + "%"
		args = append(args, like, like, like, like)
	}
	query += " ORDER BY precio ASC LIMIT 10"

	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var resultados []ProductoResumen
	for rows.Next() {
		var p ProductoResumen
		if err := rows.Scan(&p.ID, &p.Nombre, &p.Tienda, &p.Precio, &p.Stock); err != nil {
			return nil, err
		}
		resultados = append(resultados, p)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if resultados == nil {
		resultados = []ProductoResumen{}
	}
	return resultados, nil
}
