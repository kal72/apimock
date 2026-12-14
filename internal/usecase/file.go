package usecase

import (
	"apimock/internal/domain"
	"context"
	"fmt"
	"mime"
	"net/http"
	"path/filepath"
	"strings"
	"time"
)

type FileRepository interface {
	SaveFile(context.Context, domain.MockFile) error
	File(context.Context, string, string) (domain.MockFile, error)
	Files(context.Context, string) ([]domain.MockFile, error)
	DeleteFile(context.Context, string, string) error
}

func (s Service) FileRepository() (FileRepository, bool) {
	repo, ok := s.Repo.(FileRepository)
	return repo, ok
}

func (s Service) SaveFile(ctx context.Context, workspaceID, filename, contentType string, data []byte) (domain.MockFile, error) {
	repo, ok := s.FileRepository()
	if !ok {
		return domain.MockFile{}, fmt.Errorf("%w: file storage is not configured", domain.ErrValidation)
	}
	cleanName := domain.SanitizeFilename(filename)
	ct := strings.TrimSpace(contentType)
	if ct == "" || ct == "application/octet-stream" {
		if extType := mime.TypeByExtension(filepath.Ext(cleanName)); extType != "" {
			ct = extType
		} else if len(data) > 0 {
			ct = http.DetectContentType(data)
		} else {
			ct = "application/octet-stream"
		}
	}
	if parsed, _, err := mime.ParseMediaType(ct); err == nil && parsed != "" {
		ct = parsed
	}
	item := domain.MockFile{
		ID:          ID(),
		WorkspaceID: workspaceID,
		Filename:    cleanName,
		ContentType: ct,
		SizeBytes:   len(data),
		Data:        data,
		CreatedAt:   time.Now().UTC(),
	}
	if err := item.Validate(); err != nil {
		return domain.MockFile{}, fmt.Errorf("%w: %s", domain.ErrValidation, err)
	}
	if err := repo.SaveFile(ctx, item); err != nil {
		return domain.MockFile{}, err
	}
	return item, nil
}

func (s Service) File(ctx context.Context, workspaceID, fileID string) (domain.MockFile, error) {
	repo, ok := s.FileRepository()
	if !ok {
		return domain.MockFile{}, domain.ErrNotFound
	}
	return repo.File(ctx, workspaceID, fileID)
}

func (s Service) Files(ctx context.Context, workspaceID string) ([]domain.MockFile, error) {
	repo, ok := s.FileRepository()
	if !ok {
		return []domain.MockFile{}, nil
	}
	return repo.Files(ctx, workspaceID)
}

func (s Service) DeleteFile(ctx context.Context, workspaceID, fileID string) error {
	repo, ok := s.FileRepository()
	if !ok {
		return domain.ErrNotFound
	}
	return repo.DeleteFile(ctx, workspaceID, fileID)
}

// ContentDispositionHeader formats a safe Content-Disposition header value.
func ContentDispositionHeader(disposition, filename string) string {
	disp := strings.ToLower(strings.TrimSpace(disposition))
	if disp != "inline" {
		disp = "attachment"
	}
	safeName := domain.SanitizeFilename(filename)
	formatted := mime.FormatMediaType(disp, map[string]string{"filename": safeName})
	if formatted == "" {
		return fmt.Sprintf(`%s; filename="download"`, disp)
	}
	return formatted
}

func hasHeaderFold(headers map[string]string, target string) bool {
	for k := range headers {
		if strings.EqualFold(k, target) {
			return true
		}
	}
	return false
}
