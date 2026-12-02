package agente

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"sistema-e-commerce-aggregator/internal/llm"
	"sistema-e-commerce-aggregator/internal/mcp"
)

const maxIteraciones = 5

// ChatRequest es la solicitud entrante del asistente.
type ChatRequest struct {
	UsuarioID int64  `json:"usuario_id"`
	Mensaje   string `json:"mensaje"`
}

// ChatResponse es la respuesta del asistente para la UI.
type ChatResponse struct {
	Respuesta  string `json:"respuesta"`
	Fuente     string `json:"fuente"`
	Resultados []any  `json:"resultados,omitempty"`
}

// Service orquesta el agente LLM + herramientas MCP.
type Service struct {
	llmClient *llm.Client
	mcpServer *mcp.Server
}

// NewService crea un nuevo servicio de agente.
func NewService(llmClient *llm.Client, mcpServer *mcp.Server) *Service {
	return &Service{llmClient: llmClient, mcpServer: mcpServer}
}

// Responder procesa un mensaje del usuario usando LLM con tool calling sobre MCP.
func (s *Service) Responder(ctx context.Context, req ChatRequest) (ChatResponse, error) {
	mensaje := strings.TrimSpace(req.Mensaje)
	if mensaje == "" {
		return ChatResponse{Respuesta: "Por favor escribe una consulta sobre productos, precios o recomendaciones.", Fuente: "agente"}, nil
	}

	// Si no hay LLM configurado, damos respaldo amigable sin romper la UI.
	if !s.llmClient.HasAPIKey() {
		return ChatResponse{
			Respuesta: "El asistente LLM no está configurado (falta LLM_API_KEY en .env). Configura LLM_BASE_URL, LLM_API_KEY y LLM_MODEL para habilitar respuestas inteligentes con herramientas MCP.",
			Fuente:    "agente-sin-llm",
		}, nil
	}

	tools := s.obtenerToolsLLM()
	systemPrompt := construirSystemPrompt(req.UsuarioID)

	messages := []llm.Message{
		{Role: "system", Content: systemPrompt},
		{Role: "user", Content: mensaje},
	}

	// Contexto con timeout para evitar bloqueos largos en llamadas externas.
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()

	for i := 0; i < maxIteraciones; i++ {
		msg, err := s.llmClient.Chat(ctx, messages, tools)
		if err != nil {
			return ChatResponse{}, fmt.Errorf("error consultando LLM: %w", err)
		}

		// Si el modelo no pidió tools, devolvemos la respuesta final.
		if len(msg.ToolCalls) == 0 {
			contenido := strings.TrimSpace(msg.Content)
			if contenido == "" {
				contenido = "No pude generar una respuesta clara. Intenta reformular tu consulta."
			}
			return ChatResponse{Respuesta: limpiarMarkdown(contenido), Fuente: "agente-llm+mcp"}, nil
		}

		// Agregar mensaje del asistente con tool_calls al historial.
		messages = append(messages, msg)

		// Ejecutar cada tool call contra el MCP in-process.
		for _, tc := range msg.ToolCalls {
			resultado, err := s.ejecutarTool(ctx, tc)
			contenidoTool := resultado
			if err != nil {
				contenidoTool = fmt.Sprintf(`{"error":"%s"}`, escaparJSON(err.Error()))
			}
			messages = append(messages, llm.Message{
				Role:       "tool",
				ToolCallID: tc.ID,
				Name:       tc.Function.Name,
				Content:    contenidoTool,
			})
		}
	}

	return ChatResponse{
		Respuesta: "Alcancé el límite de pasos del asistente mientras consultaba herramientas. Por favor intenta una consulta más específica.",
		Fuente:    "agente-llm+mcp",
	}, nil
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

func (s *Service) ejecutarTool(ctx context.Context, tc llm.ToolCall) (string, error) {
	args := json.RawMessage(tc.Function.Arguments)
	if len(args) == 0 {
		args = json.RawMessage(`{}`)
	}

	// Validar que los argumentos sean JSON válido.
	var tmp any
	if err := json.Unmarshal(args, &tmp); err != nil {
		return "", fmt.Errorf("argumentos JSON inválidos para %s: %w", tc.Function.Name, err)
	}

	result, err := s.mcpServer.CallTool(ctx, tc.Function.Name, args)
	if err != nil {
		return "", err
	}

	b, err := json.Marshal(result)
	if err != nil {
		return "", fmt.Errorf("error serializando resultado de herramienta: %w", err)
	}
	return string(b), nil
}

func construirSystemPrompt(usuarioID int64) string {
	usuarioCtx := "desconocido (el usuario no fue identificado en la solicitud)"
	if usuarioID > 0 {
		usuarioCtx = fmt.Sprintf("%d", usuarioID)
	}

	return fmt.Sprintf(`Eres un asistente de compras del E-Commerce Aggregator. Respondes en español, de forma clara y útil.

Usuario activo en contexto: %s.

REGLAS OBLIGATORIAS:
1. Antes de crear una orden, verifica SIEMPRE el estado y saldo del usuario con la herramienta consultar_usuario. Si no conoces el usuario, pide su correo electrónico (no pidas ID) y consúltalo por correo.
2. Usa herramientas reales para consultar catálogo, comparar precios y disponibilidad. NUNCA inventes precios, stock ni datos de productos.
3. Si el usuario quiere comprar, valida restricciones de negocio antes de confirmar: usuario debe existir y estar activo, debe tener saldo suficiente, y el producto debe tener stock suficiente.
4. Para comparar opciones entre tiendas, usa comparar_precios o buscar_productos según corresponda.
5. Solo ejecuta crear_orden cuando el usuario haya pedido explícitamente confirmar/realizar la compra y tengas la información necesaria (usuario_id e items con producto_id y cantidad). Si identificaste al usuario por correo, usa el usuario_id obtenido en consultar_usuario.
6. Si falta información, pide aclaración concreta.
7. Cuando ejecutes herramientas, explica el resultado de forma comprensible para el usuario final.`, usuarioCtx)
}

func escaparJSON(s string) string {
	b, _ := json.Marshal(s)
	// json.Marshal agrega comillas; quitarlas para insertar como valor de string ya entre comillas.
	if len(b) >= 2 {
		return string(b[1 : len(b)-1])
	}
	return s
}

func limpiarMarkdown(s string) string {
	// La UI muestra texto plano; quitamos marcadores markdown comunes.
	s = strings.ReplaceAll(s, "**", "")
	s = strings.ReplaceAll(s, "__", "")
	return s
}
