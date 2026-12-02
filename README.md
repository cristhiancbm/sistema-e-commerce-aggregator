# Sistema E-Commerce Aggregator

## 1. Visión general y arquitectura modular

Sistema agregador de e-commerce desarrollado en Go que integra:

- **ETL batch** para extraer/consolidar productos de tiendas estáticas, normalizarlos y cargarlos en MySQL.
- **Gestión transaccional** de usuarios y órdenes de compra (validación de stock/saldo, `BEGIN/COMMIT/ROLLBACK`, `FOR UPDATE`).
- **Interfaz web monolítica embebida** servida desde el mismo binario Go (`//go:embed`).
- **Capa MCP + Agente conversacional con LLM**: servidor MCP JSON-RPC 2.0 por `stdio` y endpoint `/api/chat` con _tool calling_.
- **Notificaciones transaccionales** por correo vía Brevo SMTP, enviadas de forma asíncrona con goroutines.

### Estructura de carpetas principal

```text
sistema-e-commerce-aggregator/
├── .air.toml                  # Configuración de recarga en caliente (Air)
├── .env-example               # Plantilla de variables de entorno
├── docker-compose.yml         # Lightpanda (navegador CDP para scraping)
├── go.mod
├── cmd/
│   ├── etl/main.go            # Entrypoint ETL batch
│   ├── server/main.go         # Entrypoint servidor HTTP + UI + agente
│   └── mcp/main.go            # Entrypoint servidor MCP stdio
├── internal/
│   ├── agente/                # Agente conversacional, memoria, validaciones, handler chat
│   ├── asistente/             # Handler legado/compatibilidad (no registrado por cmd/server)
│   ├── catalogo/              # Consulta de catálogo consolidado
│   ├── config/                # Carga de configuración desde .env
│   ├── db/                    # Conexión MySQL
│   ├── etl/                   # Scraper, transform, load, migraciones
│   ├── llm/                   # Cliente LLM compatible OpenAI Chat Completions
│   ├── mcp/                   # Servidor MCP, tools y resources
│   ├── notificaciones/        # Envío SMTP Brevo asíncrono
│   ├── ordenes/               # Servicio/repositorio/handler de órdenes
│   └── usuarios/              # CRUD de usuarios
├── sql/
│   ├── 001_init_mysql.sql     # DB + tabla productos
│   ├── 002_usuarios.sql       # Tabla usuarios
│   └── 003_ordenes.sql        # Ajuste stock + tablas ordenes/orden_items
├── web/
│   ├── app.js                 # Lógica frontend
│   ├── embed.go               # go:embed de la UI
│   └── index.html             # Interfaz web monolítica
└── data/                      # Salida JSON del ETL (generada en ejecución)
```

## 2. Flujo de funcionamiento por componente

### Diagrama de flujo

![Diagrama de flujo del sistema E-Commerce Aggregator](docs/flujo-ecommerce-aggregator.svg)

### 2.1 ETL (`cmd/etl` / `internal/etl`)

Proceso batch secuencial:

1. **Carga configuración** desde `.env` (`internal/config`).
2. **Obtiene URLs** de tiendas desde `URLS_TIENDAS`.
3. **Extrae/scrapea** productos con Lightpanda por CDP/WebSocket (`internal/etl/scraper.go`).
4. **Normaliza** datos (precio, stock numérico, disponibilidad, tienda, moneda, etc.) (`internal/etl/transform.go`).
5. **Genera artefacto JSON** unificado en `INTERMEDIARY_JSON` (por defecto `data/productos_normalizados.json`).
6. **Conecta a MySQL** y ejecuta migraciones SQL en orden desde `SQL_MIGRATIONS_PATH`.
7. **Carga idempotente** en `productos` mediante `INSERT ... ON DUPLICATE KEY UPDATE`, usando clave única `(store_key, sku)`.

### 2.2 Servidor HTTP y UI monolítica (`cmd/server` + `web/`)

Al iniciar `cmd/server/main.go`:

1. Carga configuración (`.env`) y conecta a MySQL.
2. Ejecuta migraciones SQL automáticamente.
3. Inicializa dependencias: usuarios, catálogo, órdenes, notificaciones, LLM, MCP y agente.
4. Registra rutas REST, endpoint conversacional y health check.
5. Sirve la UI embebida con `//go:embed` en `GET /` mediante `http.FileServer(http.FS(web.FS))`.
6. Escucha en `SERVER_PORT` (default `8080`) con timeouts HTTP configurados.

### 2.3 Servidor MCP (`cmd/mcp` / `internal/mcp`)

- Comunicación **JSON-RPC 2.0 sobre `stdio`**.
- **stdout**: solo respuestas/mensajes MCP.
- **stderr**: logs de diagnóstico (no contaminar stdout).
- Reutiliza lógica/repositorios existentes (catálogo, usuarios, órdenes) sin duplicar reglas de negocio.

**Herramientas (tools):**

