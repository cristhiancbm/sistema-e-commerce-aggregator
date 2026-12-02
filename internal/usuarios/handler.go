package usuarios

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
)

// Handler maneja las solicitudes HTTP del módulo de usuarios.
type Handler struct {
	service *Service
}

// NewHandler crea un nuevo handler de usuarios.
func NewHandler(service *Service) *Handler {
	return &Handler{service: service}
}

// RegisterRoutes registra las rutas REST de usuarios en el mux.
func (h *Handler) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/usuarios", h.Create)
	mux.HandleFunc("GET /api/usuarios", h.GetAll)
	mux.HandleFunc("GET /api/usuarios/{id}", h.GetByID)
	mux.HandleFunc("PUT /api/usuarios/{id}", h.Update)
	mux.HandleFunc("DELETE /api/usuarios/{id}", h.Delete)
}

// Create maneja POST /api/usuarios.
func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	var req CrearUsuarioRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "json inválido")
		return
	}

	usuario, err := h.service.Create(req)
	if err != nil {
		writeServiceError(w, err)
		return
	}

	writeJSON(w, http.StatusCreated, usuario)
}

// GetAll maneja GET /api/usuarios.
func (h *Handler) GetAll(w http.ResponseWriter, r *http.Request) {
	usuarios, err := h.service.GetAll()
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, usuarios)
}

// GetByID maneja GET /api/usuarios/{id}.
func (h *Handler) GetByID(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(w, r)
	if !ok {
		return
	}

	usuario, err := h.service.GetByID(id)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, usuario)
}

// Update maneja PUT /api/usuarios/{id}.
func (h *Handler) Update(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(w, r)
	if !ok {
		return
	}

	var req ActualizarUsuarioRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "json inválido")
		return
	}

	usuario, err := h.service.Update(id, req)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, usuario)
}

// Delete maneja DELETE /api/usuarios/{id}.
func (h *Handler) Delete(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(w, r)
	if !ok {
		return
	}

	if err := h.service.Delete(id); err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{
		"message": "usuario desactivado correctamente",
	})
}

func parseID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	idStr := r.PathValue("id")
	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil || id <= 0 {
		writeError(w, http.StatusBadRequest, "id inválido")
		return 0, false
	}
	return id, true
}

func writeServiceError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrValidacion):
		writeError(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, ErrUsuarioNoEncontrado):
		writeError(w, http.StatusNotFound, err.Error())
	case errors.Is(err, ErrCorreoDuplicado):
		writeError(w, http.StatusConflict, err.Error())
	case errors.Is(err, ErrUsuarioConOrdenes):
		writeError(w, http.StatusConflict, err.Error())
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
