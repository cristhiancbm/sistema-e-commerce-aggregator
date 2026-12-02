package ordenes

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

// Errores de dominio para órdenes.
var (
	ErrOrdenNoEncontrada    = errors.New("orden no encontrada")
	ErrUsuarioNoEncontrado  = errors.New("usuario no encontrado")
	ErrUsuarioInactivo      = errors.New("el usuario no está activo")
	ErrProductoNoEncontrado = errors.New("producto no encontrado")
	ErrStockInsuficiente    = errors.New("stock insuficiente para el producto solicitado")
	ErrSaldoInsuficiente    = errors.New("saldo insuficiente para completar la compra")
)

// ProductoBloqueado contiene los datos de producto necesarios dentro de la transacción.
type ProductoBloqueado struct {
	ID     int64
	Precio float64
	Stock  int
}

// UsuarioBloqueado contiene los datos de usuario necesarios dentro de la transacción.
type UsuarioBloqueado struct {
	ID     int64
	Activo bool
	Saldo  float64
}

// Repository define las operaciones de acceso a datos para órdenes.
type Repository struct {
	db *sql.DB
}

// NewRepository crea un nuevo repositorio de órdenes.
func NewRepository(db *sql.DB) *Repository {
	return &Repository{db: db}
}

// BeginTx inicia una transacción SQL.
func (r *Repository) BeginTx(ctx context.Context) (*sql.Tx, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("error al iniciar transacción: %w", err)
	}
	return tx, nil
}

// GetUsuarioForUpdate bloquea y obtiene el usuario dentro de la transacción.
func (r *Repository) GetUsuarioForUpdate(ctx context.Context, tx *sql.Tx, usuarioID int64) (UsuarioBloqueado, error) {
	var u UsuarioBloqueado
	err := tx.QueryRowContext(ctx,
		`SELECT id, activo, saldo FROM usuarios WHERE id = ? FOR UPDATE`,
		usuarioID,
	).Scan(&u.ID, &u.Activo, &u.Saldo)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return UsuarioBloqueado{}, ErrUsuarioNoEncontrado
		}
		return UsuarioBloqueado{}, fmt.Errorf("error al obtener usuario: %w", err)
	}
	return u, nil
}

// GetProductoForUpdate bloquea y obtiene el producto dentro de la transacción.
func (r *Repository) GetProductoForUpdate(ctx context.Context, tx *sql.Tx, productoID int64) (ProductoBloqueado, error) {
	var p ProductoBloqueado
	err := tx.QueryRowContext(ctx,
		`SELECT id, precio, stock FROM productos WHERE id = ? FOR UPDATE`,
		productoID,
	).Scan(&p.ID, &p.Precio, &p.Stock)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ProductoBloqueado{}, ErrProductoNoEncontrado
		}
		return ProductoBloqueado{}, fmt.Errorf("error al obtener producto: %w", err)
	}
	return p, nil
}

// DescontarStock descuenta stock del producto dentro de la transacción.
func (r *Repository) DescontarStock(ctx context.Context, tx *sql.Tx, productoID int64, cantidad int) error {
	_, err := tx.ExecContext(ctx,
		`UPDATE productos SET stock = stock - ? WHERE id = ?`,
		cantidad, productoID,
	)
	if err != nil {
		return fmt.Errorf("error al descontar stock: %w", err)
	}
	return nil
}

// DescontarSaldo descuenta saldo del usuario dentro de la transacción.
func (r *Repository) DescontarSaldo(ctx context.Context, tx *sql.Tx, usuarioID int64, total float64) error {
	_, err := tx.ExecContext(ctx,
		`UPDATE usuarios SET saldo = saldo - ? WHERE id = ?`,
		total, usuarioID,
	)
	if err != nil {
		return fmt.Errorf("error al descontar saldo: %w", err)
	}
	return nil
}

