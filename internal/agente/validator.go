package agente

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
)

// Códigos de error de validación de negocio.
const (
	CodigoUsuarioInactivo    = "USUARIO_INACTIVO"
	CodigoProductoAgotado    = "PRODUCTO_AGOTADO"
	CodigoStockInsuficiente  = "STOCK_INSUFICIENTE"
	CodigoSaldoInsuficiente  = "SALDO_INSUFICIENTE"
	CodigoValidacionInvalida = "VALIDACION_INVALIDA"
)

// UsuarioValida contiene los datos mínimos de usuario para validación.
type UsuarioValida struct {
	ID     int64
	Activo bool
	Saldo  float64
}

// ProductoValida contiene los datos mínimos de producto para validación.
type ProductoValida struct {
	ID     int64
	Nombre string
	Precio float64
	Stock  int
}

// ItemOrdenValida representa un ítem a validar.
type ItemOrdenValida struct {
	ProductoID int64 `json:"producto_id"`
	Cantidad   int   `json:"cantidad"`
}

// CrearOrdenValida representa la solicitud de orden a validar.
type CrearOrdenValida struct {
	UsuarioID int64             `json:"usuario_id"`
	Items     []ItemOrdenValida `json:"items"`
}

// ResultadoValidacion es la respuesta estructurada del validador.
type ResultadoValidacion struct {
	OK          bool   `json:"ok"`
	Permitido   bool   `json:"permitido"`
	CodigoError string `json:"codigo_error,omitempty"`
	Detalle     string `json:"detalle,omitempty"`
}

// UsuarioReader permite consultar usuarios para validación.
type UsuarioReader interface {
	ObtenerUsuario(ctx context.Context, id int64) (UsuarioValida, error)
}

// ProductoReader permite consultar productos para validación.
type ProductoReader interface {
	ObtenerProducto(ctx context.Context, id int64) (ProductoValida, error)
}

// OrderValidator valida reglas de negocio antes de ejecutar crear_orden.
type OrderValidator struct {
	usuarios  UsuarioReader
	productos ProductoReader
}

// NewOrderValidator crea un validador de órdenes.
func NewOrderValidator(usuarios UsuarioReader, productos ProductoReader) *OrderValidator {
	return &OrderValidator{usuarios: usuarios, productos: productos}
}

