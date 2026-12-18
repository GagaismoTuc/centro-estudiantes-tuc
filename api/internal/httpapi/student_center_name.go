package httpapi

import (
	"net/http"

	"github.com/GagaismoTuc/centro-estudiantes-tuc/api/internal/oapi"
)

func (s *server) GetStudentCenterName(w http.ResponseWriter, r *http.Request) {
	sess, ok := rosterSession(w, r)
	if !ok {
		return
	}
	name, err := s.notes.StudentCenterName(r.Context(), sess)
	if err != nil {
		writeNoteError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, oapi.StudentCenterName{Name: name})
}

func (s *server) PutStudentCenterName(w http.ResponseWriter, r *http.Request) {
	sess, ok := rosterSession(w, r)
	if !ok {
		return
	}
	var req oapi.PutStudentCenterNameJSONRequestBody
	if !decodeStrictWithLimit(w, r, &req, 4<<10) {
		return
	}
	name, err := s.notes.SetStudentCenterName(r.Context(), sess, req.Name)
	if err != nil {
		writeNoteError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, oapi.StudentCenterName{Name: &name})
}
