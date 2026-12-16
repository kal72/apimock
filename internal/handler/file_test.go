package handler

import (
	"apimock/internal/config"
	"apimock/internal/domain"
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func uploadMultipartFile(t *testing.T, router http.Handler, url, field, filename string, content []byte) *httptest.ResponseRecorder {
	t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, err := writer.CreateFormFile(field, filename)
	if err != nil {
		t.Fatalf("create form file: %v", err)
	}
	if _, err := part.Write(content); err != nil {
		t.Fatalf("write form file: %v", err)
	}
	writer.Close()
	req := httptest.NewRequest(http.MethodPost, url, &body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	return w
}

func TestMockFileUploadDownloadAndPublicServing(t *testing.T) {
	h := configuredHandler(config.Config{})
	repo := h.Service.Repo.(*testRepository)
	repo.workspaces[0].PublicDocs = true
	router := h.Routes()

	pdfBytes := []byte("%PDF-1.4\n%Mocklab sample binary content\n%%EOF\n")
	w := uploadMultipartFile(t, router, "/api/workspaces/w1/files", "file", "../invoice 2026.pdf", pdfBytes)
	if w.Code != http.StatusOK {
		t.Fatalf("upload status=%d body=%s", w.Code, w.Body.String())
	}
	var uploaded domain.MockFile
	if err := json.Unmarshal(w.Body.Bytes(), &uploaded); err != nil {
		t.Fatalf("decode upload response: %v", err)
	}
	if uploaded.ID == "" || uploaded.Filename != "invoice 2026.pdf" || uploaded.SizeBytes != len(pdfBytes) {
		t.Fatalf("unexpected uploaded metadata: %+v", uploaded)
	}

	// List files in workspace.
	w = httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/workspaces/w1/files", nil))
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), uploaded.ID) {
		t.Fatalf("list files failed: %d %s", w.Code, w.Body.String())
	}

	// Download via management API.
	w = httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/workspaces/w1/files/"+uploaded.ID, nil))
	if w.Code != http.StatusOK {
		t.Fatalf("download status=%d", w.Code)
	}
	if !bytes.Equal(w.Body.Bytes(), pdfBytes) {
		t.Fatalf("downloaded bytes mismatch")
	}
	if !strings.Contains(w.Header().Get("Content-Disposition"), "attachment") {
		t.Fatalf("expected attachment disposition, got %q", w.Header().Get("Content-Disposition"))
	}

	// Unreferenced file must not be accessible on public docs.
	w = httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/share/demo/files/"+uploaded.ID, nil))
	if w.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for unreferenced public file, got %d", w.Code)
	}

	// Attach uploaded file to endpoint response node.
	flow := domain.DefaultFlow()
	flow.Nodes[1].Config = domain.Config{
		ResponseMode:    "file",
		Status:          200,
		FileID:          uploaded.ID,
		FileName:        "custom-report.pdf",
		FileContentType: "application/pdf",
		FileSize:        len(pdfBytes),
		FileDisposition: "attachment",
	}
	repo.endpoints[0].Flow = flow

	// Public mock endpoint returns exact binary bytes and headers.
	w = httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/public/demo/products/123", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("public mock file status=%d body=%s", w.Code, w.Body.String())
	}
	if !bytes.Equal(w.Body.Bytes(), pdfBytes) {
		t.Fatalf("public mock binary body mismatch")
	}
	if w.Header().Get("Content-Type") != "application/pdf" {
		t.Fatalf("unexpected Content-Type: %q", w.Header().Get("Content-Type"))
	}
	if !strings.Contains(w.Header().Get("Content-Disposition"), "custom-report.pdf") {
		t.Fatalf("unexpected Content-Disposition: %q", w.Header().Get("Content-Disposition"))
	}

	// HEAD request on management file download returns headers and Content-Length without body.
	w = httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest(http.MethodHead, "/api/workspaces/w1/files/"+uploaded.ID, nil))
	if w.Code != http.StatusOK || w.Body.Len() != 0 {
		t.Fatalf("HEAD management file failed: status=%d len=%d", w.Code, w.Body.Len())
	}

	// Referenced file is downloadable on public docs when enabled.
	w = httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/share/demo/files/"+uploaded.ID, nil))
	if w.Code != http.StatusOK || !bytes.Equal(w.Body.Bytes(), pdfBytes) {
		t.Fatalf("public docs file download failed: status=%d", w.Code)
	}

	// Delete file via management API.
	w = httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest(http.MethodDelete, "/api/workspaces/w1/files/"+uploaded.ID, nil))
	if w.Code != http.StatusOK {
		t.Fatalf("delete file status=%d body=%s", w.Code, w.Body.String())
	}
	w = httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/public/demo/products/123", nil))
	if w.Code != http.StatusNotFound {
		t.Fatalf("expected 404 after file deletion, got %d", w.Code)
	}
}

