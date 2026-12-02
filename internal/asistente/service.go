package asistente

import (
	"context"
	"fmt"
	"strings"
)

// Service implementa la lógica base del asistente de compras.
// Actualmente usa búsqueda por palabras clave sobre el catálogo;
// está listo para conectarse al agente/MCP del Módulo D.
type Service struct {
	repo *Repository
}

// NewService crea un nuevo servicio de asistente.
func NewService(repo *Repository) *Service {
	return &Service{repo: repo}
}

// Responder procesa un mensaje y retorna una respuesta basada en el catálogo.
func (s *Service) Responder(ctx context.Context, req ChatRequest) (ChatResponse, error) {
	mensaje := strings.TrimSpace(req.Mensaje)
	if mensaje == "" {
		return ChatResponse{Respuesta: "Por favor escribe una consulta sobre productos, precios o recomendaciones.", Fuente: "asistente-base"}, nil
	}

	keywords := extraerKeywords(mensaje)
	productos, err := s.repo.BuscarProductos(ctx, keywords)
	if err != nil {
		return ChatResponse{}, fmt.Errorf("error buscando productos: %w", err)
	}

	if len(productos) == 0 {
		return ChatResponse{
			Respuesta: "No encontré productos relacionados con tu consulta. Prueba con palabras como 'laptop', 'hogar', 'deportes', 'libros' o 'ropa'.",
			Fuente:    "asistente-base",
		}, nil
	}

	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("Encontré %d producto(s) relacionados con tu consulta:\n", len(productos)))
	limite := len(productos)
	if limite > 5 {
		limite = 5
	}
	for i := 0; i < limite; i++ {
		p := productos[i]
		sb.WriteString(fmt.Sprintf("- %s (%s) - $%.2f | stock: %d\n", p.Nombre, p.Tienda, p.Precio, p.Stock))
	}
	if len(productos) > 5 {
		sb.WriteString(fmt.Sprintf("... y %d más.", len(productos)-5))
	}

	return ChatResponse{Respuesta: sb.String(), Fuente: "asistente-base", Resultados: productos}, nil
}

func extraerKeywords(mensaje string) []string {
	stopWords := map[string]bool{
		"el": true, "la": true, "los": true, "las": true, "un": true, "una": true,
		"de": true, "del": true, "y": true, "o": true, "a": true, "en": true,
		"que": true, "con": true, "por": true, "para": true, "mi": true, "su": true,
		"es": true, "me": true, "quiero": true, "busco": true, "necesito": true,
		"hay": true, "tienes": true, "mostrar": true, "ver": true, "dame": true,
		"cual": true, "cuales": true, "precio": true, "barato": true, "barata": true,
		"mejor": true, "recomienda": true, "recomendacion": true, "comprar": true,
	}
	parts := strings.Fields(strings.ToLower(mensaje))
	var kws []string
	seen := map[string]bool{}
	for _, p := range parts {
		p = strings.Trim(p, ".,;:!?()[]{}\"'")
		if len(p) < 3 || stopWords[p] || seen[p] {
			continue
		}
		seen[p] = true
		kws = append(kws, p)
	}
	if len(kws) == 0 {
		for _, p := range parts {
			p = strings.Trim(p, ".,;:!?()[]{}\"'")
			if len(p) >= 3 && !seen[p] {
				seen[p] = true
				kws = append(kws, p)
			}
		}
	}
	if len(kws) > 5 {
		kws = kws[:5]
	}
	return kws
}
