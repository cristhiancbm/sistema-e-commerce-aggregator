package asistente

// ChatRequest representa la solicitud del chat al asistente.
type ChatRequest struct {
	UsuarioID int64  `json:"usuario_id"`
	Mensaje   string `json:"mensaje"`
}

// ChatResponse representa la respuesta del asistente.
type ChatResponse struct {
	Respuesta string           `json:"respuesta"`
	Fuente    string           `json:"fuente"`
	Resultados []ProductoResumen `json:"resultados,omitempty"`
}

// ProductoResumen es un resumen de producto para la respuesta del asistente.
type ProductoResumen struct {
	ID     int64   `json:"id"`
	Nombre string  `json:"nombre"`
	Tienda string  `json:"tienda"`
	Precio float64 `json:"precio"`
	Stock  int     `json:"stock"`
}
