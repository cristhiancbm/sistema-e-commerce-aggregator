package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// Message representa un mensaje en el formato OpenAI Chat Completions.
// Raw conserva el mensaje original para reenviar campos específicos del proveedor
// (por ejemplo thought_signature en Gemini) sin perderlos.
type Message struct {
	Role       string          `json:"role"`
	Content    string          `json:"content,omitempty"`
	ToolCalls  []ToolCall      `json:"tool_calls,omitempty"`
	ToolCallID string          `json:"tool_call_id,omitempty"`
	Name       string          `json:"name,omitempty"`
	Raw        json.RawMessage `json:"-"`
}

// MarshalJSON preserva el JSON original si está disponible.
func (m Message) MarshalJSON() ([]byte, error) {
	if len(m.Raw) > 0 {
		return m.Raw, nil
	}
	type alias Message
	return json.Marshal(alias(m))
}

// ToolCall representa una llamada a herramienta solicitada por el modelo.
type ToolCall struct {
	ID       string `json:"id"`
	Type     string `json:"type"`
	Function struct {
		Name      string `json:"name"`
		Arguments string `json:"arguments"`
	} `json:"function"`
}

// Tool define una herramienta en formato OpenAI.
type Tool struct {
	Type     string       `json:"type"`
	Function ToolFunction `json:"function"`
}

// ToolFunction describe la función expuesta al LLM.
type ToolFunction struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	Parameters  map[string]any `json:"parameters"`
}

// ChatRequest es el payload enviado a la API de Chat Completions.
type ChatRequest struct {
	Model    string    `json:"model"`
	Messages []Message `json:"messages"`
	Tools    []Tool    `json:"tools,omitempty"`
}

// ChatResponse es la respuesta mínima que necesitamos de la API.
type ChatResponse struct {
	Choices []struct {
		Message      Message `json:"message"`
		FinishReason string  `json:"finish_reason"`
	} `json:"choices"`
	Error *struct {
		Message string `json:"message"`
		Type    string `json:"type"`
	} `json:"error,omitempty"`
}

// Client es un cliente HTTP para APIs compatibles con OpenAI Chat Completions.
type Client struct {
	baseURL    string
	apiKey     string
	model      string
	httpClient *http.Client
}

// NewClient crea un cliente LLM con timeout por defecto.
func NewClient(baseURL, apiKey, model string) *Client {
	return &Client{
		baseURL: strings.TrimRight(baseURL, "/"),
		apiKey:  apiKey,
		model:   model,
		httpClient: &http.Client{
			Timeout: 30 * time.Second,
		},
	}
}

// HasAPIKey indica si hay una API key configurada.
func (c *Client) HasAPIKey() bool {
	return strings.TrimSpace(c.apiKey) != ""
}

// Chat envía una solicitud de chat completions y retorna el mensaje del asistente.
// Si no hay API key configurada, retorna una respuesta de respaldo amigable.
func (c *Client) Chat(ctx context.Context, messages []Message, tools []Tool) (Message, error) {
	if !c.HasAPIKey() {
		return Message{
			Role:    "assistant",
			Content: "El asistente LLM no está configurado en este momento (falta LLM_API_KEY). Puedo ayudarte con consultas básicas del catálogo desde la interfaz, pero para respuestas inteligentes configura una API key compatible con OpenAI en el archivo .env.",
		}, nil
	}

	payload := ChatRequest{
		Model:    c.model,
		Messages: messages,
	}
	if len(tools) > 0 {
		payload.Tools = tools
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return Message{}, fmt.Errorf("error serializando solicitud LLM: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/chat/completions", bytes.NewReader(body))
	if err != nil {
		return Message{}, fmt.Errorf("error creando solicitud LLM: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.apiKey)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return Message{}, fmt.Errorf("error llamando al LLM: %w", err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return Message{}, fmt.Errorf("error leyendo respuesta LLM: %w", err)
	}

	var chatResp ChatResponse
	if err := json.Unmarshal(respBody, &chatResp); err != nil {
		// Algunos proveedores/devueltos de error pueden venir con forma inesperada.
		var arr []map[string]any
		if errArr := json.Unmarshal(respBody, &arr); errArr == nil {
			if len(arr) > 0 {
				if e, ok := arr[0]["error"].(map[string]any); ok {
					if msg, ok := e["message"].(string); ok && msg != "" {
						return Message{}, fmt.Errorf("error API LLM: %s", msg)
					}
				}
			}
			return Message{}, fmt.Errorf("respuesta inesperada del LLM (array): %s", truncar(string(respBody), 500))
		}
		return Message{}, fmt.Errorf("error decodificando respuesta LLM: %w; cuerpo: %s", err, truncar(string(respBody), 500))
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		if chatResp.Error != nil && chatResp.Error.Message != "" {
			return Message{}, fmt.Errorf("error API LLM (%d): %s", resp.StatusCode, chatResp.Error.Message)
		}
		return Message{}, fmt.Errorf("error API LLM (%d): %s", resp.StatusCode, truncar(string(respBody), 500))
	}

	if chatResp.Error != nil && chatResp.Error.Message != "" {
		return Message{}, fmt.Errorf("error API LLM: %s", chatResp.Error.Message)
	}
	if len(chatResp.Choices) == 0 {
		return Message{}, fmt.Errorf("el LLM no retornó opciones de respuesta: %s", truncar(string(respBody), 500))
	}

	// Conservar el mensaje raw para preservar campos extra del proveedor.
	var rawResp struct {
		Choices []struct {
			Message json.RawMessage `json:"message"`
		} `json:"choices"`
	}
	msg := chatResp.Choices[0].Message
	if err := json.Unmarshal(respBody, &rawResp); err == nil && len(rawResp.Choices) > 0 && len(rawResp.Choices[0].Message) > 0 {
		msg.Raw = rawResp.Choices[0].Message
	}

	return msg, nil
}

func truncar(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}
