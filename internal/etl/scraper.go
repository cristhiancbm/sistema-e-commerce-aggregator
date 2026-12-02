package etl

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"sistema-e-commerce-aggregator/internal/config"

	"github.com/gorilla/websocket"
)

const (
	defaultScrapeTimeout = 30 * time.Second
	pageLoadPolling      = 100 * time.Millisecond
	pageLoadMaxAttempts  = 300
)

// LightpandaClient se conecta al contenedor de Lightpanda Browser
// que expone el endpoint CDP (por defecto http://127.0.0.1:9222).
type LightpandaClient struct {
	BaseURL string
	Host    string
	Port    string
	Timeout time.Duration
	seq     int
}

func NewLightpandaClient(cfg *config.Config) *LightpandaClient {
	return &LightpandaClient{
		BaseURL: fmt.Sprintf("http://%s:%s", cfg.Host, cfg.BrowserPort),
		Host:    cfg.Host,
		Port:    cfg.BrowserPort,
		Timeout: defaultScrapeTimeout,
	}
}

func (c *LightpandaClient) wsURL() string {
	return fmt.Sprintf("ws://%s:%s/", c.Host, c.Port)
}

func (c *LightpandaClient) nextCDPID() int {
	c.seq++
	return c.seq
}

// Scrape ejecuta el pipeline de extracción sobre una lista de URLs
// y devuelve todos los productos crudos encontrados.
func Scrape(ctx context.Context, cfg *config.Config, urls []string) ([]RawProduct, error) {
	client := NewLightpandaClient(cfg)
	var all []RawProduct

	for _, pageURL := range urls {
		raws, err := client.ScrapeURL(ctx, pageURL)
		if err != nil {
			return nil, fmt.Errorf("error scraping %s: %w", pageURL, err)
		}
		for _, r := range raws {
			r.SourceURL = pageURL
			all = append(all, r)
		}
	}

	if len(all) == 0 {
		return nil, fmt.Errorf("no se obtuvieron productos de ninguna tienda en la lista de URLs")
	}

	return all, nil
}

// ScrapeURL navega a la URL indicada en Lightpanda y extrae los
// productos usando selectores deterministas del DOM.
func (c *LightpandaClient) ScrapeURL(ctx context.Context, pageURL string) ([]RawProduct, error) {
	wsURL := c.wsURL()
	conn, _, err := c.dial(ctx, wsURL)
	if err != nil {
		return nil, err
	}
	defer func() { _ = conn.Close() }()

	var targetID string
	idCreate := c.nextCDPID()
	if err := c.send(conn, cdpCommand{ID: idCreate, Method: "Target.createTarget", Params: map[string]interface{}{"url": pageURL}}); err != nil {
		return nil, err
	}
	resp1, err := c.receive(ctx, conn, idCreate)
	if err != nil {
		return nil, fmt.Errorf("Target.createTarget: %w", err)
	}
	targetID, ok := resp1["result"].(map[string]interface{})["targetId"].(string)
	if !ok || targetID == "" {
		return nil, fmt.Errorf("Target.createTarget sin targetId: %v", resp1)
	}

	idAttach := c.nextCDPID()
	if err := c.send(conn, cdpCommand{ID: idAttach, Method: "Target.attachToTarget", Params: map[string]interface{}{"targetId": targetID, "flatten": true}}); err != nil {
		return nil, err
	}
	resp2, err := c.receive(ctx, conn, idAttach)
	if err != nil {
		return nil, fmt.Errorf("Target.attachToTarget: %w", err)
	}
	sessionID, ok := resp2["result"].(map[string]interface{})["sessionId"].(string)
	if !ok || sessionID == "" {
		return nil, fmt.Errorf("Target.attachToTarget sin sessionId: %v", resp2)
	}

	idEnable := c.nextCDPID()
	if err := c.sendSession(conn, sessionID, cdpCommand{ID: idEnable, Method: "Page.enable"}); err != nil {
		return nil, err
	}
	idNav := c.nextCDPID()
	if err := c.sendSession(conn, sessionID, cdpCommand{ID: idNav, Method: "Page.navigate", Params: map[string]interface{}{"url": pageURL}}); err != nil {
		return nil, err
	}
	if _, err := c.receive(ctx, conn, idNav); err != nil {
		return nil, fmt.Errorf("Page.navigate: %w", err)
	}

	if err := c.waitForPageLoad(ctx, conn, sessionID); err != nil {
		return nil, fmt.Errorf("esperando carga del DOM en %s: %w", pageURL, err)
	}

	result, err := c.evaluate(ctx, conn, sessionID, extractScript)
	if err != nil {
		return nil, fmt.Errorf("evaluación de extracción en %s: %w", pageURL, err)
	}

	valueStr := getEvalValue(result)
	if valueStr == "" {
		return nil, fmt.Errorf("respuesta inesperada en %s: %v", pageURL, result)
	}
	if unquoted, err := strconv.Unquote(valueStr); err == nil {
		valueStr = unquoted
	}

	var raws []RawProduct
	if err := json.Unmarshal([]byte(valueStr), &raws); err != nil {
		return nil, fmt.Errorf("error parseando productos de %s: %w", pageURL, err)
	}

	if len(raws) == 0 {
		fmt.Printf("Advertencia: la URL %s no devolvio productos validos en este momento\n", pageURL)
	}

	return raws, nil
}

