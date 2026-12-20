package postgres

import (
	"bytes"
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Creations struct{ Pool *pgxpool.Pool }
type creationTxKey struct{}

// La reserva, el alta y la respuesta se confirman juntas. Un INSERT concurrente
// espera al primero. Si falla el handler, el rollback libera también la clave.
func (c Creations) CreateOnce(ctx context.Context, userID, key string, fingerprint []byte, create func(context.Context) []byte) (response []byte, conflict bool, err error) {
	tx, err := c.Pool.Begin(ctx)
	if err != nil {
		return nil, false, err
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	if _, err = tx.Exec(ctx, `DELETE FROM creation_keys WHERE user_id=$1 AND expires_at <= statement_timestamp()`, userID); err != nil {
		return nil, false, err
	}
	var saved []byte
	err = tx.QueryRow(ctx, `INSERT INTO creation_keys (user_id,request_key,fingerprint)
		VALUES ($1,$2,$3) ON CONFLICT (user_id,request_key) DO UPDATE SET request_key=excluded.request_key
		RETURNING fingerprint,response`, userID, key, fingerprint).Scan(&saved, &response)
	if err != nil {
		return nil, false, err
	}
	if !bytes.Equal(saved, fingerprint) {
		return nil, true, nil
	}
	if response == nil {
		response = create(context.WithValue(ctx, creationTxKey{}, tx))
		if response == nil {
			return nil, false, nil
		}
		if _, err = tx.Exec(ctx, `UPDATE creation_keys SET response=$3 WHERE user_id=$1 AND request_key=$2`, userID, key, response); err != nil {
			return nil, false, err
		}
	}
	return response, false, tx.Commit(ctx)
}

// Los repositorios que ya abren una transacción usan un savepoint dentro del alta.
// Las lecturas previas también usan la conexión reservada para no agotar el pool.
type creationDB interface {
	Begin(context.Context) (pgx.Tx, error)
	Exec(context.Context, string, ...any) (pgconn.CommandTag, error)
	Query(context.Context, string, ...any) (pgx.Rows, error)
	QueryRow(context.Context, string, ...any) pgx.Row
}

func creationDBFor(ctx context.Context, pool *pgxpool.Pool) creationDB {
	if tx, ok := ctx.Value(creationTxKey{}).(pgx.Tx); ok {
		return tx
	}
	return pool
}
