package agente

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"sistema-e-commerce-aggregator/internal/llm"
	"sistema-e-commerce-aggregator/internal/mcp"
	"sistema-e-commerce-aggregator/internal/usuarios"
)

const (
	maxIteraciones   = 5
	maxHistorialMsgs = 12
)

var (
	// ErrUsuarioRequerido indica que falta usuario_id o es inválido.
	ErrUsuarioRequerido = errors.New("se requiere un usuario identificado (usuario_id)")
	// ErrMensajeRequerido indica que el mensaje está vacío.
	ErrMensajeRequerido = errors.New("el mensaje es obligatorio")
	// ErrUsuarioNoEncontrado indica que el usuario no existe en BD.
	ErrUsuarioNoEncontrado = errors.New("usuario no encontrado")
)

// ChatRequest es la solicitud entrante del asistente conversacional.
type ChatRequest struct {
	UsuarioID          int64  `json:"usuario_id"`
	Mensaje            string `json:"mensaje"`
	ReiniciarHistorial bool   `json:"reiniciar_historial,omitempty"`
}

// UsuarioResumen expone datos básicos del usuario en la respuesta.
type UsuarioResumen struct {
	ID     int64   `json:"id"`
	Nombre string  `json:"nombre"`
	Activo bool    `json:"activo"`
	Saldo  float64 `json:"saldo"`
}

// ChatResponse es la respuesta del asistente para la UI/API.
type ChatResponse struct {
	Respuesta            string          `json:"respuesta"`
	Usuario              *UsuarioResumen `json:"usuario,omitempty"`
	HerramientasUsadas   []string        `json:"herramientas_usadas,omitempty"`
	OrdenCreada          any             `json:"orden_creada,omitempty"`
	ValidacionesFallidas []string        `json:"validaciones_fallidas,omitempty"`
	Fuente               string          `json:"fuente,omitempty"`
}

// Service orquesta el agente LLM + herramientas MCP con memoria por usuario.
type Service struct {
	llmClient      *llm.Client
	mcpServer      *mcp.Server
	usuariosRepo   *usuarios.Repository
	memory         *Memory
	validator      *OrderValidator
	currencySymbol string
}

// NewService crea un nuevo servicio de agente.
func NewService(llmClient *llm.Client, mcpServer *mcp.Server, usuariosRepo *usuarios.Repository, db *sql.DB, currencySymbol string) *Service {
	if strings.TrimSpace(currencySymbol) == "" {
		currencySymbol = "Bs"
	}
	return &Service{
		llmClient:      llmClient,
		mcpServer:      mcpServer,
		usuariosRepo:   usuariosRepo,
		memory:         NewMemory(maxHistorialMsgs),
		validator:      NewOrderValidator(DBUsuarioReader{DB: db}, DBProductoReader{DB: db}),
		currencySymbol: currencySymbol,
	}
}

// ClearHistory elimina el historial conversacional de un usuario.
func (s *Service) ClearHistory(usuarioID int64) {
	s.memory.Clear(usuarioID)
}

