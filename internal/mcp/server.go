package mcp

import (
	"bufio"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"os"
	"strings"

	"sistema-e-commerce-aggregator/internal/catalogo"
	"sistema-e-commerce-aggregator/internal/notificaciones"
	"sistema-e-commerce-aggregator/internal/ordenes"
	"sistema-e-commerce-aggregator/internal/usuarios"
)

// Request representa un mensaje JSON-RPC 2.0 entrante.
type Request struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

// Response representa un mensaje JSON-RPC 2.0 saliente.
type Response struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Result  any             `json:"result,omitempty"`
	Error   *RPCError       `json:"error,omitempty"`
}

// RPCError representa un error JSON-RPC 2.0.
type RPCError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    any    `json:"data,omitempty"`
}

// Tool describe una herramienta MCP.
type Tool struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	InputSchema map[string]any `json:"inputSchema"`
}

// Resource describe un recurso MCP.
type Resource struct {
	URI         string `json:"uri"`
	Name        string `json:"name"`
	Description string `json:"description"`
	MimeType    string `json:"mimeType"`
}

// Server es el servidor MCP que expone tools y resources sobre stdio.
type Server struct {
	db             *sql.DB
	catalogoRepo   *catalogo.Repository
	usuariosRepo   *usuarios.Repository
	ordenesRepo    *ordenes.Repository
	ordenesService *ordenes.Service
	logger         *log.Logger
}

// NewServer crea un servidor MCP con sus dependencias.
func NewServer(db *sql.DB) *Server {
	catalogoRepo := catalogo.NewRepository(db)
	usuariosRepo := usuarios.NewRepository(db)
	ordenesRepo := ordenes.NewRepository(db)
	ordenesService := ordenes.NewService(ordenesRepo)

	return &Server{
		db:             db,
		catalogoRepo:   catalogoRepo,
		usuariosRepo:   usuariosRepo,
		ordenesRepo:    ordenesRepo,
		ordenesService: ordenesService,
		logger:         log.New(os.Stderr, "[mcp] ", log.LstdFlags),
	}
}

// Run inicia el loop de lectura JSON-RPC desde stdin y responde por stdout.
func (s *Server) Run(ctx context.Context) error {
	scanner := bufio.NewScanner(os.Stdin)
	// Buffer grande para mensajes MCP.
	buf := make([]byte, 0, 1024*1024)
	scanner.Buffer(buf, 10*1024*1024)

	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		s.logger.Printf("recv: %s", truncate(line, 300))

		var req Request
		if err := json.Unmarshal([]byte(line), &req); err != nil {
			s.write(Response{JSONRPC: "2.0", Error: &RPCError{Code: -32700, Message: "Parse error"}})
			continue
		}

		// Notificaciones (sin id) no reciben respuesta.
		if len(req.ID) == 0 {
			s.handleNotification(ctx, req)
			continue
		}

		resp := s.handleRequest(ctx, req)
		s.write(resp)
	}

	if err := scanner.Err(); err != nil && err != io.EOF {
		return fmt.Errorf("error leyendo stdin: %w", err)
	}
	return nil
}

func (s *Server) handleNotification(ctx context.Context, req Request) {
	switch req.Method {
	case "notifications/initialized":
		s.logger.Println("cliente MCP inicializado")
	default:
		s.logger.Printf("notificación ignorada: %s", req.Method)
	}
}

func (s *Server) handleRequest(ctx context.Context, req Request) Response {
	switch req.Method {
	case "initialize":
		return s.handleInitialize(req)
	case "ping":
		return Response{JSONRPC: "2.0", ID: req.ID, Result: map[string]any{}}
	case "tools/list":
		return s.handleToolsList(req)
	case "tools/call":
		return s.handleToolsCall(ctx, req)
	case "resources/list":
		return s.handleResourcesList(req)
	case "resources/read":
		return s.handleResourcesRead(ctx, req)
	default:
		return Response{JSONRPC: "2.0", ID: req.ID, Error: &RPCError{Code: -32601, Message: "Method not found: " + req.Method}}
	}
}

