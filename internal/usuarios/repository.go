package usuarios

import (
	"database/sql"
	"errors"
	"fmt"

	"github.com/go-sql-driver/mysql"
)

// Errores de dominio del repositorio de usuarios.
var (
	ErrUsuarioNoEncontrado = errors.New("usuario no encontrado")
	ErrCorreoDuplicado     = errors.New("el correo ya está registrado")
	ErrUsuarioConOrdenes   = errors.New("no se puede eliminar el usuario porque tiene órdenes asociadas")
)

// Repository define las operaciones de acceso a datos para usuarios.
type Repository struct {
	db *sql.DB
}

// NewRepository crea un nuevo repositorio de usuarios.
func NewRepository(db *sql.DB) *Repository {
	return &Repository{db: db}
}

// Create inserta un nuevo usuario y retorna el registro creado.
func (r *Repository) Create(req CrearUsuarioRequest) (Usuario, error) {
	activo := true
	if req.Activo != nil {
		activo = *req.Activo
	}

	result, err := r.db.Exec(
		`INSERT INTO usuarios (nombre, correo, activo, saldo) VALUES (?, ?, ?, ?)`,
		req.Nombre, req.Correo, activo, req.Saldo,
	)
	if err != nil {
		if isDuplicateEmailError(err) {
			return Usuario{}, ErrCorreoDuplicado
		}
		return Usuario{}, fmt.Errorf("error al crear usuario: %w", err)
	}

	id, err := result.LastInsertId()
	if err != nil {
		return Usuario{}, fmt.Errorf("error al obtener id del usuario creado: %w", err)
	}

	return r.GetByID(id)
}

// GetAll retorna todos los usuarios ordenados por id.
func (r *Repository) GetAll() ([]Usuario, error) {
	rows, err := r.db.Query(
		`SELECT id, nombre, correo, activo, saldo, created_at, updated_at FROM usuarios ORDER BY id ASC`,
	)
	if err != nil {
		return nil, fmt.Errorf("error al listar usuarios: %w", err)
	}
	defer rows.Close()

	var usuarios []Usuario
	for rows.Next() {
		var u Usuario
		if err := rows.Scan(&u.ID, &u.Nombre, &u.Correo, &u.Activo, &u.Saldo, &u.CreatedAt, &u.UpdatedAt); err != nil {
			return nil, fmt.Errorf("error al escanear usuario: %w", err)
		}
		usuarios = append(usuarios, u)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error al iterar usuarios: %w", err)
	}
	if usuarios == nil {
		usuarios = []Usuario{}
	}
	return usuarios, nil
}

// GetByID retorna un usuario por su ID.
func (r *Repository) GetByID(id int64) (Usuario, error) {
	var u Usuario
	err := r.db.QueryRow(
		`SELECT id, nombre, correo, activo, saldo, created_at, updated_at FROM usuarios WHERE id = ?`,
		id,
	).Scan(&u.ID, &u.Nombre, &u.Correo, &u.Activo, &u.Saldo, &u.CreatedAt, &u.UpdatedAt)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return Usuario{}, ErrUsuarioNoEncontrado
		}
		return Usuario{}, fmt.Errorf("error al obtener usuario: %w", err)
	}
	return u, nil
}

// GetByCorreo retorna un usuario por su correo.
func (r *Repository) GetByCorreo(correo string) (Usuario, error) {
	var u Usuario
	err := r.db.QueryRow(
		`SELECT id, nombre, correo, activo, saldo, created_at, updated_at FROM usuarios WHERE correo = ?`,
		correo,
	).Scan(&u.ID, &u.Nombre, &u.Correo, &u.Activo, &u.Saldo, &u.CreatedAt, &u.UpdatedAt)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return Usuario{}, ErrUsuarioNoEncontrado
		}
		return Usuario{}, fmt.Errorf("error al obtener usuario por correo: %w", err)
	}
	return u, nil
}

// Update actualiza los datos de un usuario existente y retorna el registro actualizado.
func (r *Repository) Update(id int64, req ActualizarUsuarioRequest) (Usuario, error) {
	result, err := r.db.Exec(
		`UPDATE usuarios SET nombre = ?, correo = ?, activo = ?, saldo = ? WHERE id = ?`,
		req.Nombre, req.Correo, req.Activo, req.Saldo, id,
	)
	if err != nil {
		if isDuplicateEmailError(err) {
			return Usuario{}, ErrCorreoDuplicado
		}
		return Usuario{}, fmt.Errorf("error al actualizar usuario: %w", err)
	}

	affected, err := result.RowsAffected()
	if err != nil {
		return Usuario{}, fmt.Errorf("error al verificar actualización: %w", err)
	}
	if affected == 0 {
		// Verificar si el usuario existe; si no, reportar no encontrado.
		if _, err := r.GetByID(id); err != nil {
			return Usuario{}, err
		}
	}

	return r.GetByID(id)
}

// Delete realiza un soft delete: marca al usuario como inactivo para conservar historial.
func (r *Repository) Delete(id int64) error {
	result, err := r.db.Exec(`UPDATE usuarios SET activo = FALSE WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("error al desactivar usuario: %w", err)
	}

	affected, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("error al verificar desactivación: %w", err)
	}
	if affected == 0 {
		// Si no hubo cambio, confirmar si existe (ya inactivo) o no existe.
		if _, err := r.GetByID(id); err != nil {
			return err
		}
		return nil
	}
	return nil
}

// isDuplicateEmailError detecta errores de correo duplicado en MySQL (Error 1062).
func isDuplicateEmailError(err error) bool {
	var mysqlErr *mysql.MySQLError
	if errors.As(err, &mysqlErr) {
		return mysqlErr.Number == 1062
	}
	return false
}
