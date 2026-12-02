package notificaciones

import (
	"net/smtp"
	"strings"
	"testing"
	"time"
)

func TestBuildMessage_ContieneDatosOrden(t *testing.T) {
	payload := ConfirmacionOrdenPayload{
		Nombre:        "Cristhian",
		Correo:        "cris@example.com",
		SaldoRestante: 80.50,
		OrdenID:       123,
		Total:         19.50,
		Fecha:         time.Date(2026, 12, 2, 10, 30, 0, 0, time.UTC),
		Productos: []ConfirmacionOrdenProducto{
			{NombreProducto: "Mouse Gamer", Tienda: "tienda-01-electronica", Cantidad: 1, PrecioUnitario: 19.50, Subtotal: 19.50},
		},
	}

	msg, err := BuildMessage(payload, "ventas@example.com", "E-Commerce Aggregator", "$")
	if err != nil {
		t.Fatalf("error inesperado: %v", err)
	}
	body := string(msg)
	checks := []string{"Cristhian", "#123", "Mouse Gamer", "tienda-01-electronica", "19.50", "80.50", "Total cobrado"}
	for _, c := range checks {
		if !strings.Contains(body, c) {
			t.Fatalf("el mensaje no contiene %q", c)
		}
	}
}

func TestNotificarOrdenAsync_NoBloquea(t *testing.T) {
	s := NewEmailService("smtp.example.com", "587", "user", "pass", "from@example.com", "Sender", "$", nil)

	started := make(chan struct{}, 1)
	release := make(chan struct{})
	s.sendFn = func(addr string, a smtp.Auth, from string, to []string, msg []byte) error {
		started <- struct{}{}
		<-release
		return nil
	}

	payload := ConfirmacionOrdenPayload{
		Nombre: "Test", Correo: "test@example.com", SaldoRestante: 10, OrdenID: 1, Total: 5, Fecha: time.Now(),
		Productos: []ConfirmacionOrdenProducto{{NombreProducto: "P", Tienda: "T", Cantidad: 1, PrecioUnitario: 5, Subtotal: 5}},
	}

	done := make(chan struct{})
	go func() {
		s.NotificarOrdenAsync(payload)
		close(done)
	}()

	select {
	case <-done:
		// ok, retornó inmediatamente
	case <-time.After(500 * time.Millisecond):
		t.Fatal("NotificarOrdenAsync bloqueó la llamada")
	}

	select {
	case <-started:
		// el envío async se inició
	case <-time.After(2 * time.Second):
		t.Fatal("el envío asíncrono no se inició")
	}

	close(release)
	s.Wait()
}
