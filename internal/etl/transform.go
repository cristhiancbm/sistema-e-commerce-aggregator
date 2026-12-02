package etl

import (
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var pricePattern = regexp.MustCompile(`[^0-9.,-]`)

// NormalizeAll normaliza la lista de productos crudos.
func NormalizeAll(raws []RawProduct) []NormalizedProduct {
	products := make([]NormalizedProduct, 0, len(raws))
	for _, r := range raws {
		products = append(products, Normalize(r))
	}
	return products
}

// Normalize recibe un producto crudo y devuelve el producto normalizado.
func Normalize(raw RawProduct) NormalizedProduct {
	sourceURL := strings.TrimSpace(raw.SourceURL)
	stockQty := ParseStockQuantity(raw.Stock)
	return NormalizedProduct{
		Tienda:      StoreFromURL(sourceURL),
		SKU:         CleanText(raw.SKU),
		Nombre:      CleanText(raw.Nombre),
		Categoria:   NormalizeCategory(raw.Categoria),
		Precio:      ParsePrice(raw.Precio),
		Moneda:      DetectCurrency(raw.Precio),
		Stock:       stockQty,
		Disponible:  stockQty > 0,
		Descripcion: CleanText(raw.Descripcion),
		UrlOrigen:   sourceURL,
	}
}

// StoreFromURL determina la tienda (store key) a partir de la URL origen.
func StoreFromURL(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil {
		return "unknown"
	}
	path := strings.Trim(u.Path, "/")
	if path == "" {
		return u.Host
	}
	return path
}

// CleanText normaliza espacios y trim de textos.
func CleanText(s string) string {
	return strings.Join(strings.Fields(strings.TrimSpace(s)), " ")
}

// NormalizeCategory estandariza la categoría.
func NormalizeCategory(s string) string {
	c := CleanText(s)
	c = strings.ToLower(c)
	return strings.Trim(c, "-_ ")
}

// ParsePrice normaliza precios con distintas monedas y formatos a float64.
func ParsePrice(raw string) float64 {
	s := CleanText(raw)
	s = strings.ToUpper(s)
	s = pricePattern.ReplaceAllString(s, "")
	if s == "" {
		return 0
	}

	hasComma := strings.Contains(s, ",")
	hasDot := strings.Contains(s, ".")
	if hasComma && hasDot {
		lastComma := strings.LastIndex(s, ",")
		lastDot := strings.LastIndex(s, ".")
		if lastComma > lastDot {
			// Formato tipo 13.000,00 -> coma decimal, punto miles
			s = strings.ReplaceAll(s, ".", "")
			s = strings.ReplaceAll(s, ",", ".")
		} else {
			// Formato tipo 1,299.00 -> punto decimal, coma miles
			s = strings.ReplaceAll(s, ",", "")
		}
	} else if hasComma {
		// Solo coma: tratar como decimal
		s = strings.ReplaceAll(s, ",", ".")
	}

	f, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0
	}
	return f
}

// DetectCurrency intenta detectar la moneda a partir del texto del precio.
func DetectCurrency(raw string) string {
	s := strings.ToUpper(CleanText(raw))
	for _, cur := range []string{"USD", "EUR", "BOV", "VES", "BS", "$", "€", "£", "GBP"} {
		if strings.Contains(s, cur) {
			return cur
		}
	}
	return "USD"
}

// IsAvailable determina si un producto tiene stock disponible.
func IsAvailable(stock string) bool {
	return ParseStockQuantity(stock) > 0
}

// ParseStockQuantity extrae la cantidad numérica de stock desde el texto.
func ParseStockQuantity(stock string) int {
	re := regexp.MustCompile(`[0-9]+`)
	match := re.FindString(stock)
	if match == "" {
		return 0
	}
	qty, err := strconv.Atoi(match)
	if err != nil {
		return 0
	}
	return qty
}

// WriteUnifiedJSON genera el JSON unificado y normalizado.
func WriteUnifiedJSON(path string, products []NormalizedProduct) error {
	artifact := UnifiedArtifact{
		FechaGeneracion: time.Now().UTC().Format(time.RFC3339),
		Cantidad:        len(products),
		Productos:       products,
	}

	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return fmt.Errorf("creando directorio del JSON: %w", err)
	}

	data, err := json.MarshalIndent(artifact, "", "  ")
	if err != nil {
		return fmt.Errorf("generando JSON unificado: %w", err)
	}
	if err := os.WriteFile(path, data, 0644); err != nil {
		return fmt.Errorf("escribiendo JSON unificado: %w", err)
	}

	return nil
}