// CrearOrden inserta la cabecera de la orden y retorna el ID generado.
func (r *Repository) CrearOrden(ctx context.Context, tx *sql.Tx, usuarioID int64, total float64, estado string) (int64, error) {
	res, err := tx.ExecContext(ctx,
		`INSERT INTO ordenes (usuario_id, total, estado) VALUES (?, ?, ?)`,
		usuarioID, total, estado,
	)
	if err != nil {
		return 0, fmt.Errorf("error al crear orden: %w", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, fmt.Errorf("error al obtener id de orden: %w", err)
	}
	return id, nil
}

// CrearOrdenItem inserta un ítem de orden dentro de la transacción.
func (r *Repository) CrearOrdenItem(ctx context.Context, tx *sql.Tx, ordenID, productoID int64, cantidad int, precioUnitario, subtotal float64) error {
	_, err := tx.ExecContext(ctx,
		`INSERT INTO orden_items (orden_id, producto_id, cantidad, precio_unitario, subtotal) VALUES (?, ?, ?, ?, ?)`,
		ordenID, productoID, cantidad, precioUnitario, subtotal,
	)
	if err != nil {
		return fmt.Errorf("error al crear item de orden: %w", err)
	}
	return nil
}

// GetNuevoSaldo obtiene el saldo actual del usuario (fuera o dentro de tx según se use db).
func (r *Repository) GetNuevoSaldo(ctx context.Context, tx *sql.Tx, usuarioID int64) (float64, error) {
	var saldo float64
	err := tx.QueryRowContext(ctx, `SELECT saldo FROM usuarios WHERE id = ?`, usuarioID).Scan(&saldo)
	if err != nil {
		return 0, fmt.Errorf("error al obtener saldo actualizado: %w", err)
	}
	return saldo, nil
}

// GetAll retorna todas las órdenes con sus ítems.
func (r *Repository) GetAll(ctx context.Context) ([]OrdenDetalleResponse, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT id, usuario_id, total, estado, created_at FROM ordenes ORDER BY id DESC`,
	)
	if err != nil {
		return nil, fmt.Errorf("error al listar órdenes: %w", err)
	}
	defer rows.Close()

	var ordenes []OrdenDetalleResponse
	for rows.Next() {
		var o OrdenDetalleResponse
		if err := rows.Scan(&o.ID, &o.UsuarioID, &o.Total, &o.Estado, &o.CreatedAt); err != nil {
			return nil, fmt.Errorf("error al escanear orden: %w", err)
		}
		items, err := r.getItemsByOrdenID(ctx, o.ID)
		if err != nil {
			return nil, err
		}
		o.Items = items
		ordenes = append(ordenes, o)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error al iterar órdenes: %w", err)
	}
	if ordenes == nil {
		ordenes = []OrdenDetalleResponse{}
	}
	return ordenes, nil
}

// GetByID retorna una orden por ID con sus ítems.
func (r *Repository) GetByID(ctx context.Context, id int64) (OrdenDetalleResponse, error) {
	var o OrdenDetalleResponse
	err := r.db.QueryRowContext(ctx,
		`SELECT id, usuario_id, total, estado, created_at FROM ordenes WHERE id = ?`,
		id,
	).Scan(&o.ID, &o.UsuarioID, &o.Total, &o.Estado, &o.CreatedAt)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return OrdenDetalleResponse{}, ErrOrdenNoEncontrada
		}
		return OrdenDetalleResponse{}, fmt.Errorf("error al obtener orden: %w", err)
	}
	items, err := r.getItemsByOrdenID(ctx, o.ID)
	if err != nil {
		return OrdenDetalleResponse{}, err
	}
	o.Items = items
	return o, nil
}

// GetByUsuarioID retorna todas las órdenes de un usuario con sus ítems.
func (r *Repository) GetByUsuarioID(ctx context.Context, usuarioID int64) ([]OrdenDetalleResponse, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT id, usuario_id, total, estado, created_at FROM ordenes WHERE usuario_id = ? ORDER BY id DESC`,
		usuarioID,
	)
	if err != nil {
		return nil, fmt.Errorf("error al listar órdenes del usuario: %w", err)
	}
	defer rows.Close()

	var ordenes []OrdenDetalleResponse
	for rows.Next() {
		var o OrdenDetalleResponse
		if err := rows.Scan(&o.ID, &o.UsuarioID, &o.Total, &o.Estado, &o.CreatedAt); err != nil {
			return nil, fmt.Errorf("error al escanear orden: %w", err)
		}
		items, err := r.getItemsByOrdenID(ctx, o.ID)
		if err != nil {
			return nil, err
		}
		o.Items = items
		ordenes = append(ordenes, o)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error al iterar órdenes del usuario: %w", err)
	}
	if ordenes == nil {
		ordenes = []OrdenDetalleResponse{}
	}
	return ordenes, nil
}

func (r *Repository) getItemsByOrdenID(ctx context.Context, ordenID int64) ([]OrdenItem, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT id, orden_id, producto_id, cantidad, precio_unitario, subtotal FROM orden_items WHERE orden_id = ? ORDER BY id ASC`,
		ordenID,
	)
	if err != nil {
		return nil, fmt.Errorf("error al obtener items de orden: %w", err)
	}
	defer rows.Close()

	items := []OrdenItem{}
	for rows.Next() {
		var it OrdenItem
		if err := rows.Scan(&it.ID, &it.OrdenID, &it.ProductoID, &it.Cantidad, &it.PrecioUnitario, &it.Subtotal); err != nil {
			return nil, fmt.Errorf("error al escanear item de orden: %w", err)
		}
		items = append(items, it)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error al iterar items de orden: %w", err)
	}
	return items, nil
}

// GetUsuarioContacto obtiene nombre y correo de un usuario para notificaciones.
func (r *Repository) GetUsuarioContacto(ctx context.Context, usuarioID int64) (nombre, correo string, err error) {
	err = r.db.QueryRowContext(ctx, `SELECT nombre, correo FROM usuarios WHERE id = ?`, usuarioID).Scan(&nombre, &correo)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return "", "", ErrUsuarioNoEncontrado
		}
		return "", "", fmt.Errorf("error obteniendo contacto de usuario: %w", err)
	}
	return nombre, correo, nil
}

// GetProductoInfo obtiene nombre y tienda de un producto para notificaciones.
func (r *Repository) GetProductoInfo(ctx context.Context, productoID int64) (nombre, tienda string, err error) {
	err = r.db.QueryRowContext(ctx, `SELECT nombre, store_key FROM productos WHERE id = ?`, productoID).Scan(&nombre, &tienda)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return "", "", ErrProductoNoEncontrado
		}
		return "", "", fmt.Errorf("error obteniendo info de producto: %w", err)
	}
	return nombre, tienda, nil
}