func (s *Server) handleInitialize(req Request) Response {
	result := map[string]any{
		"protocolVersion": "2024-11-05",
		"capabilities": map[string]any{
			"tools":     map[string]any{},
			"resources": map[string]any{},
		},
		"serverInfo": map[string]any{
			"name":    "ecommerce-mcp",
			"version": "1.0.0",
		},
		"instructions": "Servidor MCP del E-Commerce Aggregator. Expone herramientas para buscar productos, comparar precios, consultar usuarios y crear órdenes transaccionales, además de recursos de lectura del catálogo y historial de órdenes.",
	}
	return Response{JSONRPC: "2.0", ID: req.ID, Result: result}
}

func (s *Server) handleToolsList(req Request) Response {
	tools := []Tool{
		{
			Name:        "buscar_productos",
			Description: "Busca productos en el catálogo consolidado por palabra clave, tienda o presupuesto máximo. Devuelve ID, nombre, tienda, precio y stock.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"q":          map[string]any{"type": "string", "description": "Palabra clave para buscar por nombre"},
					"tienda":     map[string]any{"type": "string", "description": "Filtro por tienda (store_key)"},
					"precio_max": map[string]any{"type": "number", "description": "Presupuesto máximo (precio <= precio_max)"},
				},
			},
		},
		{
			Name:        "comparar_precios",
			Description: "Compara precios y disponibilidad entre tiendas para un producto o término dado.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"termino": map[string]any{"type": "string", "description": "Nombre o término del producto a comparar"},
				},
				"required": []string{"termino"},
			},
		},
		{
			Name:        "consultar_usuario",
			Description: "Obtiene datos básicos, estado (activo/inactivo) y saldo disponible de un usuario por su usuario_id o correo.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"usuario_id": map[string]any{"type": "integer", "description": "ID del usuario (opcional si se envía correo)"},
					"correo":     map[string]any{"type": "string", "description": "Correo del usuario (opcional si se envía usuario_id)"},
				},
			},
		},
		{
			Name:        "crear_orden",
			Description: "Crea una orden de compra transaccional. Valida usuario activo, stock, saldo y hace ROLLBACK ante fallos. Usa precios reales de la BD.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"usuario_id": map[string]any{"type": "integer", "description": "ID del usuario comprador"},
					"items": map[string]any{
						"type":        "array",
						"description": "Lista de ítems de la orden",
						"items": map[string]any{
							"type": "object",
							"properties": map[string]any{
								"producto_id": map[string]any{"type": "integer", "description": "ID del producto"},
								"cantidad":    map[string]any{"type": "integer", "description": "Cantidad a comprar"},
							},
							"required": []string{"producto_id", "cantidad"},
						},
					},
				},
				"required": []string{"usuario_id", "items"},
			},
		},
	}
	return Response{JSONRPC: "2.0", ID: req.ID, Result: map[string]any{"tools": tools}}
}

func (s *Server) handleToolsCall(ctx context.Context, req Request) Response {
	var params struct {
		Name      string          `json:"name"`
		Arguments json.RawMessage `json:"arguments"`
	}
	if err := json.Unmarshal(req.Params, &params); err != nil {
		return Response{JSONRPC: "2.0", ID: req.ID, Error: &RPCError{Code: -32602, Message: "Parámetros inválidos"}}
	}

	var (
		result any
		err    error
	)
	switch params.Name {
	case "buscar_productos":
		result, err = s.toolBuscarProductos(ctx, params.Arguments)
	case "comparar_precios":
		result, err = s.toolCompararPrecios(ctx, params.Arguments)
	case "consultar_usuario":
		result, err = s.toolConsultarUsuario(ctx, params.Arguments)
	case "crear_orden":
		result, err = s.toolCrearOrden(ctx, params.Arguments)
	default:
		return Response{JSONRPC: "2.0", ID: req.ID, Error: &RPCError{Code: -32602, Message: "Herramienta no encontrada: " + params.Name}}
	}

	if err != nil {
		return Response{JSONRPC: "2.0", ID: req.ID, Result: toolErrorResult(err.Error())}
	}
	return Response{JSONRPC: "2.0", ID: req.ID, Result: toolTextResult(result)}
}

