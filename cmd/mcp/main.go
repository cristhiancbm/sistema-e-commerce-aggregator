package main

import (
	"context"
	"log"
	"os"

	"sistema-e-commerce-aggregator/internal/config"
	"sistema-e-commerce-aggregator/internal/db"
	"sistema-e-commerce-aggregator/internal/mcp"
)

// Punto de entrada del servidor MCP (Model Context Protocol).
//
// El servidor se comunica por JSON-RPC 2.0 sobre stdio:
// - stdin: recibe solicitudes MCP
// - stdout: envía respuestas MCP (NO escribir logs aquí)
// - stderr: logs de diagnóstico
//
// Ejemplo de prueba manual (PowerShell), enviando mensajes JSON-RPC línea por línea:
//   cd sistema-e-commerce-aggregator
//   go run ./cmd/mcp
// Luego escribir en stdin:
//   {"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2024-11-05","capabilities":{},"clientInfo":{"name":"test","version":"1.0"}}}
//   {"jsonrpc":"2.0","id":2,"method":"tools/list"}
//   {"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"buscar_productos","arguments":{"q":"laptop"}}}
//   {"jsonrpc":"2.0","id":4,"method":"resources/read","params":{"uri":"catalogo://estado"}}
func main() {
	// Logs a stderr para no contaminar el canal stdio MCP.
	logger := log.New(os.Stderr, "[mcp-main] ", log.LstdFlags)

	cfg := config.Load()

	conn, err := db.Connect(&cfg)
	if err != nil {
		logger.Fatalf("error conectando a MySQL: %v", err)
	}
	defer func() { _ = conn.Close() }()

	srv := mcp.NewServer(conn)
	logger.Println("servidor MCP iniciado (stdio)")

	if err := srv.Run(context.Background()); err != nil {
		logger.Fatalf("error ejecutando servidor MCP: %v", err)
	}
}