// Responder procesa un mensaje del usuario usando LLM con tool calling sobre MCP.
func (s *Service) Responder(ctx context.Context, req ChatRequest) (ChatResponse, error) {
	if req.UsuarioID <= 0 {
		return ChatResponse{}, ErrUsuarioRequerido
	}
	mensaje := strings.TrimSpace(req.Mensaje)
	if mensaje == "" {
		return ChatResponse{}, ErrMensajeRequerido
	}

	u, err := s.usuariosRepo.GetByID(req.UsuarioID)
	if err != nil {
		if errors.Is(err, usuarios.ErrUsuarioNoEncontrado) {
			return ChatResponse{}, ErrUsuarioNoEncontrado
		}
		return ChatResponse{}, fmt.Errorf("error consultando usuario: %w", err)
	}

	if req.ReiniciarHistorial {
		s.memory.Clear(req.UsuarioID)
	}

	usuarioResumen := toUsuarioResumen(u)

	if !s.llmClient.HasAPIKey() {
		resp := ChatResponse{
			Respuesta: "El asistente LLM no está configurado (falta LLM_API_KEY en .env). Configura LLM_BASE_URL, LLM_API_KEY y LLM_MODEL para habilitar respuestas inteligentes con herramientas MCP.",
			Usuario:   &usuarioResumen,
			Fuente:    "agente-sin-llm",
		}
		s.memory.Append(req.UsuarioID, llm.Message{Role: "user", Content: mensaje}, llm.Message{Role: "assistant", Content: resp.Respuesta})
		return resp, nil
	}

	tools := s.obtenerToolsLLM()
	systemPrompt := construirSystemPrompt(u, s.currencySymbol)
	historial := s.memory.Get(req.UsuarioID)

	messages := make([]llm.Message, 0, 2+len(historial)+2)
	messages = append(messages, llm.Message{Role: "system", Content: systemPrompt})
	messages = append(messages, historial...)
	messages = append(messages, llm.Message{Role: "user", Content: mensaje})

	ctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()

	herramientasUsadas := []string{}
	toolsSet := map[string]bool{}
	validacionesFallidas := []string{}
	var ordenCreada any

	for i := 0; i < maxIteraciones; i++ {
		msg, err := s.llmClient.Chat(ctx, messages, tools)
		if err != nil {
			return ChatResponse{}, fmt.Errorf("error consultando LLM: %w", err)
		}

		if len(msg.ToolCalls) == 0 {
			contenido := strings.TrimSpace(msg.Content)
			if contenido == "" {
				contenido = "No pude generar una respuesta clara. Intenta reformular tu consulta."
			}
			contenido = limpiarMarkdown(contenido)

			usuarioActual := usuarioResumen
			if uAct, errAct := s.usuariosRepo.GetByID(req.UsuarioID); errAct == nil {
				usuarioActual = toUsuarioResumen(uAct)
			}

			s.memory.Append(req.UsuarioID,
				llm.Message{Role: "user", Content: mensaje},
				llm.Message{Role: "assistant", Content: contenido},
			)

			return ChatResponse{
				Respuesta:            contenido,
				Usuario:              &usuarioActual,
				HerramientasUsadas:   herramientasUsadas,
				OrdenCreada:          ordenCreada,
				ValidacionesFallidas: validacionesFallidas,
				Fuente:               "agente-llm+mcp",
			}, nil
		}

		messages = append(messages, msg)

		for _, tc := range msg.ToolCalls {
			if !toolsSet[tc.Function.Name] {
				toolsSet[tc.Function.Name] = true
				herramientasUsadas = append(herramientasUsadas, tc.Function.Name)
			}

			contenidoTool, creada, codigosFallidos, errTool := s.ejecutarToolConValidacion(ctx, tc)
			if errTool != nil {
				contenidoTool = fmt.Sprintf(`{"error":"%s"}`, escaparJSON(errTool.Error()))
			}
			if len(codigosFallidos) > 0 {
				validacionesFallidas = append(validacionesFallidas, codigosFallidos...)
			}
			if creada != nil {
				ordenCreada = creada
			}

			messages = append(messages, llm.Message{
				Role:       "tool",
				ToolCallID: tc.ID,
				Name:       tc.Function.Name,
				Content:    contenidoTool,
			})
		}
	}

	usuarioActual := usuarioResumen
	if uAct, errAct := s.usuariosRepo.GetByID(req.UsuarioID); errAct == nil {
		usuarioActual = toUsuarioResumen(uAct)
	}
	resp := ChatResponse{
		Respuesta:            "Alcancé el límite de pasos del asistente mientras consultaba herramientas. Por favor intenta una consulta más específica.",
		Usuario:              &usuarioActual,
		HerramientasUsadas:   herramientasUsadas,
		OrdenCreada:          ordenCreada,
		ValidacionesFallidas: validacionesFallidas,
		Fuente:               "agente-llm+mcp",
	}
	s.memory.Append(req.UsuarioID, llm.Message{Role: "user", Content: mensaje}, llm.Message{Role: "assistant", Content: resp.Respuesta})
	return resp, nil
}

func (s *Service) obtenerToolsLLM() []llm.Tool {
	mcpTools := s.mcpServer.ListTools()
	out := make([]llm.Tool, 0, len(mcpTools))
	for _, t := range mcpTools {
		out = append(out, llm.Tool{
			Type: "function",
			Function: llm.ToolFunction{
				Name:        t.Name,
				Description: t.Description,
				Parameters:  t.InputSchema,
			},
		})
	}
	return out
}

