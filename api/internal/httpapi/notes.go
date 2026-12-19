package httpapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"

	"github.com/oapi-codegen/runtime/types"

	"github.com/GagaismoTuc/centro-estudiantes-tuc/api/internal/auth"
	"github.com/GagaismoTuc/centro-estudiantes-tuc/api/internal/docx"
	"github.com/GagaismoTuc/centro-estudiantes-tuc/api/internal/docx/notes"
	"github.com/GagaismoTuc/centro-estudiantes-tuc/api/internal/oapi"
)

func writeNoteError(w http.ResponseWriter, err error) {
	var tooLong *notes.FieldTooLong
	switch {
	case errors.As(err, &tooLong):
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": tooLong.Error(), "field": tooLong.Field})
	case errors.Is(err, docx.ErrUnsupportedDocument):
		writeError(w, http.StatusUnsupportedMediaType, docx.ErrUnsupportedDocument.Error())
	case errors.Is(err, docx.ErrArchiveLimit):
		writeError(w, http.StatusUnprocessableEntity, docx.ErrArchiveLimit.Error())
	case err == docx.ErrUnsafeTemplate, err == docx.ErrNoteRepeats, err == notes.ErrInvalidTemplate:
		writeError(w, http.StatusUnprocessableEntity, err.Error())
	case errors.Is(err, auth.ErrForbidden):
		writeError(w, http.StatusForbidden, "forbidden")
	case errors.Is(err, auth.ErrMFARequired):
		writeError(w, http.StatusForbidden, "mfa_required")
	case errors.Is(err, notes.ErrTemplateNotFound), errors.Is(err, notes.ErrNotFound):
		writeError(w, http.StatusNotFound, "not_found")
	case err == notes.ErrRecipientRequired, err == notes.ErrRecipientTooLong,
		err == notes.ErrSubjectRequired, err == notes.ErrSubjectTooLong,
		err == notes.ErrNameRequired, err == notes.ErrNameTooLong:
		writeError(w, http.StatusUnprocessableEntity, err.Error())
	default:
		writeError(w, http.StatusInternalServerError, "internal")
	}
}

func (s *server) GetNoteTemplates(w http.ResponseWriter, r *http.Request) {
	sess, ok := rosterSession(w, r)
	if !ok {
		return
	}
	list, err := s.notes.ListTemplates(r.Context(), sess)
	if err != nil {
		writeNoteError(w, err)
		return
	}
	out := make([]oapi.NoteTemplate, 0, len(list))
	for _, item := range list {
		out = append(out, noteTemplateJSON(item))
	}
	writeJSON(w, http.StatusOK, map[string][]oapi.NoteTemplate{"templates": out})
}

func (s *server) PostNote(w http.ResponseWriter, r *http.Request) {
	sess, ok := rosterSession(w, r)
	if !ok {
		return
	}
	var req oapi.IssueNoteRequest
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil || dec.Decode(&struct{}{}) != io.EOF {
		writeError(w, http.StatusBadRequest, "bad_request")
		return
	}
	note, err := s.notes.Issue(r.Context(), sess, req.TemplateId, req.Recipient, req.Subject, req.FreeFields)
	if err != nil {
		writeNoteError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, issuedNoteJSON(note))
}

func issuedNoteJSON(note notes.IssuedNote) oapi.IssuedNote {
	return oapi.IssuedNote{
		Id: note.ID, TemplateId: note.TemplateID, IssuedBy: note.IssuedBy,
		Number: note.Number, Year: note.IssuedOn.Year(), IssuedOn: types.Date{Time: note.IssuedOn},
		Recipient: note.Recipient, Subject: note.Subject,
	}
}

func (s *server) GetNotes(w http.ResponseWriter, r *http.Request) {
	sess, ok := rosterSession(w, r)
	if !ok {
		return
	}
	list, err := s.notes.List(r.Context(), sess)
	if err != nil {
		writeNoteError(w, err)
		return
	}
	out := make([]oapi.IssuedNote, 0, len(list))
	for _, note := range list {
		out = append(out, issuedNoteJSON(note))
	}
	writeJSON(w, http.StatusOK, map[string][]oapi.IssuedNote{"notes": out})
}

func (s *server) GetNoteDocx(w http.ResponseWriter, r *http.Request, id string) {
	sess, ok := rosterSession(w, r)
	if !ok {
		return
	}
	doc, err := s.notes.Download(r.Context(), sess, id)
	if err != nil {
		writeNoteError(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.wordprocessingml.document")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="nota-%d-%d.docx"`, doc.Number, doc.Year))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(doc.Data)
}
