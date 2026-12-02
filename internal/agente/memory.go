package agente

import (
	"sync"

	"sistema-e-commerce-aggregator/internal/llm"
)

// Memory gestiona el historial conversacional por usuario de forma segura para concurrencia.
// Solo almacena mensajes conversacionales (user/assistant finales) para soportar consultas encadenadas.
type Memory struct {
	mu       sync.RWMutex
	sessions map[int64][]llm.Message
	max      int
}

// NewMemory crea un gestor de memoria con límite de mensajes por usuario.
func NewMemory(max int) *Memory {
	if max <= 0 {
		max = 12
	}
	return &Memory{
		sessions: make(map[int64][]llm.Message),
		max:      max,
	}
}

// Get retorna una copia del historial del usuario.
func (m *Memory) Get(usuarioID int64) []llm.Message {
	m.mu.RLock()
	defer m.mu.RUnlock()
	msgs := m.sessions[usuarioID]
	out := make([]llm.Message, len(msgs))
	copy(out, msgs)
	return out
}

// Append agrega mensajes al historial del usuario y recorta a los últimos max.
func (m *Memory) Append(usuarioID int64, msgs ...llm.Message) {
	m.mu.Lock()
	defer m.mu.Unlock()
	hist := append(m.sessions[usuarioID], msgs...)
	if len(hist) > m.max {
		hist = hist[len(hist)-m.max:]
	}
	// Evitar dejar un mensaje tool huérfano al inicio (defensivo).
	for len(hist) > 0 && hist[0].Role == "tool" {
		hist = hist[1:]
	}
	m.sessions[usuarioID] = hist
}

// Clear elimina el historial de un usuario.
func (m *Memory) Clear(usuarioID int64) {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.sessions, usuarioID)
}
