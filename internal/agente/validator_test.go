package agente

import (
	"context"
	"fmt"
	"testing"
)

type fakeUsuarioReader struct {
	usuarios map[int64]UsuarioValida
}

func (f fakeUsuarioReader) ObtenerUsuario(_ context.Context, id int64) (UsuarioValida, error) {
	u, ok := f.usuarios[id]
	if !ok {
		return UsuarioValida{}, fmt.Errorf("usuario no encontrado")
	}
	return u, nil
}

type fakeProductoReader struct {
	productos map[int64]ProductoValida
}

func (f fakeProductoReader) ObtenerProducto(_ context.Context, id int64) (ProductoValida, error) {
	p, ok := f.productos[id]
	if !ok {
		return ProductoValida{}, fmt.Errorf("producto no encontrado")
	}
	return p, nil
}

func TestValidarCrearOrden_UsuarioInactivo(t *testing.T) {
	v := NewOrderValidator(
		fakeUsuarioReader{usuarios: map[int64]UsuarioValida{1: {ID: 1, Activo: false, Saldo: 500}}},
		fakeProductoReader{productos: map[int64]ProductoValida{10: {ID: 10, Nombre: "Laptop", Precio: 100, Stock: 5}}},
	)

	res, _, err := v.ValidarCrearOrden(context.Background(), CrearOrdenValida{
		UsuarioID: 1,
		Items:     []ItemOrdenValida{{ProductoID: 10, Cantidad: 1}},
	})
	if err != nil {
		t.Fatalf("error inesperado: %v", err)
	}
	if res.Permitido {
		t.Fatalf("se esperaba rechazo, got permitido=true")
	}
	if res.CodigoError != CodigoUsuarioInactivo {
		t.Fatalf("codigo esperado %s, got %s", CodigoUsuarioInactivo, res.CodigoError)
	}
}

func TestValidarCrearOrden_ProductoAgotadoOStockInsuficiente(t *testing.T) {
	v := NewOrderValidator(
		fakeUsuarioReader{usuarios: map[int64]UsuarioValida{1: {ID: 1, Activo: true, Saldo: 500}}},
		fakeProductoReader{productos: map[int64]ProductoValida{
			10: {ID: 10, Nombre: "Mouse", Precio: 20, Stock: 0},
			11: {ID: 11, Nombre: "Teclado", Precio: 30, Stock: 1},
		}},
	)

	// Agotado (stock = 0)
	res, _, err := v.ValidarCrearOrden(context.Background(), CrearOrdenValida{
		UsuarioID: 1,
		Items:     []ItemOrdenValida{{ProductoID: 10, Cantidad: 1}},
	})
	if err != nil {
		t.Fatalf("error inesperado: %v", err)
	}
	if res.Permitido || res.CodigoError != CodigoProductoAgotado {
		t.Fatalf("esperado PRODUCTO_AGOTADO, got permitido=%v codigo=%s detalle=%s", res.Permitido, res.CodigoError, res.Detalle)
	}

	// Stock menor al solicitado
	res2, _, err := v.ValidarCrearOrden(context.Background(), CrearOrdenValida{
		UsuarioID: 1,
		Items:     []ItemOrdenValida{{ProductoID: 11, Cantidad: 2}},
	})
	if err != nil {
		t.Fatalf("error inesperado: %v", err)
	}
	if res2.Permitido || res2.CodigoError != CodigoStockInsuficiente {
		t.Fatalf("esperado STOCK_INSUFICIENTE, got permitido=%v codigo=%s detalle=%s", res2.Permitido, res2.CodigoError, res2.Detalle)
	}
}

func TestValidarCrearOrden_SaldoInsuficiente(t *testing.T) {
	v := NewOrderValidator(
		fakeUsuarioReader{usuarios: map[int64]UsuarioValida{1: {ID: 1, Activo: true, Saldo: 50}}},
		fakeProductoReader{productos: map[int64]ProductoValida{10: {ID: 10, Nombre: "Monitor", Precio: 30, Stock: 10}}},
	)

	res, _, err := v.ValidarCrearOrden(context.Background(), CrearOrdenValida{
		UsuarioID: 1,
		Items:     []ItemOrdenValida{{ProductoID: 10, Cantidad: 2}}, // total 60, saldo 50
	})
	if err != nil {
		t.Fatalf("error inesperado: %v", err)
	}
	if res.Permitido || res.CodigoError != CodigoSaldoInsuficiente {
		t.Fatalf("esperado SALDO_INSUFICIENTE, got permitido=%v codigo=%s detalle=%s", res.Permitido, res.CodigoError, res.Detalle)
	}
	if res.Detalle == "" {
		t.Fatalf("se esperaba detalle con saldo vs total")
	}
}

func TestValidarCrearOrden_Aprobada(t *testing.T) {
	v := NewOrderValidator(
		fakeUsuarioReader{usuarios: map[int64]UsuarioValida{1: {ID: 1, Activo: true, Saldo: 500}}},
		fakeProductoReader{productos: map[int64]ProductoValida{
			10: {ID: 10, Nombre: "Mouse", Precio: 20, Stock: 10},
			11: {ID: 11, Nombre: "Teclado", Precio: 30, Stock: 10},
		}},
	)

	res, consolidados, err := v.ValidarCrearOrden(context.Background(), CrearOrdenValida{
		UsuarioID: 1,
		Items: []ItemOrdenValida{
			{ProductoID: 10, Cantidad: 1},
			{ProductoID: 11, Cantidad: 2},
			{ProductoID: 10, Cantidad: 1}, // repetido, debe consolidarse
		},
	})
	if err != nil {
		t.Fatalf("error inesperado: %v", err)
	}
	if !res.Permitido {
		t.Fatalf("se esperaba aprobación, got codigo=%s detalle=%s", res.CodigoError, res.Detalle)
	}
	if len(consolidados) != 2 {
		t.Fatalf("se esperaban 2 items consolidados, got %d", len(consolidados))
	}
}
