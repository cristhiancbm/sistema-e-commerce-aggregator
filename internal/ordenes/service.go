package ordenes

import (
	"context"
	"errors"
	"fmt"
)

// ErrValidacion indica que los datos de entrada no cumplen las reglas de negocio.
var ErrValidacion = errors.New("error de validacion")

// Service contiene la lógica de negocio para órdenes de compra.
type Service struct {
	repo *Repository
}

// NewService crea un nuevo servicio de órdenes.
func NewService(repo *Repository) *Service {
	return &Service{repo: repo}
}

// CrearOrden ejecuta el proceso de compra dentro de una transacción SQL.
func (s *Service) CrearOrden(ctx context.Context, req CrearOrdenRequest) (OrdenDetalleResponse, error) {
	if req.UsuarioID <= 0 {
		return OrdenDetalleResponse{}, fmt.Errorf("%w: usuario_id inválido", ErrValidacion)
	}
	if len(req.Items) == 0 {
		return OrdenDetalleResponse{}, fmt.Errorf("%w: la orden debe tener al menos un item", ErrValidacion)
	}

	// Consolidar items por producto para evitar inconsistencias.
	itemsConsolidados := make(map[int64]int)
	for _, item := range req.Items {
		if item.ProductoID <= 0 {
			return OrdenDetalleResponse{}, fmt.Errorf("%w: producto_id inválido", ErrValidacion)
		}
		if item.Cantidad <= 0 {
			return OrdenDetalleResponse{}, fmt.Errorf("%w: la cantidad debe ser mayor a 0", ErrValidacion)
		}
		itemsConsolidados[item.ProductoID] += item.Cantidad
	}

	tx, err := s.repo.BeginTx(ctx)
	if err != nil {
		return OrdenDetalleResponse{}, err
	}
	defer tx.Rollback() // Garantiza rollback si ocurre cualquier error antes del commit.

	// 1) Bloquear y verificar usuario.
	usuario, err := s.repo.GetUsuarioForUpdate(ctx, tx, req.UsuarioID)
	if err != nil {
		return OrdenDetalleResponse{}, err
	}
	if !usuario.Activo {
		return OrdenDetalleResponse{}, ErrUsuarioInactivo
	}

	// 2) Bloquear productos, validar stock y calcular total con precios reales de BD.
	type itemCalculado struct {
		ProductoID     int64
		Cantidad       int
		PrecioUnitario float64
		Subtotal       float64
	}
	var calculados []itemCalculado
	var total float64

	for productoID, cantidad := range itemsConsolidados {
		producto, err := s.repo.GetProductoForUpdate(ctx, tx, productoID)
		if err != nil {
			return OrdenDetalleResponse{}, err
		}
		if producto.Stock < cantidad {
			return OrdenDetalleResponse{}, fmt.Errorf("%w: producto %d", ErrStockInsuficiente, productoID)
		}
		subtotal := float64(cantidad) * producto.Precio
		total += subtotal
		calculados = append(calculados, itemCalculado{
			ProductoID:     productoID,
			Cantidad:       cantidad,
			PrecioUnitario: producto.Precio,
			Subtotal:       subtotal,
		})
	}

	// 3) Verificar saldo suficiente.
	if usuario.Saldo < total {
		return OrdenDetalleResponse{}, ErrSaldoInsuficiente
	}

	// 4) Descontar stock por producto.
	for _, item := range calculados {
		if err := s.repo.DescontarStock(ctx, tx, item.ProductoID, item.Cantidad); err != nil {
			return OrdenDetalleResponse{}, err
		}
	}

	// 5) Descontar saldo del usuario.
	if err := s.repo.DescontarSaldo(ctx, tx, req.UsuarioID, total); err != nil {
		return OrdenDetalleResponse{}, err
	}

	// 6) Insertar cabecera de orden.
	ordenID, err := s.repo.CrearOrden(ctx, tx, req.UsuarioID, total, "COMPLETADA")
	if err != nil {
		return OrdenDetalleResponse{}, err
	}

	// 7) Insertar detalles de orden.
	respItems := make([]OrdenItem, 0, len(calculados))
	for _, item := range calculados {
		if err := s.repo.CrearOrdenItem(ctx, tx, ordenID, item.ProductoID, item.Cantidad, item.PrecioUnitario, item.Subtotal); err != nil {
			return OrdenDetalleResponse{}, err
		}
		respItems = append(respItems, OrdenItem{
			OrdenID:        ordenID,
			ProductoID:     item.ProductoID,
			Cantidad:       item.Cantidad,
			PrecioUnitario: item.PrecioUnitario,
			Subtotal:       item.Subtotal,
		})
	}

	// 8) Obtener nuevo saldo y confirmar transacción.
	nuevoSaldo, err := s.repo.GetNuevoSaldo(ctx, tx, req.UsuarioID)
	if err != nil {
		return OrdenDetalleResponse{}, err
	}

	if err := tx.Commit(); err != nil {
		return OrdenDetalleResponse{}, fmt.Errorf("error al confirmar transacción: %w", err)
	}

	resp, err := s.repo.GetByID(ctx, ordenID)
	if err != nil {
		return OrdenDetalleResponse{}, err
	}
	resp.NuevoSaldo = nuevoSaldo
	return resp, nil
}

// GetAll retorna todas las órdenes con sus ítems.
func (s *Service) GetAll(ctx context.Context) ([]OrdenDetalleResponse, error) {
	return s.repo.GetAll(ctx)
}

// GetByID retorna una orden por ID con sus ítems.
func (s *Service) GetByID(ctx context.Context, id int64) (OrdenDetalleResponse, error) {
	if id <= 0 {
		return OrdenDetalleResponse{}, fmt.Errorf("%w: id inválido", ErrValidacion)
	}
	return s.repo.GetByID(ctx, id)
}

// GetByUsuarioID retorna todas las órdenes de un usuario con sus ítems.
func (s *Service) GetByUsuarioID(ctx context.Context, usuarioID int64) ([]OrdenDetalleResponse, error) {
	if usuarioID <= 0 {
		return nil, fmt.Errorf("%w: usuario_id inválido", ErrValidacion)
	}
	return s.repo.GetByUsuarioID(ctx, usuarioID)
}