func (s *Service) ejecutarToolConValidacion(ctx context.Context, tc llm.ToolCall) (contenido string, ordenCreada any, validacionesFallidas []string, err error) {
	args := json.RawMessage(tc.Function.Arguments)
	if len(args) == 0 {
		args = json.RawMessage(`{}`)
	}
	var tmp any
	if err := json.Unmarshal(args, &tmp); err != nil {
		return "", nil, nil, fmt.Errorf("argumentos JSON inválidos para %s: %w", tc.Function.Name, err)
	}

	// Interceptar crear_orden para validación previa de reglas de negocio.
	if tc.Function.Name == "crear_orden" {
		var req CrearOrdenValida
		if err := json.Unmarshal(args, &req); err != nil {
			return "", nil, nil, fmt.Errorf("argumentos inválidos para crear_orden: %w", err)
		}

		res, consolidados, errVal := s.validator.ValidarCrearOrden(ctx, req)
		if errVal != nil {
			return "", nil, nil, errVal
		}
		if !res.Permitido {
			b, _ := json.Marshal(res)
			return string(b), nil, []string{res.CodigoError}, nil
		}

		// Ejecutar con ítems consolidados.
		req.Items = consolidados
		argsConsolidados, err := json.Marshal(req)
		if err != nil {
			return "", nil, nil, fmt.Errorf("error serializando orden consolidada: %w", err)
		}
		args = argsConsolidados
	}

	result, err := s.mcpServer.CallTool(ctx, tc.Function.Name, args)
	if err != nil {
		return "", nil, nil, err
	}
	b, err := json.Marshal(result)
	if err != nil {
		return "", nil, nil, fmt.Errorf("error serializando resultado de herramienta: %w", err)
	}

	if tc.Function.Name == "crear_orden" {
		ordenCreada = extraerOrdenCreada(string(b))
		if ordenCreada == nil {
			// Si la tool devolvió error de negocio, no lo marcamos como validación previa; ya fue ejecutado.
			// Pero dejamos evidencia si el cuerpo indica error.
			var m map[string]any
			if json.Unmarshal(b, &m) == nil {
				if _, ok := m["error"]; ok {
					// no-op: fallo en ejecución, no validación previa.
				}
			}
		}
	}
	return string(b), ordenCreada, nil, nil
}

func (s *Service) ejecutarTool(ctx context.Context, tc llm.ToolCall) (string, error) {
	contenido, _, _, err := s.ejecutarToolConValidacion(ctx, tc)
	return contenido, err
}

func construirSystemPrompt(u usuarios.Usuario, currencySymbol string) string {
	estado := "inactivo"
	if u.Activo {
		estado = "activo"
	}
	return fmt.Sprintf(`Eres un asistente de compras del E-Commerce Aggregator. Respondes en español, de forma clara y útil.

USUARIO IDENTIFICADO EN CONTEXTO:
- usuario_id: %d
- nombre: %s
- estado: %s
- saldo disponible: %s %.2f

REGLAS OBLIGATORIAS:
1. Antes de crear una orden, verifica SIEMPRE el estado y saldo actual del usuario con consultar_usuario (puedes usar usuario_id o correo).
2. Usa herramientas reales para consultar catálogo, comparar precios y disponibilidad. NUNCA inventes precios, stock ni datos de productos.
3. Compara precios del mismo producto/categoría entre las 5 tiendas usando comparar_precios y buscar_productos cuando sea útil.
4. Filtra opciones respetando estrictamente el presupuesto indicado por el usuario o su saldo disponible.
5. Valida restricciones de negocio antes de confirmar: usuario existente y activo, saldo suficiente, stock suficiente.
6. Puedes procesar compras de uno o varios artículos en una sola orden transaccional (crear_orden). Al confirmar una compra, resume claramente: productos, cantidades, tienda, total descontado y saldo restante.
7. Solo ejecuta crear_orden cuando el usuario haya pedido explícitamente confirmar/realizar la compra y tengas la información necesaria.
8. Si crear_orden retorna un bloqueo con "permitido": false o un error, NO confirmes la compra. Explica el motivo con el detalle recibido y sugiere alternativas reales (reducir unidades, elegir otro producto dentro del presupuesto, etc.).
9. TERMINANTEMENTE PROHIBIDO confirmar o inventar un número de orden si crear_orden no retornó éxito (ok: true / orden creada exitosamente).
10. Si falta información, pide aclaración concreta.
11. Cuando ejecutes herramientas, explica el resultado de forma comprensible para el usuario final.
12. Muestra SIEMPRE los montos con la moneda "%s" (ejemplo: %s 79.99). Nunca uses "$" ni otra moneda.`, u.ID, u.Nombre, estado, currencySymbol, u.Saldo, currencySymbol, currencySymbol)
}

func toUsuarioResumen(u usuarios.Usuario) UsuarioResumen {
	return UsuarioResumen{ID: u.ID, Nombre: u.Nombre, Activo: u.Activo, Saldo: u.Saldo}
}

func extraerOrdenCreada(resultadoJSON string) any {
	var v any
	if err := json.Unmarshal([]byte(resultadoJSON), &v); err != nil {
		return map[string]any{"raw": resultadoJSON}
	}
	// Si la tool devolvió un error como mapa con "error", no marcar como orden creada.
	if m, ok := v.(map[string]any); ok {
		if _, hasErr := m["error"]; hasErr {
			return nil
		}
	}
	return v
}

func escaparJSON(s string) string {
	b, _ := json.Marshal(s)
	if len(b) >= 2 {
		return string(b[1 : len(b)-1])
	}
	return s
}

func limpiarMarkdown(s string) string {
	s = strings.ReplaceAll(s, "**", "")
	s = strings.ReplaceAll(s, "__", "")
	return s
}
