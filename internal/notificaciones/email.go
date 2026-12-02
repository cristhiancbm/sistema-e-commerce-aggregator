package notificaciones

import (
	"bytes"
	"context"
	"crypto/tls"
	"fmt"
	"log"
	"net"
	"net/smtp"
	"strings"
	"sync"
	"time"
)

// ConfirmacionOrdenProducto representa un producto en el correo de confirmación.
type ConfirmacionOrdenProducto struct {
	NombreProducto string
	Tienda         string
	Cantidad       int
	PrecioUnitario float64
	Subtotal       float64
}

// ConfirmacionOrdenPayload contiene los datos para el correo de confirmación.
type ConfirmacionOrdenPayload struct {
	Nombre        string
	Correo        string
	SaldoRestante float64
	OrdenID       int64
	Total         float64
	Fecha         time.Time
	Productos     []ConfirmacionOrdenProducto
}

// EmailService envía notificaciones transaccionales por SMTP (Brevo).
type EmailService struct {
	host           string
	port           string
	user           string
	password       string
	senderEmail    string
	senderName     string
	currencySymbol string
	logger         *log.Logger
	sem            chan struct{}
	wg             sync.WaitGroup
	sendFn         func(addr string, a smtp.Auth, from string, to []string, msg []byte) error
}

// NewEmailService crea un servicio de notificaciones por correo.
func NewEmailService(host, port, user, password, senderEmail, senderName, currencySymbol string, logger *log.Logger) *EmailService {
	if logger == nil {
		logger = log.Default()
	}
	if strings.TrimSpace(currencySymbol) == "" {
		currencySymbol = "Bs"
	}
	s := &EmailService{
		host:           host,
		port:           port,
		user:           user,
		password:       password,
		senderEmail:    senderEmail,
		senderName:     senderName,
		currencySymbol: currencySymbol,
		logger:         logger,
		sem:            make(chan struct{}, 5), // límite de concurrencia seguro
	}
	s.sendFn = s.sendSMTP
	return s
}

// NotificarOrdenAsync envía la confirmación de orden de forma asíncrona.
// Nunca bloquea la respuesta HTTP ni tumba el servidor ante fallos.
func (s *EmailService) NotificarOrdenAsync(payload ConfirmacionOrdenPayload) {
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		defer func() {
			if r := recover(); r != nil {
				s.logger.Printf("panic en notificación de orden %d: %v", payload.OrdenID, r)
			}
		}()

		// Límite de concurrencia.
		s.sem <- struct{}{}
		defer func() { <-s.sem }()

		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()

		if strings.TrimSpace(s.user) == "" || strings.TrimSpace(s.password) == "" {
			s.logger.Printf("aviso: envío SMTP omitido para orden %d (faltan BREVO_SMTP_USER/BREVO_SMTP_PASSWORD)", payload.OrdenID)
			return
		}
		if strings.TrimSpace(s.senderEmail) == "" || strings.TrimSpace(payload.Correo) == "" {
			s.logger.Printf("aviso: envío SMTP omitido para orden %d (falta correo remitente o destinatario)", payload.OrdenID)
			return
		}

		msg, err := BuildMessage(payload, s.senderEmail, s.senderName, s.currencySymbol)
		if err != nil {
			s.logger.Printf("error construyendo correo de orden %d: %v", payload.OrdenID, err)
			return
		}

		if err := s.sendWithContext(ctx, payload.Correo, msg); err != nil {
			s.logger.Printf("error enviando correo de orden %d a %s: %v", payload.OrdenID, payload.Correo, err)
			return
		}
		s.logger.Printf("correo de confirmación enviado para orden %d a %s", payload.OrdenID, payload.Correo)
	}()
}

// Wait espera notificaciones en curso (útil en pruebas/cierre controlado).
func (s *EmailService) Wait() {
	s.wg.Wait()
}

func (s *EmailService) sendWithContext(ctx context.Context, to string, msg []byte) error {
	errCh := make(chan error, 1)
	go func() {
		addr := net.JoinHostPort(s.host, s.port)
		auth := smtp.PlainAuth("", s.user, s.password, s.host)
		errCh <- s.sendFn(addr, auth, s.senderEmail, []string{to}, msg)
	}()

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
		return fmt.Errorf("timeout/cancelado enviando correo: %w", ctx.Err())
	}
}

// sendSMTP envía correo usando STARTTLS cuando el puerto es 587.
func (s *EmailService) sendSMTP(addr string, auth smtp.Auth, from string, to []string, msg []byte) error {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return fmt.Errorf("dirección SMTP inválida: %w", err)
	}

	c, err := smtp.Dial(addr)
	if err != nil {
		return fmt.Errorf("error conectando SMTP: %w", err)
	}
	defer func() { _ = c.Close() }()

	if ok, _ := c.Extension("STARTTLS"); ok {
		tlsCfg := &tls.Config{ServerName: host, MinVersion: tls.VersionTLS12}
		if err := c.StartTLS(tlsCfg); err != nil {
			return fmt.Errorf("error iniciando STARTTLS: %w", err)
		}
	}

	if auth != nil {
		if ok, _ := c.Extension("AUTH"); ok {
			if err := c.Auth(auth); err != nil {
				return fmt.Errorf("error autenticando SMTP: %w", err)
			}
		}
	}

	if err := c.Mail(from); err != nil {
		return fmt.Errorf("error en MAIL FROM: %w", err)
	}
	for _, rcpt := range to {
		if err := c.Rcpt(rcpt); err != nil {
			return fmt.Errorf("error en RCPT TO: %w", err)
		}
	}
	w, err := c.Data()
	if err != nil {
		return fmt.Errorf("error abriendo DATA: %w", err)
	}
	if _, err := w.Write(msg); err != nil {
		_ = w.Close()
		return fmt.Errorf("error escribiendo mensaje: %w", err)
	}
	if err := w.Close(); err != nil {
		return fmt.Errorf("error cerrando DATA: %w", err)
	}
	return c.Quit()
}

