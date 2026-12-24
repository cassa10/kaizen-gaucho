package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/identidad"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// RefreshTokenRepository implementa outbound.RefreshTokenRepository sobre refresh_tokens (ADR-0004 §5-6).
type RefreshTokenRepository struct {
	pool *pgxpool.Pool
}

func NewRefreshTokenRepository(pool *pgxpool.Pool) RefreshTokenRepository {
	return RefreshTokenRepository{pool: pool}
}

const (
	refreshColumns = `id::text, user_id::text, family_id::text, token_hash, expires_at, revoked_at, replaced_by_id::text, COALESCE(user_agent, '')`
	// Insert no espera ningún bloqueo: created_at y updated_at quedan con su DEFAULT now(), que es el instante de la escritura. Rotate usa refreshInsertAt, con el instante leído después de su bloqueo.
	refreshInsert   = `INSERT INTO refresh_tokens (id, user_id, token_hash, family_id, expires_at, user_agent) VALUES ($1, $2, $3, $4, $5, NULLIF($6, ''))`
	refreshInsertAt = `INSERT INTO refresh_tokens (id, user_id, token_hash, family_id, expires_at, user_agent, created_at, updated_at) VALUES ($1, $2, $3, $4, $5, NULLIF($6, ''), $7, $7)`
)

// FindByHash es la excepción previa a auth: el hash del cookie no trae user_id.
func (r RefreshTokenRepository) FindByHash(ctx context.Context, tokenHash string) (identidad.RefreshToken, error) {
	return scanRefresh(r.pool.QueryRow(ctx, `SELECT `+refreshColumns+` FROM refresh_tokens WHERE token_hash = $1`, tokenHash))
}

// FindActive devuelve el token sin revocar de la familia.
func (r RefreshTokenRepository) FindActive(ctx context.Context, userID, familyID string) (identidad.RefreshToken, error) {
	return scanRefresh(r.pool.QueryRow(ctx, `SELECT `+refreshColumns+` FROM refresh_tokens WHERE user_id = $1 AND family_id = $2 AND revoked_at IS NULL`, userID, familyID))
}

func scanRefresh(row pgx.Row) (identidad.RefreshToken, error) {
	var t identidad.RefreshToken
	err := row.Scan(&t.ID, &t.UserID, &t.FamilyID, &t.TokenHash, &t.ExpiresAt, &t.RevokedAt, &t.ReplacedByID, &t.UserAgent)
	if errors.Is(err, pgx.ErrNoRows) {
		return identidad.RefreshToken{}, identidad.ErrNotFound
	}
	if err != nil {
		return identidad.RefreshToken{}, fmt.Errorf("leer refresh: %w", err)
	}
	return t, nil
}

func (r RefreshTokenRepository) Insert(ctx context.Context, t identidad.RefreshToken) error {
	if _, err := r.pool.Exec(ctx, refreshInsert, t.ID, t.UserID, t.TokenHash, t.FamilyID, t.ExpiresAt, t.UserAgent); err != nil {
		return fmt.Errorf("insertar refresh: %w", err)
	}
	return nil
}

// lockFamily serializa las rotaciones y revocaciones de una familia bloqueando su primera fila, que no cambia. Sin esto, bajo READ COMMITTED una rotación simultánea con un logout puede dejar un token vivo (ADR-0026).
func lockFamily(ctx context.Context, tx pgx.Tx, userID, familyID string) error {
	if _, err := tx.Exec(ctx, `SELECT 1 FROM refresh_tokens WHERE user_id = $1 AND family_id = $2 ORDER BY created_at, id LIMIT 1 FOR UPDATE`, userID, familyID); err != nil {
		return fmt.Errorf("bloquear primera fila de la familia: %w", err)
	}
	return nil
}

// Rotate corre en una transacción: bloquea la familia y el token anterior, lee el instante después de esas esperas y con él sella la fila nueva y la revocación. Si la revocación no toca ninguna fila (ya estaba revocado), deshace todo y devuelve ErrAlreadyRotated.
func (r RefreshTokenRepository) Rotate(ctx context.Context, userID, oldID string, next identidad.RefreshToken) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("abrir transacción: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }() // no-op después de Commit

	if err := lockFamily(ctx, tx, userID, next.FamilyID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `SELECT 1 FROM refresh_tokens WHERE id = $1 AND user_id = $2 FOR UPDATE`, oldID, userID); err != nil {
		return fmt.Errorf("bloquear refresh anterior: %w", err)
	}
	at, err := clockAfterLock(ctx, tx)
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, refreshInsertAt, next.ID, next.UserID, next.TokenHash, next.FamilyID, next.ExpiresAt, next.UserAgent, at); err != nil {
		return fmt.Errorf("insertar refresh nuevo: %w", err)
	}
	tag, err := tx.Exec(ctx,
		`UPDATE refresh_tokens SET revoked_at = $3, replaced_by_id = $4, updated_at = $3 WHERE id = $1 AND user_id = $2 AND revoked_at IS NULL`,
		oldID, userID, at, next.ID)
	if err != nil {
		return fmt.Errorf("revocar refresh anterior: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return identidad.ErrAlreadyRotated
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("confirmar rotación: %w", err)
	}
	return nil
}

// RevokeFamily revoca los vigentes de la familia. Bloquea la familia y sus vigentes, lee el instante después de esas esperas y revoca con él: revoked_at y updated_at son el mismo instante. Es idempotente.
func (r RefreshTokenRepository) RevokeFamily(ctx context.Context, userID, familyID string) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("abrir transacción: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }() // no-op después de Commit

	if err := lockFamily(ctx, tx, userID, familyID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `SELECT 1 FROM refresh_tokens WHERE user_id = $1 AND family_id = $2 AND revoked_at IS NULL ORDER BY id FOR UPDATE`, userID, familyID); err != nil {
		return fmt.Errorf("bloquear familia: %w", err)
	}
	at, err := clockAfterLock(ctx, tx)
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE refresh_tokens SET revoked_at = $3, updated_at = $3 WHERE user_id = $1 AND family_id = $2 AND revoked_at IS NULL`, userID, familyID, at); err != nil {
		return fmt.Errorf("revocar familia: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("confirmar revocación de la familia: %w", err)
	}
	return nil
}
