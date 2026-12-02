package usuarios

import "time"

// Usuario representa un usuario del sistema.
type Usuario struct {
	ID        int64     `json:"id"`
	Nombre    string    `json:"nombre"`
	Correo    string    `json:"correo"`
	Activo    bool      `json:"activo"`
	Saldo     float64   `json:"saldo"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// CrearUsuarioRequest representa la solicitud para crear un usuario.
type CrearUsuarioRequest struct {
	Nombre string  `json:"nombre"`
	Correo string  `json:"correo"`
	Activo *bool   `json:"activo"` // opcional; por defecto true si no se envía
	Saldo  float64 `json:"saldo"`
}

// ActualizarUsuarioRequest representa la solicitud para actualizar un usuario.
type ActualizarUsuarioRequest struct {
	Nombre string  `json:"nombre"`
	Correo string  `json:"correo"`
	Activo bool    `json:"activo"`
	Saldo  float64 `json:"saldo"`
}