const extractScript = `(() => {
  const cards = Array.from(document.querySelectorAll('.product-card'));
  return JSON.stringify(cards.map(card => ({
    sku: (card.querySelector('.product-sku') || {}).textContent || '',
    nombre: (card.querySelector('.product-name') || {}).textContent || '',
    categoria: (card.querySelector('.product-category') || {}).textContent || '',
    precio: (card.querySelector('.product-price') || {}).textContent || card.getAttribute('data-price') || '',
    stock: (card.querySelector('.product-stock') || {}).textContent || '',
    descripcion: (card.querySelector('.product-description') || {}).textContent || '',
  })));
})()`

type cdpCommand struct {
	ID      int         `json:"id,omitempty"`
	Method  string      `json:"method,omitempty"`
	Params map[string]interface{} `json:"params,omitempty"`
	SessionId string   `json:"sessionId,omitempty"`
	Result  interface{} `json:"result,omitempty"`
	Error   *cdpError  `json:"error,omitempty"`
}

type cdpError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type cdpMessage struct {
	ID      int           `json:"id"`
	Method string       `json:"method"`
	Params map[string]interface{} `json:"params"`
	Result interface{} `json:"result"`
	Error   *cdpError  `json:"error"`
}

func (c *LightpandaClient) dial(ctx context.Context, wsURL string) (*websocket.Conn, *http.Response, error) {
	conn, resp, err := websocket.DefaultDialer.DialContext(ctx, wsURL, nil)
	if err != nil {
		if resp != nil {
			_ = resp.Body.Close()
		}
		return nil, nil, err
	}
	return conn, resp, nil
}

func (c *LightpandaClient) send(conn *websocket.Conn, cmd cdpCommand) error {
	if err := conn.WriteJSON(cmd); err != nil {
		return err
	}
	return nil
}

func (c *LightpandaClient) sendSession(conn *websocket.Conn, sessionID string, cmd cdpCommand) error {
	cmd.SessionId = sessionID
	return conn.WriteJSON(cmd)
}

func (c *LightpandaClient) receive(ctx context.Context, conn *websocket.Conn, id int) (map[string]interface{}, error) {
	for {
		_, p, err := conn.ReadMessage()
		if err != nil {
			return nil, err
		}
		var m cdpMessage
		if err := json.Unmarshal(p, &m); err != nil {
			continue
		}
		if int(m.ID) == id {
			if m.Error != nil {
				return nil, fmt.Errorf("cdp error %d: %s", id, m.Error.Message)
			}
			return map[string]interface{}{
				"id":     m.ID,
				"result": m.Result,
				"error":  m.Error,
			}, nil
		}
	}
}

func (c *LightpandaClient) evaluate(ctx context.Context, conn *websocket.Conn, sessionID string, expr string) (map[string]interface{}, error) {
	var id int = c.nextCDPID()
	cmd := cdpCommand{ID: id, Method: "Runtime.evaluate", SessionId: sessionID, Params: map[string]interface{}{
		"expression":   expr,
		"returnByValue": true,
	}}
	if err := c.sendSession(conn, sessionID, cmd); err != nil {
		return nil, err
	}
	result, err := c.receive(ctx, conn, id)
	if err != nil {
		return nil, err
	}
	return result, nil
}

// getEvalValueExtrae el valor devuelto por Runtime.evaluate desde la respuesta CDP.
func getEvalValue(result map[string]interface{}) string {
	res, ok := result["result"].(map[string]interface{})
	if !ok {
		return ""
	}
	inner, ok := res["result"].(map[string]interface{})
	if !ok {
		return ""
	}
	v, _ := inner["value"].(string)
	return v
}

func (c *LightpandaClient) waitForPageLoad(ctx context.Context, conn *websocket.Conn, sessionID string) error {
	var lastState string
	for i := 0; i < pageLoadMaxAttempts; i++ {
		result, err := c.evaluate(ctx, conn, sessionID, `document.readyState`)
		if err != nil {
			return err
		}
		state := getEvalValue(result)
		lastState = state
		if state == "complete" {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(pageLoadPolling):
		}
	}
	return fmt.Errorf("timeout esperando load completado, readyState=%s", lastState)
}

// GetURLsFromEnv retorna la lista de URLs de tiendas separadas por coma.
func GetURLsFromEnv() []string {
	raw := os.Getenv("URLS_TIENDAS")
	if raw == "" {
		return []string{}
	}
	var urls []string
	for _, s := range strings.Split(raw, ",") {
		if u := strings.TrimSpace(s); u != "" {
			urls = append(urls, u)
		}
	}
	return urls
}
