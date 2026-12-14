package domain

import (
	"errors"
	"path/filepath"
	"strings"
	"time"
)

// MaxMockFileSize limits uploaded mock response files and multipart uploads to 10 MiB.
const MaxMockFileSize = 10 << 20

// MockFile represents a binary or text file uploaded to a workspace for mock download responses.
type MockFile struct {
	ID          string    `json:"id"`
	WorkspaceID string    `json:"workspace_id"`
	Filename    string    `json:"filename"`
	ContentType string    `json:"content_type"`
	SizeBytes   int       `json:"size_bytes"`
	Data        []byte    `json:"-"`
	CreatedAt   time.Time `json:"created_at"`
}

// SanitizeFilename strips directory components, control characters, and quotes to produce a safe download filename.
func SanitizeFilename(name string) string {
	name = strings.ReplaceAll(name, "\\", "/")
	name = filepath.Base(strings.TrimSpace(name))
	var b strings.Builder
	for _, r := range name {
		if r < 32 || r == 127 || r == '"' || r == '/' || r == '\\' {
			continue
		}
		b.WriteRune(r)
	}
	cleaned := strings.TrimSpace(b.String())
	if cleaned == "" || cleaned == "." || cleaned == ".." {
		return "download"
	}
	if len(cleaned) > 200 {
		cleaned = cleaned[:200]
	}
	return cleaned
}

func (f MockFile) Validate() error {
	if strings.TrimSpace(f.WorkspaceID) == "" {
		return errors.New("workspace ID is required")
	}
	name := strings.TrimSpace(f.Filename)
	if name == "" || len(name) > 255 || strings.ContainsAny(name, "/\\\r\n\x00") {
		return errors.New("filename must be 1–255 characters without path separators or control characters")
	}
	ct := strings.TrimSpace(f.ContentType)
	if ct == "" || len(ct) > 255 || strings.ContainsAny(ct, "\r\n\x00") {
		return errors.New("content type is required and must not contain control characters")
	}
	if f.SizeBytes <= 0 || len(f.Data) == 0 {
		return errors.New("file must not be empty")
	}
	if f.SizeBytes > MaxMockFileSize || len(f.Data) > MaxMockFileSize {
		return errors.New("file size must not exceed 10 MiB")
	}
	if f.SizeBytes != len(f.Data) {
		return errors.New("file size mismatch")
	}
	return nil
}