// BuildMessage construye el mensaje MIME (texto plano + HTML) de confirmación.
func BuildMessage(payload ConfirmacionOrdenPayload, senderEmail, senderName, currencySymbol string) ([]byte, error) {
	if strings.TrimSpace(payload.Correo) == "" {
		return nil, fmt.Errorf("correo destinatario vacío")
	}
	subject := fmt.Sprintf("Confirmación de orden #%d - E-Commerce Aggregator", payload.OrdenID)
	textBody := buildTextBody(payload, currencySymbol)
	htmlBody := buildHTMLBody(payload, currencySymbol)

	boundary := fmt.Sprintf("b_%d", time.Now().UnixNano())
	var buf bytes.Buffer
	buf.WriteString(fmt.Sprintf("From: %s <%s>\r\n", sanitizeHeader(senderName), sanitizeHeader(senderEmail)))
	buf.WriteString(fmt.Sprintf("To: %s\r\n", sanitizeHeader(payload.Correo)))
	buf.WriteString(fmt.Sprintf("Subject: %s\r\n", sanitizeHeader(subject)))
	buf.WriteString("MIME-Version: 1.0\r\n")
	buf.WriteString(fmt.Sprintf("Content-Type: multipart/alternative; boundary=%q\r\n", boundary))
	buf.WriteString("\r\n")

	buf.WriteString(fmt.Sprintf("--%s\r\n", boundary))
	buf.WriteString("Content-Type: text/plain; charset=\"UTF-8\"\r\n\r\n")
	buf.WriteString(textBody)
	buf.WriteString("\r\n")

	buf.WriteString(fmt.Sprintf("--%s\r\n", boundary))
	buf.WriteString("Content-Type: text/html; charset=\"UTF-8\"\r\n\r\n")
	buf.WriteString(htmlBody)
	buf.WriteString("\r\n")

	buf.WriteString(fmt.Sprintf("--%s--\r\n", boundary))
	return buf.Bytes(), nil
}

func buildTextBody(p ConfirmacionOrdenPayload, currencySymbol string) string {
	var b strings.Builder
	b.WriteString(fmt.Sprintf("Hola %s,\n\n", p.Nombre))
	b.WriteString(fmt.Sprintf("Tu orden #%d fue confirmada exitosamente.\n", p.OrdenID))
	b.WriteString(fmt.Sprintf("Fecha: %s\n\n", p.Fecha.Format("2006-01-02 15:04:05")))
	b.WriteString("Detalle de productos:\n")
	for _, it := range p.Productos {
		b.WriteString(fmt.Sprintf("- %s (%s) x%d | Unitario: %s %.2f | Subtotal: %s %.2f\n", it.NombreProducto, it.Tienda, it.Cantidad, currencySymbol, it.PrecioUnitario, currencySymbol, it.Subtotal))
	}
	b.WriteString(fmt.Sprintf("\nTotal cobrado: %s %.2f\n", currencySymbol, p.Total))
	b.WriteString(fmt.Sprintf("Saldo restante: %s %.2f\n\n", currencySymbol, p.SaldoRestante))
	b.WriteString("Gracias por tu compra.\nE-Commerce Aggregator\n")
	return b.String()
}

func buildHTMLBody(p ConfirmacionOrdenPayload, currencySymbol string) string {
	var rows strings.Builder
	for _, it := range p.Productos {
		rows.WriteString(fmt.Sprintf("<tr><td>%s</td><td>%s</td><td>%d</td><td>%s %.2f</td><td>%s %.2f</td></tr>", escapeHTML(it.NombreProducto), escapeHTML(it.Tienda), it.Cantidad, currencySymbol, it.PrecioUnitario, currencySymbol, it.Subtotal))
	}
	return fmt.Sprintf(`<!doctype html><html><body style="font-family:Arial,sans-serif;color:#1f2937;">
<h2>Confirmación de orden #%d</h2>
<p>Hola %s, tu orden fue confirmada exitosamente.</p>
<p><strong>Fecha:</strong> %s</p>
<table border="1" cellpadding="6" cellspacing="0" style="border-collapse:collapse;width:100%%;">
<thead><tr><th>Producto</th><th>Tienda</th><th>Cantidad</th><th>Unitario</th><th>Subtotal</th></tr></thead>
<tbody>%s</tbody></table>
<p><strong>Total cobrado:</strong> %s %.2f</p>
<p><strong>Saldo restante:</strong> %s %.2f</p>
<p>Gracias por tu compra.<br/>E-Commerce Aggregator</p>
</body></html>`, p.OrdenID, escapeHTML(p.Nombre), p.Fecha.Format("2006-01-02 15:04:05"), rows.String(), currencySymbol, p.Total, currencySymbol, p.SaldoRestante)
}
func sanitizeHeader(v string) string {
	v = strings.ReplaceAll(v, "\r", "")
	v = strings.ReplaceAll(v, "\n", "")
	return strings.TrimSpace(v)
}

func escapeHTML(s string) string {
	r := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", "\"", "&quot;", "'", "&#39;")
	return r.Replace(s)
}
