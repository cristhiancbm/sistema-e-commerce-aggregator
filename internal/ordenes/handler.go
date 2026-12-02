package ordenes

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
)

// Handler maneja las solicitudes HTTP del módulo de órdenes.
type Handler struct {
	service *Service
}

// NewHandler crea un nuevo handler de órdenes.
func NewHandler(service *Service) *Handler {
	return &Handler{service: service}
}

// RegisterRoutes registra las rutas REST de órdenes.
func (h *Handler) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/ordenes", h.Create)
	mux.HandleFunc("GET /api/ordenes", h.GetAll)
	mux.HandleFunc("GET /api/ordenes/{id}", h.GetByID)
}

// Create maneja POST /api/ordenes.
func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	var req CrearOrdenRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "json inválido")
		return
	}

	resp, err := h.service.CrearOrden(r.Context(), req)
	if err != nil {
		writeServiceError(w, err)
		return
	}

	writeJSON(w, http.StatusCreated, resp)
}

// GetAll maneja GET /api/ordenes.
func (h *Handler) GetAll(w http.ResponseWriter, r *http.Request) {
	ordenes, err := h.service.GetAll(r.Context())
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, ordenes)
}

// GetByID maneja GET /api/ordenes/{id}.
func (h *Handler) GetByID(w http.ResponseWriter, r *http.Request) {
	idStr := r.PathValue("id")
	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil || id <= 0 {
		writeError(w, http.StatusBadRequest, "id inválido")
		return
	}

	orden, err := h.service.GetByID(r.Context(), id)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, orden)
}

func writeServiceError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrValidacion):
		writeError(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, ErrUsuarioNoEncontrado), errors.Is(err, ErrProductoNoEncontrado), errors.Is(err, ErrOrdenNoEncontrada):
		writeError(w, http.StatusNotFound, err.Error())
	case errors.Is(err, ErrUsuarioInactivo), errors.Is(err, ErrStockInsuficiente), errors.Is(err, ErrSaldoInsuficiente):
		writeError(w, http.StatusUnprocessableEntity, err.Error())
	default:
		writeError(w, http.StatusInternalServerError, "error interno del servidor")
	}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}