// ValidarCrearOrden valida la operación y retorna resultado, items consolidados y error técnico.
func (v *OrderValidator) ValidarCrearOrden(ctx context.Context, req CrearOrdenValida) (ResultadoValidacion, []ItemOrdenValida, error) {
	if req.UsuarioID <= 0 {
		return ResultadoValidacion{OK: false, Permitido: false, CodigoError: CodigoValidacionInvalida, Detalle: "usuario_id inválido"}, nil, nil
	}
	if len(req.Items) == 0 {
		return ResultadoValidacion{OK: false, Permitido: false, CodigoError: CodigoValidacionInvalida, Detalle: "la orden debe tener al menos un item"}, nil, nil
	}

	// 4) Consolidar ítems repetidos sumando cantidades.
	consolidadosMap := make(map[int64]int)
	for _, item := range req.Items {
		if item.ProductoID <= 0 {
			return ResultadoValidacion{OK: false, Permitido: false, CodigoError: CodigoValidacionInvalida, Detalle: "producto_id inválido"}, nil, nil
		}
		if item.Cantidad <= 0 {
			return ResultadoValidacion{OK: false, Permitido: false, CodigoError: CodigoValidacionInvalida, Detalle: fmt.Sprintf("la cantidad debe ser mayor a 0 (producto %d)", item.ProductoID)}, nil, nil
		}
		consolidadosMap[item.ProductoID] += item.Cantidad
	}
	consolidados := make([]ItemOrdenValida, 0, len(consolidadosMap))
	for pid, cant := range consolidadosMap {
		consolidados = append(consolidados, ItemOrdenValida{ProductoID: pid, Cantidad: cant})
	}

	// 1) Usuario válido y activo.
	u, err := v.usuarios.ObtenerUsuario(ctx, req.UsuarioID)
	if err != nil {
		if esNoEncontrado(err) {
			return ResultadoValidacion{OK: false, Permitido: false, CodigoError: CodigoUsuarioInactivo, Detalle: "El usuario no existe o no tiene permisos para realizar compras"}, consolidados, nil
		}
		return ResultadoValidacion{}, nil, fmt.Errorf("error validando usuario: %w", err)
	}
	if !u.Activo {
		return ResultadoValidacion{OK: false, Permitido: false, CodigoError: CodigoUsuarioInactivo, Detalle: "El usuario está inactivo y no tiene permisos para realizar compras"}, consolidados, nil
	}

	// 2) Existencia/disponibilidad de stock por ítem y cálculo de total real.
	var total float64
	for _, item := range consolidados {
		p, err := v.productos.ObtenerProducto(ctx, item.ProductoID)
		if err != nil {
			if esNoEncontrado(err) {
				return ResultadoValidacion{OK: false, Permitido: false, CodigoError: CodigoProductoAgotado, Detalle: fmt.Sprintf("El producto %d no existe o no está disponible", item.ProductoID)}, consolidados, nil
			}
			return ResultadoValidacion{}, nil, fmt.Errorf("error validando producto %d: %w", item.ProductoID, err)
		}
		if p.Stock == 0 {
			return ResultadoValidacion{OK: false, Permitido: false, CodigoError: CodigoProductoAgotado, Detalle: fmt.Sprintf("Producto agotado: %s (id=%d). Stock disponible: 0, cantidad solicitada: %d.", p.Nombre, p.ID, item.Cantidad)}, consolidados, nil
		}
		if p.Stock < item.Cantidad {
			return ResultadoValidacion{OK: false, Permitido: false, CodigoError: CodigoStockInsuficiente, Detalle: fmt.Sprintf("Stock insuficiente para %s (id=%d). Stock disponible: %d, cantidad solicitada: %d.", p.Nombre, p.ID, p.Stock, item.Cantidad)}, consolidados, nil
		}
		total += p.Precio * float64(item.Cantidad)
	}

	// 3) Saldo suficiente.
	if u.Saldo < total {
		faltante := total - u.Saldo
		return ResultadoValidacion{
			Permitido:   false,
			CodigoError: CodigoSaldoInsuficiente,
			Detalle:     fmt.Sprintf("Saldo insuficiente. Saldo actual: %.2f, total requerido: %.2f, monto faltante: %.2f.", u.Saldo, total, faltante),
		}, consolidados, nil
	}

	return ResultadoValidacion{OK: true, Permitido: true}, consolidados, nil
}

func esNoEncontrado(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "no encontrado") || strings.Contains(msg, "not found")
}

// DBUsuarioReader implementa UsuarioReader usando MySQL.
type DBUsuarioReader struct{ DB *sql.DB }

// ObtenerUsuario consulta un usuario por ID.
func (r DBUsuarioReader) ObtenerUsuario(ctx context.Context, id int64) (UsuarioValida, error) {
	var u UsuarioValida
	err := r.DB.QueryRowContext(ctx, `SELECT id, activo, saldo FROM usuarios WHERE id = ?`, id).Scan(&u.ID, &u.Activo, &u.Saldo)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return UsuarioValida{}, fmt.Errorf("usuario no encontrado")
		}
		return UsuarioValida{}, err
	}
	return u, nil
}

// DBProductoReader implementa ProductoReader usando MySQL.
type DBProductoReader struct{ DB *sql.DB }

// ObtenerProducto consulta un producto por ID.
func (r DBProductoReader) ObtenerProducto(ctx context.Context, id int64) (ProductoValida, error) {
	var p ProductoValida
	err := r.DB.QueryRowContext(ctx, `SELECT id, nombre, precio, stock FROM productos WHERE id = ?`, id).Scan(&p.ID, &p.Nombre, &p.Precio, &p.Stock)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ProductoValida{}, fmt.Errorf("producto no encontrado")
		}
		return ProductoValida{}, err
	}
	return p, nil
}
