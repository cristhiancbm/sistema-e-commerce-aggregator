package usuarios

import (
	"errors"
	"fmt"
	"net/mail"
	"strings"
)

// ErrValidacion indica que los datos de entrada no cumplen las reglas de negocio.
var ErrValidacion = errors.New("error de validacion")

// Service contiene la lógica de negocio para usuarios.
type Service struct {
	repo *Repository
}

// NewService crea un nuevo servicio de usuarios.
func NewService(repo *Repository) *Service {
	return &Service{repo: repo}
}

// Create valida y crea un nuevo usuario.
func (s *Service) Create(req CrearUsuarioRequest) (Usuario, error) {
	req.Nombre = strings.TrimSpace(req.Nombre)
	req.Correo = strings.TrimSpace(req.Correo)

	if err := validarNombre(req.Nombre); err != nil {
		return Usuario{}, err
	}
	if err := validarCorreo(req.Correo); err != nil {
		return Usuario{}, err
	}
	if err := validarSaldo(req.Saldo); err != nil {
		return Usuario{}, err
	}

	usuario, err := s.repo.Create(req)
	if err != nil {
		return Usuario{}, err
	}
	return usuario, nil
}

// GetAll retorna la lista completa de usuarios.
func (s *Service) GetAll() ([]Usuario, error) {
	return s.repo.GetAll()
}

// GetByID retorna un usuario por su ID.
func (s *Service) GetByID(id int64) (Usuario, error) {
	if id <= 0 {
		return Usuario{}, fmt.Errorf("%w: id inválido", ErrValidacion)
	}
	return s.repo.GetByID(id)
}

// Update valida y actualiza un usuario existente.
func (s *Service) Update(id int64, req ActualizarUsuarioRequest) (Usuario, error) {
	if id <= 0 {
		return Usuario{}, fmt.Errorf("%w: id inválido", ErrValidacion)
	}

	req.Nombre = strings.TrimSpace(req.Nombre)
	req.Correo = strings.TrimSpace(req.Correo)

	if err := validarNombre(req.Nombre); err != nil {
		return Usuario{}, err
	}
	if err := validarCorreo(req.Correo); err != nil {
		return Usuario{}, err
	}
	if err := validarSaldo(req.Saldo); err != nil {
		return Usuario{}, err
	}

	usuario, err := s.repo.Update(id, req)
	if err != nil {
		return Usuario{}, err
	}
	return usuario, nil
}

// Delete elimina un usuario por su ID.
func (s *Service) Delete(id int64) error {
	if id <= 0 {
		return fmt.Errorf("%w: id inválido", ErrValidacion)
	}
	return s.repo.Delete(id)
}

func validarNombre(nombre string) error {
	if strings.TrimSpace(nombre) == "" {
		return fmt.Errorf("%w: el nombre es obligatorio", ErrValidacion)
	}
	return nil
}

func validarCorreo(correo string) error {
	if strings.TrimSpace(correo) == "" {
		return fmt.Errorf("%w: el correo es obligatorio", ErrValidacion)
	}
	if _, err := mail.ParseAddress(correo); err != nil {
		return fmt.Errorf("%w: el correo no tiene un formato válido", ErrValidacion)
	}
	return nil
}

func validarSaldo(saldo float64) error {
	if saldo < 0 {
		return fmt.Errorf("%w: el saldo no puede ser negativo", ErrValidacion)
	}
	return nil
}
