package agente

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
)

// Handler expone el endpoint conversacional del agente.
type Handler struct {
	service *Service
}

// NewHandler crea un nuevo handler del agente.
func NewHandler(service *Service) *Handler {
	return &Handler{service: service}
}

// RegisterRoutes registra las rutas del chat/agente.
func (h *Handler) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/chat", h.Chat)
	mux.HandleFunc("POST /api/asistente", h.Chat) // compatibilidad con UI existente
	mux.HandleFunc("DELETE /api/chat/{usuario_id}", h.ClearHistory)
}

// Chat maneja POST /api/chat y POST /api/asistente.
func (h *Handler) Chat(w http.ResponseWriter, r *http.Request) {
	var req ChatRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "json inválido"})
		return
	}

	resp, err := h.service.Responder(r.Context(), req)
	if err != nil {
		switch {
		case errors.Is(err, ErrUsuarioRequerido), errors.Is(err, ErrMensajeRequerido):
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		case errors.Is(err, ErrUsuarioNoEncontrado):
			writeJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
		default:
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "error al procesar la consulta: " + err.Error()})
		}
		return
	}

	writeJSON(w, http.StatusOK, resp)
}

// ClearHistory maneja DELETE /api/chat/{usuario_id}.
func (h *Handler) ClearHistory(w http.ResponseWriter, r *http.Request) {
	idStr := r.PathValue("usuario_id")
	usuarioID, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil || usuarioID <= 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "usuario_id inválido"})
		return
	}
	h.service.ClearHistory(usuarioID)
	writeJSON(w, http.StatusOK, map[string]any{"message": "historial limpiado", "usuario_id": usuarioID})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
