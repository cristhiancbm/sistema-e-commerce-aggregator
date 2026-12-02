package catalogo

// ProductoCatalogo representa un producto del catálogo consolidado.
type ProductoCatalogo struct {
	ID        int64   `json:"id"`
	Tienda    string  `json:"tienda"`
	SKU       string  `json:"sku"`
	Nombre    string  `json:"nombre"`
	Categoria string  `json:"categoria"`
	Precio    float64 `json:"precio"`
	Stock     int     `json:"stock"`
	Disponible bool   `json:"disponible"`
}
