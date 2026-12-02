package asistente

import (
	"encoding/json"
	"net/http"

	"sistema-e-commerce-aggregator/internal/agente"
)

// Handler maneja las solicitudes HTTP del asistente de compras.
type Handler struct {
	agente *agente.Service
}

// NewHandler crea un nuevo handler de asistente respaldado por el agente LLM+MCP.
func NewHandler(agenteService *agente.Service) *Handler {
	return &Handler{agente: agenteService}
}

// RegisterRoutes registra las rutas del asistente.
func (h *Handler) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/asistente", h.Chat)
	mux.HandleFunc("POST /api/chat", h.Chat) // alias
}

// Chat maneja POST /api/asistente.
func (h *Handler) Chat(w http.ResponseWriter, r *http.Request) {
	var req agente.ChatRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "json inválido"})
		return
	}

	resp, err := h.agente.Responder(r.Context(), req)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "error al procesar la consulta: " + err.Error()})
		return
	}

	writeJSON(w, http.StatusOK, resp)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
