# Sistema E-Commerce Aggregator

Sistema agregador de e-commerce en Go que consolida productos de múltiples tiendas estáticas, los persiste en MySQL y expone una plataforma unificada con API REST, interfaz web monolítica embebida, asistente conversacional con LLM + MCP y notificaciones transaccionales por correo (Brevo SMTP).

**Stack principal:** Go (`net/http`, `database/sql`, `embed`, `net/smtp`) · MySQL · Lightpanda/CDP (scraping) · MCP JSON-RPC 2.0 (`stdio`) · LLM compatible con OpenAI Chat Completions / Tool Calling · Brevo SMTP · HTML/JS/Tailwind (UI embebida) · Air (recarga en desarrollo).

## Arquitectura y estructura del proyecto

### Diagrama de flujo

![Diagrama de flujo del sistema E-Commerce Aggregator](docs/flujo-ecommerce-aggregator.svg)

El diagrama resume el flujo end-to-end del sistema: el **ETL** extrae productos de las tiendas estáticas mediante Lightpanda/CDP, los normaliza y los carga en **MySQL** (migraciones + UPSERT idempotente). El **servidor Go** expone la UI embebida y la API REST; las operaciones de negocio consultan/actualizan MySQL con reglas transaccionales para órdenes. El **asistente conversacional** procesa `/api/chat` con LLM + tool calling sobre MCP para consultar catálogo/usuarios y crear órdenes validadas; al confirmar una compra, el servicio de **notificaciones** envía el correo por Brevo SMTP de forma asíncrona.

### Estructura de carpetas

```text
sistema-e-commerce-aggregator/
├── .air.toml                  # Recarga en caliente (Air)
├── .env-example               # Plantilla de variables de entorno
├── docker-compose.yml         # Lightpanda (navegador CDP para scraping)
├── go.mod
├── cmd/
│   ├── etl/main.go            # Entrypoint ETL batch
│   ├── server/main.go         # Entrypoint HTTP + UI + agente
│   └── mcp/main.go            # Entrypoint MCP stdio (clientes externos)
├── internal/
│   ├── agente/                # Agente conversacional, memoria, validación, handler chat
│   ├── asistente/             # Paquete legado/no registrado por cmd/server; el alias /api/asistente lo sirve internal/agente
│   ├── catalogo/              # Catálogo consolidado
│   ├── config/                # Carga de configuración (.env)
│   ├── db/                    # Conexión MySQL y migraciones SQL
│   ├── etl/                   # Scraper, transform, load
│   ├── llm/                   # Cliente OpenAI-compatible
│   ├── mcp/                   # Servidor MCP, tools y resources
│   ├── notificaciones/        # Email SMTP Brevo asíncrono
│   ├── ordenes/               # Órdenes transaccionales
│   └── usuarios/              # CRUD usuarios
├── sql/                       # Migraciones SQL
├── web/                       # UI embebida (index.html, app.js, embed.go)
└── data/                      # Salida JSON del ETL (generada en ejecución)
```

## Inicio rápido / Instalación y ejecución

### Prerrequisitos

- Go (versión indicada en `go.mod`).
- MySQL 8+ en ejecución.
- Docker Desktop (para Lightpanda, usado por el ETL).
- Terminal: PowerShell/MINGW64 (Windows) o Bash/Zsh (macOS/Linux).

### Clonar repositorio e instalar dependencias

**Windows (PowerShell) / macOS / Linux (Bash):**

```bash
# 1. Clonar el repositorio
git clone https://github.com/cristhiancbm/sistema-e-commerce-aggregator.git

# 2. Ingresar al directorio del proyecto
cd sistema-e-commerce-aggregator

# 3. Instalar dependencias de Go
go mod download
```

### Variables de entorno (`.env`)

Crea el archivo desde la plantilla:

**Windows (PowerShell):**

```powershell
Copy-Item .env-example .env
```

**macOS / Linux (Bash):**

```bash
cp .env-example .env
```