func TestMultipartFileUploadMatchingAndLargeUpload(t *testing.T) {
	h := configuredHandler(config.Config{})
	repo := h.Service.Repo.(*testRepository)
	repo.endpoints[0].Method = "POST"
	flow := domain.DefaultFlow()
	flow.Nodes[1].Config.ResponseMode = "dynamic"
	flow.Nodes[1].Config.Body = `{"uploaded":"{{ request.form.document }}"}`
	flow.Nodes = append(flow.Nodes,
		domain.Node{
			ID:   "check-file",
			Type: "condition",
			Config: domain.Config{
				ConditionType: "body",
				Match:         "all",
				BodyMode:      "form",
				Rules: []domain.ConditionRule{
					{Field: "document", Operator: "contains", Value: ".pdf", Required: true},
				},
			},
		},
		domain.Node{
			ID:   "bad-file",
			Type: "response",
			Config: domain.Config{
				Status: 400,
				Body:   `{"error":"pdf required"}`,
			},
		},
	)
	flow.Edges = []domain.Edge{
		{From: "request", To: "check-file"},
		{From: "check-file", To: "response", Branch: "true"},
		{From: "check-file", To: "bad-file", Branch: "false"},
	}
	repo.endpoints[0].Flow = flow
	router := h.Routes()

	// Upload a 1.5 MiB PDF file via multipart/form-data (exceeds 1 MiB JSON limit, within 10 MiB multipart limit).
	largePDF := bytes.Repeat([]byte("A"), (1<<20)+(512<<10))
	w := uploadMultipartFile(t, router, "/public/demo/products/123", "document", "contract.pdf", largePDF)
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200 for 1.5 MiB PDF upload, got %d: %s", w.Code, w.Body.String())
	}
	if !strings.Contains(w.Body.String(), `"uploaded":"contract.pdf"`) {
		t.Fatalf("expected dynamic interpolation of uploaded filename, got %s", w.Body.String())
	}

	// Uploading a non-PDF file fails the condition and returns 400.
	w = uploadMultipartFile(t, router, "/public/demo/products/123", "document", "notes.txt", []byte("hello"))
	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for non-PDF upload, got %d: %s", w.Code, w.Body.String())
	}
}

func TestFileUploadConditionTypeExistsFormatAndMIME(t *testing.T) {
	h := configuredHandler(config.Config{})
	repo := h.Service.Repo.(*testRepository)
	repo.endpoints[0].Method = "POST"
	flow := domain.DefaultFlow()
	flow.Nodes[1].Config.Body = `{"ok":true}`
	flow.Nodes = append(flow.Nodes,
		domain.Node{
			ID:   "file-check",
			Type: "condition",
			Config: domain.Config{
				ConditionType: "file",
				Match:         "all",
				Rules: []domain.ConditionRule{
					{Field: "avatar", Operator: "exists", Required: true},
					{Field: "avatar", Operator: "file_format", Value: "png, jpg, jpeg", Required: true},
					{Field: "avatar", Operator: "content_type", Value: "image/*", Required: true},
				},
			},
		},
		domain.Node{
			ID:   "invalid-upload",
			Type: "response",
			Config: domain.Config{
				Status: 422,
				Body:   `{"error":"valid image file required"}`,
			},
		},
	)
	flow.Edges = []domain.Edge{
		{From: "request", To: "file-check"},
		{From: "file-check", To: "response", Branch: "true"},
		{From: "file-check", To: "invalid-upload", Branch: "false"},
	}
	repo.endpoints[0].Flow = flow
	router := h.Routes()

	// Valid PNG upload matches exists + file_format + content_type image/*.
	w := uploadMultipartFile(t, router, "/public/demo/products/123", "avatar", "photo.PNG", []byte("fake-png-bytes"))
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200 for PNG upload, got %d: %s", w.Code, w.Body.String())
	}

	// Wrong file format (PDF) returns 422.
	w = uploadMultipartFile(t, router, "/public/demo/products/123", "avatar", "doc.pdf", []byte("%PDF-1.4"))
	if w.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422 for PDF upload, got %d: %s", w.Code, w.Body.String())
	}

	// Empty 0-byte PNG upload rejected because Required is true.
	w = uploadMultipartFile(t, router, "/public/demo/products/123", "avatar", "empty.png", []byte{})
	if w.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422 for 0-byte upload, got %d: %s", w.Code, w.Body.String())
	}

	// Missing file field returns 422.
	w = uploadMultipartFile(t, router, "/public/demo/products/123", "other", "photo.png", []byte("bytes"))
	if w.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422 for missing avatar field, got %d: %s", w.Code, w.Body.String())
	}

	// Playground simulation with "files" JSON payload.
	payload := map[string]any{
		"flow":   flow,
		"method": "POST",
		"path":   "/products/123",
		"files": map[string]any{
			"avatar": map[string]any{"filename": "pic.jpg", "content_type": "image/jpeg", "size": 512},
		},
	}
	b, _ := json.Marshal(payload)
	w = httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/test", bytes.NewReader(b)))
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"status":200`) {
		t.Fatalf("playground file condition failed: %d %s", w.Code, w.Body.String())
	}
}
