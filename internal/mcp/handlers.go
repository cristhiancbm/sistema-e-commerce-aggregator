package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"sistema-e-commerce-aggregator/internal/catalogo"
	"sistema-e-commerce-aggregator/internal/ordenes"
	"sistema-e-commerce-aggregator/internal/usuarios"
)

// toolBuscarProductos busca productos por palabra clave, tienda o presupuesto máximo.
func (s *Server) toolBuscarProductos(ctx context.Context, args json.RawMessage) (any, error) {
	var in struct {
		Q         string  `json:"q"`
		Tienda    string  `json:"tienda"`
		PrecioMax float64 `json:"precio_max"`
	}
	if len(args) > 0 {
		if err := json.Unmarshal(args, &in); err != nil {
			return nil, fmt.Errorf("argumentos inválidos: %w", err)
		}
	}

	productos, err := s.catalogoRepo.GetAll(ctx, catalogo.FiltrosCatalogo{
		Q:         in.Q,
		Tienda:    in.Tienda,
		PrecioMax: in.PrecioMax,
	})
	if err != nil {
		return nil, err
	}

	// Respuesta acotada a los campos solicitados.
	type productoRes struct {
		ID     int64   `json:"id"`
		Nombre string  `json:"nombre"`
		Tienda string  `json:"tienda"`
		Precio float64 `json:"precio"`
		Stock  int     `json:"stock"`
	}
	out := make([]productoRes, 0, len(productos))
	for _, p := range productos {
		out = append(out, productoRes{ID: p.ID, Nombre: p.Nombre, Tienda: p.Tienda, Precio: p.Precio, Stock: p.Stock})
	}
	return map[string]any{"total": len(out), "productos": out}, nil
}

// toolCompararPrecios compara precios y disponibilidad entre tiendas para un término.
func (s *Server) toolCompararPrecios(ctx context.Context, args json.RawMessage) (any, error) {
	var in struct {
		Termino string `json:"termino"`
	}
	if err := json.Unmarshal(args, &in); err != nil {
		return nil, fmt.Errorf("argumentos inválidos: %w", err)
	}
	in.Termino = strings.TrimSpace(in.Termino)
	if in.Termino == "" {
		return nil, fmt.Errorf("el término es obligatorio")
	}

	productos, err := s.catalogoRepo.GetAll(ctx, catalogo.FiltrosCatalogo{Q: in.Termino})
	if err != nil {
		return nil, err
	}

	type comparacion struct {
		ID         int64   `json:"id"`
		Nombre     string  `json:"nombre"`
		SKU        string  `json:"sku"`
		Tienda     string  `json:"tienda"`
		Precio     float64 `json:"precio"`
		Stock      int     `json:"stock"`
		Disponible bool    `json:"disponible"`
	}
	out := make([]comparacion, 0, len(productos))
	for _, p := range productos {
		out = append(out, comparacion{ID: p.ID, Nombre: p.Nombre, SKU: p.SKU, Tienda: p.Tienda, Precio: p.Precio, Stock: p.Stock, Disponible: p.Disponible})
	}

	return map[string]any{
		"termino":      in.Termino,
		"total":        len(out),
		"comparacion":  out,
		"observacion":  "Compara el mismo producto por SKU/nombre entre tiendas para identificar mejor precio y disponibilidad.",
	}, nil
}

// toolConsultarUsuario obtiene datos básicos, estado y saldo de un usuario por ID o correo.
func (s *Server) toolConsultarUsuario(ctx context.Context, args json.RawMessage) (any, error) {
	var in struct {
		UsuarioID int64  `json:"usuario_id"`
		Correo    string `json:"correo"`
	}
	if err := json.Unmarshal(args, &in); err != nil {
		return nil, fmt.Errorf("argumentos inválidos: %w", err)
	}

	in.Correo = strings.TrimSpace(in.Correo)
	if in.UsuarioID <= 0 && in.Correo == "" {
		return nil, fmt.Errorf("debes proporcionar usuario_id o correo")
	}

	var (
		u   usuarios.Usuario
		err error
	)
	if in.Correo != "" {
		u, err = s.usuariosRepo.GetByCorreo(in.Correo)
	} else {
		u, err = s.usuariosRepo.GetByID(in.UsuarioID)
	}
	if err != nil {
		return nil, err
	}

	estado := "inactivo"
	if u.Activo {
		estado = "activo"
	}
	return map[string]any{
		"id":     u.ID,
		"nombre": u.Nombre,
		"correo": u.Correo,
		"estado": estado,
		"activo": u.Activo,
		"saldo":  u.Saldo,
	}, nil
}

// toolCrearOrden crea una orden transaccional reutilizando la lógica del Módulo C.
func (s *Server) toolCrearOrden(ctx context.Context, args json.RawMessage) (any, error) {
	var req ordenes.CrearOrdenRequest
	if err := json.Unmarshal(args, &req); err != nil {
		return nil, fmt.Errorf("argumentos inválidos: %w", err)
	}

	// Delegamos en el servicio para respetar todas las validaciones y la transacción.
	resp, err := s.ordenesService.CrearOrden(ctx, req)
	if err != nil {
		return nil, err
	}
	return resp, nil
}

// resourceCatalogoEstado devuelve un resumen de solo lectura del catálogo.
func (s *Server) resourceCatalogoEstado(ctx context.Context) (any, error) {
	productos, err := s.catalogoRepo.GetAll(ctx, catalogo.FiltrosCatalogo{})
	if err != nil {
		return nil, err
	}

	porTienda := map[string]int{}
	disponibles := 0
	for _, p := range productos {
		porTienda[p.Tienda]++
		if p.Disponible {
			disponibles++
		}
	}

	return map[string]any{
		"total_productos":       len(productos),
		"productos_disponibles": disponibles,
		"productos_agotados":    len(productos) - disponibles,
		"productos_por_tienda":  porTienda,
	}, nil
}

// resourceOrdenesUsuario devuelve el historial de órdenes de un usuario.
func (s *Server) resourceOrdenesUsuario(ctx context.Context, idStr string) (any, error) {
	idStr = strings.TrimSpace(idStr)
	usuarioID, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil || usuarioID <= 0 {
		return nil, fmt.Errorf("usuario_id inválido en URI: %s", idStr)
	}

	ordenesUsuario, err := s.ordenesService.GetByUsuarioID(ctx, usuarioID)
	if err != nil {
		return nil, err
	}

	return map[string]any{
		"usuario_id": usuarioID,
		"total":      len(ordenesUsuario),
		"ordenes":    ordenesUsuario,
	}, nil
}
