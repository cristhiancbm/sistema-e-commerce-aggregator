package ordenes

import "time"

// Orden representa la cabecera de una orden de compra.
type Orden struct {
	ID        int64     `json:"id"`
	UsuarioID int64     `json:"usuario_id"`
	Total     float64   `json:"total"`
	Estado    string    `json:"estado"`
	CreatedAt time.Time `json:"created_at"`
}

// OrdenItem representa un ítem dentro de una orden.
type OrdenItem struct {
	ID             int64   `json:"id"`
	OrdenID        int64   `json:"orden_id"`
	ProductoID     int64   `json:"producto_id"`
	Cantidad       int     `json:"cantidad"`
	PrecioUnitario float64 `json:"precio_unitario"`
	Subtotal       float64 `json:"subtotal"`
}

// CrearOrdenItemRequest representa un ítem en la solicitud de creación de orden.
type CrearOrdenItemRequest struct {
	ProductoID int64 `json:"producto_id"`
	Cantidad   int   `json:"cantidad"`
}

// CrearOrdenRequest representa la solicitud para crear una orden de compra.
type CrearOrdenRequest struct {
	UsuarioID int64                   `json:"usuario_id"`
	Items     []CrearOrdenItemRequest `json:"items"`
}

// OrdenDetalleResponse representa el detalle completo de una orden.
type OrdenDetalleResponse struct {
	ID         int64       `json:"id"`
	UsuarioID  int64       `json:"usuario_id"`
	Total      float64     `json:"total"`
	Estado     string      `json:"estado"`
	CreatedAt  time.Time   `json:"created_at"`
	NuevoSaldo float64     `json:"nuevo_saldo,omitempty"`
	Items      []OrdenItem `json:"items"`
}