| Tool                | Descripción                                       | Entrada principal           |
| ------------------- | ------------------------------------------------- | --------------------------- |
| `buscar_productos`  | Busca en catálogo por `q`, `tienda`, `precio_max` | `q`, `tienda`, `precio_max` |
| `comparar_precios`  | Compara precios/disponibilidad entre tiendas      | `termino`                   |
| `consultar_usuario` | Consulta datos, estado activo/inactivo y saldo    | `usuario_id` o `correo`     |
| `crear_orden`       | Crea orden transaccional con reglas de negocio    | `usuario_id`, `items[]`     |

**Recursos (resources):**

| URI                              | Descripción                                      |
| -------------------------------- | ------------------------------------------------ |
| `catalogo://estado`              | Resumen de solo lectura del catálogo consolidado |
| `ordenes://usuario/{usuario_id}` | Historial de órdenes de un usuario               |

### 2.4 Agente conversacional, validaciones y notificaciones (`internal/agente`, `internal/llm`, `internal/notificaciones`)

- **Memoria por usuario**: historial conversacional por `usuario_id` (seguro con `sync.RWMutex`, últimos 12 mensajes).
- **Tool calling**: el LLM recibe tools MCP y puede invocarlas en ciclos (máx. 5 iteraciones por turno).
- **Doble validación antes de comprar**:
  1. **Validador previo del agente/MCP** (`internal/agente/validator.go`): intercepta `crear_orden` antes de ejecutarla; valida usuario activo, existencia/stock, saldo suficiente y consolida ítems repetidos. Si falla, devuelve `permitido:false`, `codigo_error` y `detalle`, y se expone `validaciones_fallidas` en la API.
  2. **Transacción ACID en órdenes** (`internal/ordenes/service.go`): `BeginTx`, bloqueos `FOR UPDATE`, validaciones de negocio, descuentos de stock/saldo, inserción de orden/ítems, `Commit`; ante error usa `Rollback`.
- **Notificación asíncrona**: al completar una orden exitosa, `internal/notificaciones/email.go` envía correo por Brevo SMTP en goroutine con `context.WithTimeout`, límite de concurrencia y `recover()`; si faltan credenciales, registra advertencia y omite envío sin romper la respuesta.

## 3. Modelo de datos (ERD y tablas)

### Diagrama Entidad-Relación

![Modelo ER de la base de datos](docs/ecommerce-db-erd.svg)

### Tablas utilizadas

| Tabla | Descripción | Campos principales |
|---|---|---|
| `usuarios` | Cuentas de usuario para compras y chat; controla acceso y saldo disponible. | `id` (PK), `nombre`, `correo` (UNIQUE), `activo`, `saldo`, `created_at`, `updated_at` |
| `productos` | Catálogo consolidado cargado por el ETL desde las tiendas; identificador lógico por tienda+SKU. | `id` (PK), `store_key`, `sku`, `nombre`, `categoria`, `precio`, `stock` (INT), `descripcion`, `created_at`, `updated_at`; UNIQUE(`store_key`,`sku`) |
| `ordenes` | Cabecera de cada orden de compra realizada por un usuario. | `id` (PK), `usuario_id` (FK → `usuarios.id`), `total`, `estado` (default `COMPLETADA`), `created_at` |
| `orden_items` | Detalle de productos incluidos en una orden (cantidad, precio unitario y subtotal). | `id` (PK), `orden_id` (FK → `ordenes.id`, ON DELETE CASCADE), `producto_id` (FK → `productos.id`), `cantidad`, `precio_unitario`, `subtotal` |

> Nota: la migración `003_ordenes.sql` convierte `productos.stock` de texto a `INT` para soportar validaciones y descuentos transaccionales. El código también usa una tabla interna `migrations` para control de migraciones SQL.

## 4. Rutas y endpoints expuestos

Base URL local: `http://localhost:8080`

| Método | Ruta                     | Propósito                              | Entrada                                             | Salida (resumen)                                                                         |
| ------ | ------------------------ | -------------------------------------- | --------------------------------------------------- | ---------------------------------------------------------------------------------------- |
| GET    | `/health`                | Estado del servicio                    | -                                                   | `{ "status": "ok" }`                                                                     |
| GET    | `/`                      | UI web embebida (monolítica)           | -                                                   | HTML/JS estático embebido                                                                |
| POST   | `/api/usuarios`          | Crear usuario                          | JSON `{nombre, correo, activo, saldo}`              | `201` usuario creado                                                                     |
| GET    | `/api/usuarios`          | Listar usuarios                        | -                                                   | `200` array de usuarios                                                                  |
| GET    | `/api/usuarios/{id}`     | Obtener usuario por ID                 | path `id`                                           | `200` usuario / `404`                                                                    |
| PUT    | `/api/usuarios/{id}`     | Actualizar usuario                     | path `id` + JSON                                    | `200` usuario actualizado                                                                |
| DELETE | `/api/usuarios/{id}`     | Eliminar usuario                       | path `id`                                           | `200` `{message}` / `404`                                                                |
| GET    | `/api/catalogo`          | Consultar catálogo consolidado         | query `q`, `tienda`, `categoria`                    | `200` array de productos                                                                 |
| POST   | `/api/ordenes`           | Crear orden transaccional              | JSON `{usuario_id, items:[{producto_id,cantidad}]}` | `201` orden + `nuevo_saldo`                                                              |
| GET    | `/api/ordenes`           | Listar órdenes con ítems               | -                                                   | `200` array de órdenes                                                                   |
| GET    | `/api/ordenes/{id}`      | Obtener orden por ID                   | path `id`                                           | `200` orden / `404`                                                                      |
| POST   | `/api/chat`              | Chat conversacional con agente LLM+MCP | JSON `{usuario_id, mensaje, reiniciar_historial?}`  | `200` `{respuesta, usuario, herramientas_usadas, orden_creada?, validaciones_fallidas?}` |
| POST   | `/api/asistente`         | Alias de compatibilidad de `/api/chat` | igual a `/api/chat`                                 | igual a `/api/chat`                                                                      |
| DELETE | `/api/chat/{usuario_id}` | Limpiar historial conversacional       | path `usuario_id`                                   | `200` `{message, usuario_id}`                                                            |

