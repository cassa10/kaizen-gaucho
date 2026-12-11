package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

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

func (r UserRepository) UpdateLastLogin(ctx context.Context, userID string, at time.Time) error {
	if _, err := r.pool.Exec(ctx, `UPDATE users SET last_login_at = $2, updated_at = $2 WHERE id = $1`, userID, at); err != nil {
		return fmt.Errorf("actualizar último login: %w", err)
	}
	return nil
}

// UpdateTimezone guarda la zona del usuario y devuelve la cuenta. Sin fila, identidad.ErrNotFound.
func (r UserRepository) UpdateTimezone(ctx context.Context, userID, timezone string) (identidad.User, error) {
	return r.queryOne(ctx, `UPDATE users SET timezone = $2, updated_at = now() WHERE id = $1 RETURNING `+userColumns, userID, timezone)
}

func (r UserRepository) queryOne(ctx context.Context, sql string, args ...any) (identidad.User, error) {
	var u identidad.User
	var role, status string
	err := r.pool.QueryRow(ctx, sql, args...).Scan(&u.ID, &u.Email, &u.PasswordHash, &u.DisplayName, &role, &status, &u.Timezone, &u.LastLoginAt)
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
