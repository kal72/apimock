package handler

import (
	"apimock/internal/domain"
	"apimock/internal/usecase"
	"github.com/go-chi/chi/v5"
	"io"
	"net/http"
	"strconv"
)

func (h Handler) fileRoutes(r chi.Router) {
	getHead(r.With(h.requireWorkspace("viewer")), "/api/workspaces/{wid}/files", func(w http.ResponseWriter, r *http.Request) {
		items, err := h.Service.Files(r.Context(), routeParam(r, "wid"))
		respond(w, items, err)
	})

	r.With(h.requireWorkspace("editor")).Post("/api/workspaces/{wid}/files", func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, domain.MaxMockFileSize+(1<<20))
		if err := r.ParseMultipartForm(domain.MaxMockFileSize); err != nil {
			respond(w, nil, validationError{"invalid multipart upload or file exceeds 10 MiB limit"})
			return
		}
		if r.MultipartForm != nil {
			defer r.MultipartForm.RemoveAll()
		}
		file, header, err := r.FormFile("file")
		if err != nil {
			respond(w, nil, validationError{"file field is required"})
			return
		}
		defer file.Close()
		data, err := io.ReadAll(io.LimitReader(file, domain.MaxMockFileSize+1))
		if err != nil {
			respond(w, nil, validationError{"failed to read uploaded file"})
			return
		}
		if len(data) > domain.MaxMockFileSize {
			respond(w, nil, validationError{"file size must not exceed 10 MiB"})
			return
		}
		saved, err := h.Service.SaveFile(r.Context(), routeParam(r, "wid"), header.Filename, header.Header.Get("Content-Type"), data)
		respond(w, saved, err)
	})

	getHead(r.With(h.requireWorkspace("viewer")), "/api/workspaces/{wid}/files/{fid}", func(w http.ResponseWriter, r *http.Request) {
		file, err := h.Service.File(r.Context(), routeParam(r, "wid"), routeParam(r, "fid"))
		if err != nil {
			respond(w, nil, err)
			return
		}
		disposition := r.URL.Query().Get("disposition")
		if disposition != "inline" {
			disposition = "attachment"
		}
		serveMockFile(w, r, file, disposition)
	})

	r.With(h.requireWorkspace("editor")).Delete("/api/workspaces/{wid}/files/{fid}", func(w http.ResponseWriter, r *http.Request) {
		err := h.Service.DeleteFile(r.Context(), routeParam(r, "wid"), routeParam(r, "fid"))
		respond(w, map[string]bool{"deleted": err == nil}, err)
	})
}

func serveMockFile(w http.ResponseWriter, r *http.Request, file domain.MockFile, disposition string) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Type", file.ContentType)
	w.Header().Set("Content-Disposition", usecase.ContentDispositionHeader(disposition, file.Filename))
	w.Header().Set("Content-Length", strconv.Itoa(len(file.Data)))
	w.WriteHeader(http.StatusOK)
	if r.Method != http.MethodHead {
		w.Write(file.Data)
	}
}
