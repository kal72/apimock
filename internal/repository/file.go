package repository

import (
	"apimock/internal/domain"
	"context"
	"github.com/jackc/pgx/v5"
)

func (r Repository) SaveFile(ctx context.Context, f domain.MockFile) error {
	_, err := r.Pool.Exec(ctx,
		`INSERT INTO mock_files(id, workspace_id, filename, content_type, size_bytes, data)
		 VALUES($1, $2, $3, $4, $5, $6)
		 ON CONFLICT(id) DO UPDATE SET filename=EXCLUDED.filename, content_type=EXCLUDED.content_type, size_bytes=EXCLUDED.size_bytes, data=EXCLUDED.data`,
		f.ID, f.WorkspaceID, f.Filename, f.ContentType, f.SizeBytes, f.Data,
	)
	return dbError(err)
}

func (r Repository) File(ctx context.Context, workspaceID, fileID string) (domain.MockFile, error) {
	var f domain.MockFile
	err := r.Pool.QueryRow(ctx,
		`SELECT id, workspace_id, filename, content_type, size_bytes, data, created_at
		 FROM mock_files WHERE workspace_id=$1 AND id=$2`,
		workspaceID, fileID,
	).Scan(&f.ID, &f.WorkspaceID, &f.Filename, &f.ContentType, &f.SizeBytes, &f.Data, &f.CreatedAt)
	if err == pgx.ErrNoRows {
		return domain.MockFile{}, domain.ErrNotFound
	}
	return f, err
}

func (r Repository) Files(ctx context.Context, workspaceID string) ([]domain.MockFile, error) {
	rows, err := r.Pool.Query(ctx,
		`SELECT id, workspace_id, filename, content_type, size_bytes, created_at
		 FROM mock_files WHERE workspace_id=$1 ORDER BY created_at DESC, id`,
		workspaceID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.MockFile{}
	for rows.Next() {
		var f domain.MockFile
		if err = rows.Scan(&f.ID, &f.WorkspaceID, &f.Filename, &f.ContentType, &f.SizeBytes, &f.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

func (r Repository) DeleteFile(ctx context.Context, workspaceID, fileID string) error {
	tag, err := r.Pool.Exec(ctx, `DELETE FROM mock_files WHERE workspace_id=$1 AND id=$2`, workspaceID, fileID)
	if err == nil && tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return err
}
