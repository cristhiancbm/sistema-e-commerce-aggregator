package etl

// RawProduct representa el producto tal como se obtiene del DOM
// mediante parsing determinista (sin IA).
type RawProduct struct {
	SKU          string `json:"sku"`
	Nombre       string `json:"nombre"`
	Categoria   string `json:"categoria"`
	Precio      string `json:"precio"`
	Stock       string `json:"stock"`
	Descripcion string `json:"descripcion"`
	SourceURL    string `json:"url_origen"`
}

// NormalizedProduct es el producto ya limpio y normalizado
// para el pipeline ETL.
type NormalizedProduct struct {
	Tienda       string  `json:"tienda"`
	SKU          string  `json:"sku"`
	Nombre       string  `json:"nombre"`
	Categoria   string  `json:"categoria"`
	Precio       float64 `json:"precio"`
	Moneda       string  `json:"moneda"`
	Stock        int     `json:"stock"`
	Disponible   bool    `json:"disponible"`
	Descripcion string `json:"descripcion"`
	UrlOrigen   string `json:"url_origen"`
}

// UnifiedArtifact agrupa los productos normalizados de todas las tiendas.
type UnifiedArtifact struct {
	FechaGeneracion string                `json:"fecha_generacion"`
	Cantidad        int                   `json:"cantidad"`
	Productos       []NormalizedProduct `json:"productos"`
}
