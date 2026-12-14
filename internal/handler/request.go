package handler

import (
	"apimock/internal/domain"
	"apimock/internal/usecase"
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/url"
	"strings"
)

func parseMockRequest(w http.ResponseWriter, r *http.Request) (usecase.Request, error) {
	request := usecase.Request{Method: r.Method, Path: "/" + routeParam(r, "path"), Headers: r.Header, Query: r.URL.Query()}
	mediaType := ""
	parameters := map[string]string{}
	if contentType := r.Header.Get("Content-Type"); contentType != "" {
		var err error
		mediaType, parameters, err = mime.ParseMediaType(contentType)
		if err != nil {
			return request, errors.New("invalid Content-Type")
		}
	}
	maxBody := int64(1 << 20)
	if mediaType == "multipart/form-data" {
		maxBody = domain.MaxMockFileSize + (1 << 20)
	}
	var raw []byte
	if r.Body != nil {
		var err error
		raw, err = io.ReadAll(http.MaxBytesReader(w, r.Body, maxBody))
		if err != nil {
			if mediaType == "multipart/form-data" {
				return request, errors.New("multipart request body exceeds 10 MiB limit or could not be read")
			}
			return request, errors.New("request body exceeds 1 MiB or could not be read")
		}
	}
	request.RawBody = string(raw)
	request.BodyPresent = len(raw) > 0
	switch {
	case mediaType == "application/x-www-form-urlencoded":
		request.BodyFormat = "form"
		form, err := url.ParseQuery(string(raw))
		if err != nil {
			return request, errors.New("invalid form body")
		}
		request.Form = form
	case mediaType == "multipart/form-data":
		request.BodyFormat = "form"
		request.Form = map[string][]string{}
		request.Files = map[string][]usecase.UploadedFile{}
		boundary := parameters["boundary"]
		if boundary == "" {
			return request, errors.New("multipart boundary is required")
		}
		reader := multipart.NewReader(bytes.NewReader(raw), boundary)
		for count := 0; ; count++ {
			part, err := reader.NextPart()
			if err == io.EOF {
				break
			}
			if err != nil {
				return request, errors.New("invalid multipart body")
			}
			if count >= 200 {
				part.Close()
				return request, errors.New("multipart body exceeds 200 parts")
			}
			formName := part.FormName()
			fileName := part.FileName()
			if fileName != "" && formName != "" {
				n, err := io.Copy(io.Discard, part)
				if err != nil {
					part.Close()
					return request, errors.New("invalid multipart file")
				}
				request.Files[formName] = append(request.Files[formName], usecase.UploadedFile{
					Filename:    fileName,
					ContentType: part.Header.Get("Content-Type"),
					Size:        n,
				})
				request.Form[formName] = append(request.Form[formName], fileName)
			} else if fileName == "" && formName != "" {
				value, err := io.ReadAll(part)
				if err != nil {
					part.Close()
					return request, errors.New("invalid multipart field")
				}
				request.Form[formName] = append(request.Form[formName], string(value))
			}
			part.Close()
		}
	case mediaType == "application/json" || strings.HasSuffix(mediaType, "+json") || mediaType == "" && json.Valid(raw):
		request.BodyFormat = "json"
		if len(bytes.TrimSpace(raw)) == 0 {
			request.BodyPresent = false
			break
		}
		decoder := json.NewDecoder(bytes.NewReader(raw))
		decoder.UseNumber()
		if err := decoder.Decode(&request.JSONBody); err != nil {
			return request, errors.New("invalid JSON request body")
		}
		if err := decoder.Decode(new(any)); err != io.EOF {
			return request, errors.New("request body must contain one JSON value")
		}
		request.Body, _ = request.JSONBody.(map[string]any)
	default:
		request.BodyFormat = "text"
	}
	return request, nil
}

func parsePlaygroundFiles(raw map[string]any) map[string][]usecase.UploadedFile {
	if len(raw) == 0 {
		return nil
	}
	out := map[string][]usecase.UploadedFile{}
	parseOne := func(item any) (usecase.UploadedFile, bool) {
		switch v := item.(type) {
		case string:
			if strings.TrimSpace(v) == "" {
				return usecase.UploadedFile{}, false
			}
			return usecase.UploadedFile{Filename: v, Size: 1}, true
		case map[string]any:
			name, _ := v["filename"].(string)
			if name == "" {
				name, _ = v["name"].(string)
			}
			ct, _ := v["content_type"].(string)
			var size int64 = 1
			if s, ok := v["size"]; ok {
				switch n := s.(type) {
				case json.Number:
					if parsed, err := n.Int64(); err == nil {
						size = parsed
					}
				case float64:
					size = int64(n)
				case int:
					size = int64(n)
				}
			}
			if name == "" && ct == "" {
				return usecase.UploadedFile{}, false
			}
			return usecase.UploadedFile{Filename: name, ContentType: ct, Size: size}, true
		}
		return usecase.UploadedFile{}, false
	}
	for field, val := range raw {
		switch items := val.(type) {
		case []any:
			for _, it := range items {
				if f, ok := parseOne(it); ok {
					out[field] = append(out[field], f)
				}
			}
		default:
			if f, ok := parseOne(val); ok {
				out[field] = append(out[field], f)
			}
		}
	}
	return out
}

func playgroundRequest(body any, format, raw string, form map[string][]string) (usecase.Request, error) {
	request := usecase.Request{BodyFormat: format, RawBody: raw, Form: form, JSONBody: body, BodyPresent: body != nil || raw != "" || len(form) > 0}
	if format == "" {
		request.BodyFormat = "json"
	}
	switch request.BodyFormat {
	case "json":
		if raw != "" {
			d := json.NewDecoder(strings.NewReader(raw))
			d.UseNumber()
			if err := d.Decode(&request.JSONBody); err != nil {
				return request, errors.New("playground raw_body must contain valid JSON")
			}
			if err := d.Decode(new(any)); err != io.EOF {
				return request, errors.New("playground raw_body must contain one JSON value")
			}
		}
		request.Body, _ = request.JSONBody.(map[string]any)
	case "form":
		request.JSONBody = nil
		request.BodyPresent = len(form) > 0
	case "text":
		request.JSONBody = nil
		request.BodyPresent = raw != ""
	default:
		return request, errors.New("body_mode must be json, form, or text")
	}
	return request, nil
}