| Variable              | Obligatoria | Default                            | Descripción                                                              |
| --------------------- | ----------: | ---------------------------------- | ------------------------------------------------------------------------ |
| `HOST_DB`             |          Sí | `127.0.0.1`                        | Host de MySQL.                                                           |
| `PORT_DB`             |          Sí | `3306`                             | Puerto de MySQL.                                                         |
| `USER_DB`             |          Sí | `root`                             | Usuario de MySQL.                                                        |
| `PASSWORD_DB`         |        Sí\* | vacío                              | Contraseña de MySQL (\*según configuración local).                       |
| `NAME_DB`             |          Sí | `ecommerce_db`                     | Base de datos a usar; debe existir antes de conectar.                    |
| `PORT_LIGHTPANDA`     |    Sí (ETL) | `9222`                             | Puerto CDP de Lightpanda.                                                |
| `URLS_TIENDAS`        |    Sí (ETL) | vacío                              | URLs de tiendas separadas por coma.                                      |
| `INTERMEDIARY_JSON`   |          No | `data/productos_normalizados.json` | Ruta del JSON unificado generado por el ETL.                             |
| `SQL_MIGRATIONS_PATH` |          No | `sql`                              | Directorio de migraciones SQL.                                           |
| `SERVER_PORT`         |          No | `8080`                             | Puerto HTTP del servidor.                                                |
| `LLM_BASE_URL`        |          No | `https://api.groq.com/openai/v1`   | URL base del LLM compatible con OpenAI Chat Completions.                 |
| `LLM_API_KEY`         |          No | vacío                              | API key del LLM; si falta, el asistente responde con fallback sin LLM.   |
| `LLM_MODEL`           |          No | `llama-3.3-70b-versatile`          | Modelo LLM a utilizar.                                                   |
| `MCP_BIN_PATH`        |          No | vacío                              | Ruta opcional a binario MCP externo; el flujo normal usa MCP en memoria. |
| `BREVO_SMTP_HOST`     |          No | `smtp-relay.brevo.com`             | Host SMTP de Brevo.                                                      |
| `BREVO_SMTP_PORT`     |          No | `587`                              | Puerto SMTP de Brevo (STARTTLS).                                         |
| `BREVO_SMTP_USER`     |          No | vacío                              | Usuario SMTP de Brevo; si falta, se omite el envío de correo.            |
| `BREVO_SMTP_PASSWORD` |          No | vacío                              | Password/SMTP key de Brevo; si falta, se omite el envío.                 |
| `BREVO_SENDER_EMAIL`  |          No | vacío                              | Correo remitente verificado en Brevo.                                    |
| `BREVO_SENDER_NAME`   |          No | `E-Commerce Aggregator`            | Nombre del remitente.                                                    |
| `CURRENCY_SYMBOL`     |          No | `$`                                | Símbolo de moneda para UI/correos/respuestas del asistente (ej. `Bs`).   |

### Base de datos y migraciones

1. Asegúrate de que MySQL esté en ejecución.
2. Crea la base de datos indicada en `NAME_DB` antes de iniciar la app (la conexión DSN apunta a esa base). `sql/001_init_mysql.sql` incluye `CREATE DATABASE IF NOT EXISTS ecommerce_db;` para ejecución manual.

**Windows (PowerShell) / macOS / Linux (Bash):**

```bash
# Ejemplo manual (opcional)
mysql -u root -p -e "CREATE DATABASE IF NOT EXISTS ecommerce_db CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;"
```

Las migraciones en `sql/` se ejecutan **automáticamente** al iniciar `cmd/server` y también durante `cmd/etl` (tabla de control `migrations`, idempotentes). No es necesario ejecutarlas manualmente en el flujo normal.

### Ejecución

**Windows (PowerShell) / macOS / Linux (Bash):**

```bash
# Lightpanda (requerido para ETL)
docker compose up -d

# Ejecutar ETL (scrape + normaliza + migra + carga)
go run ./cmd/etl

# Ejecutar servidor HTTP + UI embebida + agente
go run ./cmd/server

# Opcional: exponer el servidor local con Cloudflared (túnel rápido)
docker compose --profile tunnel up -d cloudflared
docker compose logs -f cloudflared
```