func (s *Server) handleResourcesList(req Request) Response {
	resources := []Resource{
		{
			URI:         "catalogo://estado",
			Name:        "Estado del catálogo",
			Description: "Resumen de solo lectura del catálogo consolidado (total, por tienda, disponibilidad).",
			MimeType:    "application/json",
		},
		{
			URI:         "ordenes://usuario/{usuario_id}",
			Name:        "Historial de órdenes por usuario",
			Description: "Historial de órdenes de un usuario. Reemplaza {usuario_id} por el ID real, por ejemplo ordenes://usuario/1.",
			MimeType:    "application/json",
		},
	}
	return Response{JSONRPC: "2.0", ID: req.ID, Result: map[string]any{"resources": resources}}
}

func (s *Server) handleResourcesRead(ctx context.Context, req Request) Response {
	var params struct {
		URI string `json:"uri"`
	}
	if err := json.Unmarshal(req.Params, &params); err != nil {
		return Response{JSONRPC: "2.0", ID: req.ID, Error: &RPCError{Code: -32602, Message: "Parámetros inválidos"}}
	}

	var (
		payload any
		err     error
	)
	switch {
	case params.URI == "catalogo://estado":
		payload, err = s.resourceCatalogoEstado(ctx)
	case strings.HasPrefix(params.URI, "ordenes://usuario/"):
		idStr := strings.TrimPrefix(params.URI, "ordenes://usuario/")
		payload, err = s.resourceOrdenesUsuario(ctx, idStr)
	default:
		return Response{JSONRPC: "2.0", ID: req.ID, Error: &RPCError{Code: -32602, Message: "Recurso no encontrado: " + params.URI}}
	}

	if err != nil {
		return Response{JSONRPC: "2.0", ID: req.ID, Error: &RPCError{Code: -32603, Message: err.Error()}}
	}

	text, _ := json.MarshalIndent(payload, "", "  ")
	result := map[string]any{
		"contents": []map[string]any{
			{
				"uri":      params.URI,
				"mimeType": "application/json",
				"text":     string(text),
			},
		},
	}
	return Response{JSONRPC: "2.0", ID: req.ID, Result: result}
}

func (s *Server) write(resp Response) {
	b, err := json.Marshal(resp)
	if err != nil {
		s.logger.Printf("error serializando respuesta: %v", err)
		return
	}
	// stdout SOLO para mensajes JSON-RPC.
	fmt.Fprintln(os.Stdout, string(b))
}

func toolTextResult(v any) map[string]any {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		b = []byte(fmt.Sprintf("%v", v))
	}
	return map[string]any{
		"content": []map[string]any{
			{"type": "text", "text": string(b)},
		},
	}
}

func toolErrorResult(msg string) map[string]any {
	return map[string]any{
		"isError": true,
		"content": []map[string]any{
			{"type": "text", "text": msg},
		},
	}
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}

// ListTools retorna la lista de herramientas MCP disponibles (uso in-process).
func (s *Server) ListTools() []Tool {
	resp := s.handleToolsList(Request{JSONRPC: "2.0", ID: json.RawMessage(`1`), Method: "tools/list"})
	result, ok := resp.Result.(map[string]any)
	if !ok {
		return nil
	}
	raw, _ := json.Marshal(result["tools"])
	var tools []Tool
	_ = json.Unmarshal(raw, &tools)
	return tools
}

// CallTool ejecuta una herramienta MCP por nombre (uso in-process).
func (s *Server) CallTool(ctx context.Context, name string, args json.RawMessage) (any, error) {
	switch name {
	case "buscar_productos":
		return s.toolBuscarProductos(ctx, args)
	case "comparar_precios":
		return s.toolCompararPrecios(ctx, args)
	case "consultar_usuario":
		return s.toolConsultarUsuario(ctx, args)
	case "crear_orden":
		return s.toolCrearOrden(ctx, args)
	default:
		return nil, fmt.Errorf("herramienta no encontrada: %s", name)
	}
}

// SetOrdenNotifier configura el notificador de órdenes en el servicio MCP.
func (s *Server) SetOrdenNotifier(n *notificaciones.EmailService) {
	s.ordenesService.SetNotifier(n)
}
