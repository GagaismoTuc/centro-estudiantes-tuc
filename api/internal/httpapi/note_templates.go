package httpapi

import (
	"errors"
	"io"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/GagaismoTuc/centro-estudiantes-tuc/api/internal/docx/notes"
	"github.com/GagaismoTuc/centro-estudiantes-tuc/api/internal/oapi"
)

const templateFileLimit = 10 << 20
const templateFormOverhead = 64 << 10

func noteTemplateJSON(item notes.Template) oapi.NoteTemplate {
	return oapi.NoteTemplate{
		Id: item.ID, Name: item.Name, Own: item.Own, SystemFields: item.SystemFields, FreeFields: item.FreeFields,
	}
}

func (s *server) PostNoteTemplate(w http.ResponseWriter, r *http.Request) {
	s.saveNoteTemplate(w, r, "")
}

func (s *server) PutNoteTemplate(w http.ResponseWriter, r *http.Request, templateID string) {
	s.saveNoteTemplate(w, r, templateID)
}

func (s *server) saveNoteTemplate(w http.ResponseWriter, r *http.Request, id string) {
	sess, ok := rosterSession(w, r)
	if !ok {
		return
	}
	if err := s.notes.AuthorizeTemplate(r.Context(), sess); err != nil {
		writeNoteError(w, err)
		return
	}
	_ = http.NewResponseController(w).SetReadDeadline(time.Now().Add(2 * time.Minute))
	r.Body = http.MaxBytesReader(w, r.Body, templateFileLimit+templateFormOverhead)
	form, err := r.MultipartReader()
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_request")
		return
	}
	var name string
	var file []byte
	var named bool
	for {
		part, err := form.NextRawPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			templateReadError(w, err)
			return
		}
		switch part.FormName() {
		case "name":
			if id != "" || named {
				writeError(w, http.StatusBadRequest, "bad_request")
				return
			}
			data, err := io.ReadAll(io.LimitReader(part, templateFormOverhead+1))
			if err != nil {
				templateReadError(w, err)
				return
			}
			name, named = string(data), true
			if len(data) > templateFormOverhead || !utf8.Valid(data) || strings.ContainsRune(name, 0) {
				writeError(w, http.StatusBadRequest, "bad_request")
				return
			}
		case "file":
			if file != nil {
				writeError(w, http.StatusBadRequest, "bad_request")
				return
			}
			file, err = io.ReadAll(io.LimitReader(part, templateFileLimit+1))
			if err != nil {
				templateReadError(w, err)
				return
			}
			if len(file) > templateFileLimit {
				writeError(w, http.StatusRequestEntityTooLarge, "file_too_large")
				return
			}
		default:
			writeError(w, http.StatusBadRequest, "bad_request")
			return
		}
	}
	if len(file) == 0 {
		writeError(w, http.StatusUnprocessableEntity, "empty_file")
		return
	}
	item, err := s.notes.SaveTemplate(r.Context(), sess, id, name, file)
	if err != nil {
		writeNoteError(w, err)
		return
	}
	status := http.StatusOK
	if id == "" {
		status = http.StatusCreated
	}
	writeJSON(w, status, noteTemplateJSON(item))
}

func templateReadError(w http.ResponseWriter, err error) {
	var limit *http.MaxBytesError
	if errors.As(err, &limit) {
		writeError(w, http.StatusRequestEntityTooLarge, "file_too_large")
		return
	}
	writeError(w, http.StatusBadRequest, "bad_request")
}

func (s *server) DeleteNoteTemplate(w http.ResponseWriter, r *http.Request, templateID string) {
	sess, ok := rosterSession(w, r)
	if !ok {
		return
	}
	if err := s.notes.WithdrawTemplate(r.Context(), sess, templateID); err != nil {
		writeNoteError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) GetNoteTemplate(w http.ResponseWriter, r *http.Request, templateID string) {
	sess, ok := rosterSession(w, r)
	if !ok {
		return
	}
	data, err := s.notes.TemplateDocument(r.Context(), sess, templateID)
	if err != nil {
		writeNoteError(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.wordprocessingml.document")
	w.Header().Set("Content-Disposition", `attachment; filename="plantilla.docx"`)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}