Abre la interfaz web en: [http://localhost:8080](http://localhost:8080)

### Desarrollo y pruebas

**Windows (PowerShell) / macOS / Linux (Bash):**

```bash
# Recarga en caliente (usa .air.toml)
go tool air

# Servidor MCP stdio independiente (para clientes externos)
go run ./cmd/mcp

# Pruebas
go test ./...
```

## Funcionamiento por módulos

### ETL (`cmd/etl` / `internal/etl`)

Proceso batch secuencial:

1. Carga configuración desde `.env`.
2. Obtiene URLs desde `URLS_TIENDAS`.
3. Scrapea productos con Lightpanda por CDP/WebSocket.
4. Normaliza datos (precio, stock numérico, disponibilidad, tienda, etc.).
5. Genera JSON unificado en `INTERMEDIARY_JSON`.
6. Ejecuta migraciones pendientes desde `SQL_MIGRATIONS_PATH`.
7. Carga idempotente en `productos` con `INSERT ... ON DUPLICATE KEY UPDATE` (clave única `store_key + sku`).

### Servidor HTTP y UI monolítica (`cmd/server` + `web/`)

Al iniciar, `cmd/server` carga configuración, conecta a MySQL, ejecuta migraciones, inicializa dependencias (usuarios, catálogo, órdenes, notificaciones, LLM, MCP y agente), registra rutas REST/chat/health y sirve la UI embebida con `//go:embed` en `GET /`. Escucha en `SERVER_PORT` con timeouts HTTP configurados.

### Agente conversacional, MCP y notificaciones

- **MCP en proceso vs. stdio:** `cmd/server` crea `internal/mcp` en memoria y lo inyecta en `internal/agente`; el endpoint `/api/chat` reutiliza esas herramientas MCP directamente en el mismo proceso (sin duplicar reglas de negocio). `cmd/mcp` es un entrypoint independiente que expone el mismo servidor MCP por JSON-RPC 2.0 sobre `stdio` para clientes externos (IDEs, Claude Desktop, etc.), con logs en `stderr`.
- **Herramientas MCP:** `buscar_productos`, `comparar_precios`, `consultar_usuario`, `crear_orden`.
- **Resources MCP:** `catalogo://estado`, `ordenes://usuario/{usuario_id}`.
- **Agente (`internal/agente`, `internal/llm`):** historial por `usuario_id` (memoria en memoria, `sync.RWMutex`, últimos 12 mensajes), tool calling con LLM compatible OpenAI Chat Completions (máx. 5 iteraciones por turno), validación previa antes de `crear_orden` (usuario activo, stock, saldo, consolidación de ítems) y respuesta con trazabilidad (`herramientas_usadas`, `orden_creada`, `validaciones_fallidas`).
- **Órdenes transaccionales (`internal/ordenes`):** `BeginTx` + `FOR UPDATE`, validación de negocio, descuento de stock/saldo, inserción de orden/ítems, `Commit`/`Rollback`.
- **Notificaciones (`internal/notificaciones`):** al completar una orden exitosa, envía correo por Brevo SMTP en goroutine (timeout, límite de concurrencia, `recover`); si faltan credenciales SMTP, omite el envío y registra advertencia.

## Base de datos

### Diagrama Entidad-Relación

![Modelo ER de la base de datos](docs/ecommerce-db-erd.svg)

### Esquema de tablas

| Tabla         | Descripción                                           | Campos principales                                                                                                                |
| ------------- | ----------------------------------------------------- | --------------------------------------------------------------------------------------------------------------------------------- |
| `usuarios`    | Cuentas para compras/chat; control de acceso y saldo. | `id` PK, `nombre`, `correo` UNIQUE, `activo`, `saldo`, `created_at`, `updated_at`                                                 |
| `productos`   | Catálogo consolidado por ETL; único por tienda+SKU.   | `id` PK, `store_key`, `sku`, `nombre`, `categoria`, `precio`, `stock` INT, `descripcion`, timestamps; UNIQUE(`store_key`,`sku`)   |
| `ordenes`     | Cabecera de orden de compra.                          | `id` PK, `usuario_id` FK→`usuarios.id`, `total`, `estado` default `COMPLETADA`, `created_at`                                      |
| `orden_items` | Detalle de ítems por orden.                           | `id` PK, `orden_id` FK→`ordenes.id` ON DELETE CASCADE, `producto_id` FK→`productos.id`, `cantidad`, `precio_unitario`, `subtotal` |
| `migrations`  | Control interno de migraciones SQL aplicadas.         | `id` PK, `name` UNIQUE, `applied_at`                                                                                              |

> `sql/003_ordenes.sql` convierte `productos.stock` de texto a `INT` para soportar validaciones y descuentos transaccionales.

## Referencia de API REST

Base URL local: `http://localhost:8080`

| Método | Ruta                     | Propósito                                                                 | Entrada                                        | Salida (resumen)                                                                         |
| ------ | ------------------------ | ------------------------------------------------------------------------- | ---------------------------------------------- | ---------------------------------------------------------------------------------------- |
| GET    | `/health`                | Estado del servicio                                                       | -                                              | `{ "status": "ok" }`                                                                     |
| GET    | `/`                      | UI web embebida                                                           | -                                              | HTML/JS estático                                                                         |
| POST   | `/api/usuarios`          | Crear usuario                                                             | `{nombre, correo, activo, saldo}`              | `201` usuario                                                                            |
| GET    | `/api/usuarios`          | Listar usuarios                                                           | -                                              | `200` array                                                                              |
| GET    | `/api/usuarios/{id}`     | Obtener usuario                                                           | path `id`                                      | `200` / `404`                                                                            |
| PUT    | `/api/usuarios/{id}`     | Actualizar usuario                                                        | path `id` + JSON                               | `200` / `404`                                                                            |
| DELETE | `/api/usuarios/{id}`     | Desactivar usuario (soft delete)                                          | path `id`                                      | `200` `{message}`                                                                        |
| GET    | `/api/catalogo`          | Consultar catálogo                                                        | query `q`, `tienda`, `categoria`               | `200` array                                                                              |
| POST   | `/api/ordenes`           | Crear orden transaccional                                                 | `{usuario_id, items:[{producto_id,cantidad}]}` | `201` orden + `nuevo_saldo`                                                              |
| GET    | `/api/ordenes`           | Listar órdenes                                                            | -                                              | `200` array                                                                              |
| GET    | `/api/ordenes/{id}`      | Obtener orden por ID                                                      | path `id`                                      | `200` / `404`                                                                            |
| POST   | `/api/chat`              | Chat con agente LLM+MCP                                                   | `{usuario_id, mensaje, reiniciar_historial?}`  | `200` `{respuesta, usuario, herramientas_usadas, orden_creada?, validaciones_fallidas?}` |
| POST   | `/api/asistente`         | Alias de compatibilidad de `/api/chat` (registrado por `internal/agente`) | igual a `/api/chat`                            | igual a `/api/chat`                                                                      |
| DELETE | `/api/chat/{usuario_id}` | Limpiar historial conversacional                                          | path `usuario_id`                              | `200` `{message, usuario_id}`                                                            |

### Ejemplos (curl)

**Windows (PowerShell):**

```powershell
# Health
curl.exe http://localhost:8080/health

# Crear usuario
curl.exe -X POST http://localhost:8080/api/usuarios -H "Content-Type: application/json" -d "{\"nombre\":\"Ana\",\"correo\":\"ana@test.com\",\"activo\":true,\"saldo\":500}"

# Consultar catálogo
curl.exe "http://localhost:8080/api/catalogo?q=laptop&tienda=tienda-01-electronica"

# Crear orden
curl.exe -X POST http://localhost:8080/api/ordenes -H "Content-Type: application/json" -d "{\"usuario_id\":1,\"items\":[{\"producto_id\":1,\"cantidad\":1}]}"

# Chat agente
curl.exe -X POST http://localhost:8080/api/chat -H "Content-Type: application/json" -d "{\"usuario_id\":1,\"mensaje\":\"Compara laptops y confirma la compra de la mas barata\"}"

# Limpiar historial
curl.exe -X DELETE http://localhost:8080/api/chat/1
```

**macOS / Linux (Bash):**

```bash
# Health
curl http://localhost:8080/health

# Crear usuario
curl -X POST http://localhost:8080/api/usuarios \
  -H "Content-Type: application/json" \
  -d '{"nombre":"Ana","correo":"ana@test.com","activo":true,"saldo":500}'

# Consultar catálogo
curl "http://localhost:8080/api/catalogo?q=laptop&tienda=tienda-01-electronica"

# Crear orden
curl -X POST http://localhost:8080/api/ordenes \
  -H "Content-Type: application/json" \
  -d '{"usuario_id":1,"items":[{"producto_id":1,"cantidad":1}]}'

# Chat agente
curl -X POST http://localhost:8080/api/chat \
  -H "Content-Type: application/json" \
  -d '{"usuario_id":1,"mensaje":"Compara laptops y confirma la compra de la mas barata"}'

# Limpiar historial
curl -X DELETE http://localhost:8080/api/chat/1
```

## Tiendas rastreadas por el ETL

| Tienda                           | URL                                                     | Descripción                            |
| -------------------------------- | ------------------------------------------------------- | -------------------------------------- |
| Tienda 01 - Electrónica (Voltix) | <https://cristhiancbm.github.io/tienda-01-electronica/> | Productos de electrónica y tecnología. |
| Tienda 02 - Hogar (CasaViva)     | <https://cristhiancbm.github.io/tienda-02-hogar/>       | Artículos para hogar y cocina.         |
| Tienda 03 - Libros (Aurora)      | <https://cristhiancbm.github.io/tienda-03-libros/>      | Catálogo de libros y lectura.          |
| Tienda 04 - Deportes (SportZone) | <https://cristhiancbm.github.io/tienda-04-deportes/>    | Productos deportivos y equipamiento.   |
| Tienda 05 - Ropa (ModaViva)      | <https://cristhiancbm.github.io/tienda-05-ropa/>        | Ropa y accesorios de moda.             |
