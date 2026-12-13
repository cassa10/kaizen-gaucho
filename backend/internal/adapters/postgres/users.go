package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/identidad"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// pgUniqueViolation es SQLSTATE 23505 (unique_violation).
const pgUniqueViolation = "23505"

// UserRepository implementa outbound.UserRepository sobre la tabla users.
type UserRepository struct {
	pool *pgxpool.Pool
}

func NewUserRepository(pool *pgxpool.Pool) UserRepository {
	return UserRepository{pool: pool}
}

// userColumns devuelve uuid como texto: el dominio trabaja con IDs string.
const userColumns = `id::text, email::text, password_hash, display_name, role, status, timezone, last_login_at`

func (r UserRepository) FindByEmail(ctx context.Context, email string) (identidad.User, error) {
	return r.queryOne(ctx, `SELECT `+userColumns+` FROM users WHERE email = $1`, email)
}

func (r UserRepository) FindByID(ctx context.Context, id string) (identidad.User, error) {
	return r.queryOne(ctx, `SELECT `+userColumns+` FROM users WHERE id = $1`, id)
}

func (r UserRepository) ExistsAdmin(ctx context.Context) (bool, error) {
	var exists bool
	if err := r.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM users WHERE role = 'admin')`).Scan(&exists); err != nil {
		return false, fmt.Errorf("consultar admin: %w", err)
	}
	return exists, nil
}

// Create no escribe timezone: queda el default de la base.
func (r UserRepository) Create(ctx context.Context, u identidad.User) error {
	_, err := r.pool.Exec(ctx,
		`INSERT INTO users (id, email, password_hash, display_name, role, status) VALUES ($1, $2, $3, $4, $5, $6)`,
		u.ID, u.Email, u.PasswordHash, u.DisplayName, string(u.Role), string(u.Status))
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == pgUniqueViolation {
		switch pgErr.ConstraintName {
		case "users_email_key":
			return identidad.ErrEmailTaken
		case "users_single_admin":
			return identidad.ErrAdminExists
		}
	}
	if err != nil {
		return fmt.Errorf("insertar usuario: %w", err)
	}
	return nil
}

// UpdateLastLogin guarda el último login. Bloquea la fila del usuario y lee el instante después de esa espera: last_login_at y updated_at son ese mismo instante. El bloqueo es FOR NO KEY UPDATE, el mismo que toma el UPDATE: así no frena los INSERT que solo referencian la fila por FK.
func (r UserRepository) UpdateLastLogin(ctx context.Context, userID string) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("abrir transacción: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }() // no-op después de Commit

	if _, err := tx.Exec(ctx, `SELECT 1 FROM users WHERE id = $1 FOR NO KEY UPDATE`, userID); err != nil {
		return fmt.Errorf("bloquear usuario: %w", err)
	}
	at, err := clockAfterLock(ctx, tx)
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE users SET last_login_at = $2, updated_at = $2 WHERE id = $1`, userID, at); err != nil {
		return fmt.Errorf("actualizar último login: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("confirmar último login: %w", err)
	}
	return nil
}

// UpdateTimezone guarda la zona del usuario y devuelve la cuenta. Bloquea la fila, lee el instante después de esa espera y la actualiza con él. Sin fila, identidad.ErrNotFound. El bloqueo es FOR NO KEY UPDATE, el mismo que toma el UPDATE: así no frena los INSERT que solo referencian la fila por FK.
func (r UserRepository) UpdateTimezone(ctx context.Context, userID, timezone string) (identidad.User, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return identidad.User{}, fmt.Errorf("abrir transacción: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }() // no-op después de Commit

	locked, err := tx.Exec(ctx, `SELECT 1 FROM users WHERE id = $1 FOR NO KEY UPDATE`, userID)
	if err != nil {
		return identidad.User{}, fmt.Errorf("bloquear usuario: %w", err)
	}
	if locked.RowsAffected() == 0 {
		return identidad.User{}, identidad.ErrNotFound
	}
	at, err := clockAfterLock(ctx, tx)
	if err != nil {
		return identidad.User{}, err
	}
	u, err := scanUser(tx.QueryRow(ctx, `UPDATE users SET timezone = $2, updated_at = $3 WHERE id = $1 RETURNING `+userColumns, userID, timezone, at))
	if err != nil {
		return identidad.User{}, fmt.Errorf("guardar zona: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return identidad.User{}, fmt.Errorf("confirmar zona: %w", err)
	}
	return u, nil
}

func (r UserRepository) queryOne(ctx context.Context, sql string, args ...any) (identidad.User, error) {
	return scanUser(r.pool.QueryRow(ctx, sql, args...))
}

// scanUser lee una fila con userColumns. Sin fila, identidad.ErrNotFound.
func scanUser(row pgx.Row) (identidad.User, error) {
	var u identidad.User
	var role, status string
	err := row.Scan(&u.ID, &u.Email, &u.PasswordHash, &u.DisplayName, &role, &status, &u.Timezone, &u.LastLoginAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return identidad.User{}, identidad.ErrNotFound
	}
	if err != nil {
		return identidad.User{}, fmt.Errorf("leer usuario: %w", err)
	}
	u.Role = identidad.Role(role)
	u.Status = identidad.Status(status)
	return u, nil
}
