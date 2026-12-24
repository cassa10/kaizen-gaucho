package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/resource"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type ResourceRepository struct{ pool *pgxpool.Pool }

func NewResourceRepository(pool *pgxpool.Pool) ResourceRepository {
	return ResourceRepository{pool: pool}
}

func (r ResourceRepository) List(ctx context.Context, userID string) ([]resource.Resource, error) {
	rows, err := r.pool.Query(ctx, `SELECT id,name,description,archived FROM resources WHERE user_id=$1 ORDER BY id`, userID)
	if err != nil {
		return nil, fmt.Errorf("listar recursos: %w", err)
	}
	defer rows.Close()
	var result []resource.Resource
	for rows.Next() {
		var res resource.Resource
		if err := rows.Scan(&res.ID, &res.Name, &res.Description, &res.Archived); err != nil {
			return nil, fmt.Errorf("leer recurso: %w", err)
		}
		result = append(result, res)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("recorrer recursos: %w", err)
	}
	return result, nil
}

// Save devuelve el archivado que quedó guardado: al editar no cambia, así que no puede salir del request.
func (r ResourceRepository) Save(ctx context.Context, userID string, res resource.Resource) (resource.Resource, error) {
	var row pgx.Row
	if res.ID == "" {
		row = creationDBFor(ctx, r.pool).QueryRow(ctx, `INSERT INTO resources (user_id,name,description) VALUES ($1,$2,$3) RETURNING id,archived`, userID, res.Name, res.Description)
	} else {
		row = r.pool.QueryRow(ctx, `UPDATE resources SET name=$3,description=$4 WHERE user_id=$1 AND id=$2 RETURNING id,archived`, userID, res.ID, res.Name, res.Description)
	}
	if err := row.Scan(&res.ID, &res.Archived); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return resource.Resource{}, resource.ErrNotFound
		}
		return resource.Resource{}, fmt.Errorf("guardar recurso: %w", err)
	}
	return res, nil
}

func (r ResourceRepository) Delete(ctx context.Context, userID, id string) error {
	tag, err := r.pool.Exec(ctx, `DELETE FROM resources WHERE user_id=$1 AND id=$2`, userID, id)
	if err != nil {
		return fmt.Errorf("eliminar recurso: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return resource.ErrNotFound
	}
	return nil
}

func (r ResourceRepository) Archive(ctx context.Context, userID, id string) error {
	return r.setArchived(ctx, userID, id, true)
}

func (r ResourceRepository) Unarchive(ctx context.Context, userID, id string) error {
	return r.setArchived(ctx, userID, id, false)
}

// Repetir el cambio no cambia nada: el UPDATE cuenta la fila aunque el valor sea el mismo.
func (r ResourceRepository) setArchived(ctx context.Context, userID, id string, archived bool) error {
	tag, err := r.pool.Exec(ctx, `UPDATE resources SET archived=$3 WHERE user_id=$1 AND id=$2`, userID, id, archived)
	if err != nil {
		return fmt.Errorf("cambiar archivado del recurso: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return resource.ErrNotFound
	}
	return nil
}