### Ejemplos rápidos (PowerShell/curl)

```powershell
# Health
curl http://localhost:8080/health

# Crear usuario
curl -X POST http://localhost:8080/api/usuarios -H "Content-Type: application/json" -d "{\"nombre\":\"Ana\",\"correo\":\"ana@test.com\",\"activo\":true,\"saldo\":500}"

# Consultar catálogo
curl "http://localhost:8080/api/catalogo?q=laptop"

# Crear orden
curl -X POST http://localhost:8080/api/ordenes -H "Content-Type: application/json" -d "{\"usuario_id\":1,\"items\":[{\"producto_id\":1,\"cantidad\":1}]}"

# Chat agente
curl -X POST http://localhost:8080/api/chat -H "Content-Type: application/json" -d "{\"usuario_id\":1,\"mensaje\":\"Compara laptops y confirma la compra de la más barata\"}"
```

## 5. Tecnologías utilizadas

| Capa         | Tecnología                                                | Uso                                    |
| ------------ | --------------------------------------------------------- | -------------------------------------- |
| Lenguaje     | Go                                                        | Backend, ETL, MCP, agente, tests       |
| HTTP/API     | `net/http` (stdlib)                                       | Servidor HTTP, rutas, handlers REST    |
| Persistencia | MySQL + `database/sql` + `github.com/go-sql-driver/mysql` | Datos, transacciones, migraciones      |
| UI embebida  | `embed`, HTML, JS, Tailwind CSS (CDN)                     | Interfaz monolítica servida por Go     |
| Scraping     | Lightpanda + `github.com/gorilla/websocket` (CDP)         | Extracción de productos desde tiendas  |
| MCP          | JSON-RPC 2.0 sobre `stdio`                                | Tools/resources para agente/LLM        |
| LLM          | API compatible OpenAI Chat Completions / Tool Calling     | Agente conversacional con herramientas |
| Correo       | `net/smtp` + Brevo SMTP                                   | Confirmación transaccional asíncrona   |
| Dev tooling  | Air (`github.com/air-verse/air`, `go tool air`)           | Recarga en caliente                    |

## 6. Comandos para levantar y probar el proyecto

### 6.1 Prerrequisitos

- Go (según `go.mod`).
- MySQL 8+ en ejecución.
- Docker Desktop (para Lightpanda, usado por ETL).
- PowerShell / MINGW64 (Windows).

### 6.2 Preparar entorno

```powershell
cd sistema-e-commerce-aggregator
Copy-Item .env-example .env
# Editar .env con credenciales MySQL y opciones LLM/Brevo
```

### 6.3 Crear base de datos y migraciones

Los scripts están en `sql/`:

- `001_init_mysql.sql`: crea `ecommerce_db` y tabla `productos`.
- `002_usuarios.sql`: crea tabla `usuarios`.
- `003_ordenes.sql`: ajusta `stock` numérico y crea `ordenes`/`orden_items`.

Las migraciones se ejecutan automáticamente al iniciar `cmd/server` y también en el flujo `cmd/etl`.  
Ejecución manual opcional (cliente MySQL):

```powershell
mysql -u root -p < sql/001_init_mysql.sql
mysql -u root -p < sql/002_usuarios.sql
mysql -u root -p < sql/003_ordenes.sql
```

### 6.4 Instalar dependencias y Air

```powershell
go mod download
go get -tool github.com/air-verse/air@latest
```

### 6.5 Levantar servicios

```powershell
# Lightpanda (scraping)
docker compose up -d

# ETL
go run ./cmd/etl

# Servidor HTTP + UI + agente
go run ./cmd/server

# Desarrollo con recarga (usa .air.toml)
go tool air

# Servidor MCP stdio (opcional)
go run ./cmd/mcp
```

Una vez iniciado el servidor (`go run ./cmd/server` o `go tool air`), abre la interfaz web en: [http://localhost:8080](http://localhost:8080)

### 6.6 Ejecutar pruebas

```powershell
go test ./...
go test ./internal/agente/...
go test ./internal/notificaciones/...
```
