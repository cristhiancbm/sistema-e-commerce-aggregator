package catalogo

import (
	"encoding/json"
	"net/http"
)

// Handler maneja las solicitudes HTTP del catálogo consolidado.
type Handler struct {
	repo *Repository
}

// NewHandler crea un nuevo handler de catálogo.
func NewHandler(repo *Repository) *Handler {
	return &Handler{repo: repo}
}

// RegisterRoutes registra las rutas del catálogo.
func (h *Handler) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/catalogo", h.GetAll)
}

// GetAll maneja GET /api/catalogo con filtros opcionales q, tienda y categoria.
func (h *Handler) GetAll(w http.ResponseWriter, r *http.Request) {
	filtros := FiltrosCatalogo{
		Q:         r.URL.Query().Get("q"),
		Tienda:    r.URL.Query().Get("tienda"),
		Categoria: r.URL.Query().Get("categoria"),
	}

	productos, err := h.repo.GetAll(r.Context(), filtros)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "error al consultar catálogo"})
		return
	}

	writeJSON(w, http.StatusOK, productos)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
