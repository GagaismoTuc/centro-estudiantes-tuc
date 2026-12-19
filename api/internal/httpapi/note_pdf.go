package httpapi

import (
	"fmt"
	"log/slog"
	"net/http"
	"time"
)

func (s *server) GetNotePdf(w http.ResponseWriter, r *http.Request, id string) {
	sess, ok := rosterSession(w, r)
	if !ok {
		return
	}
	_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(2 * time.Minute))
	doc, err := s.notes.Download(r.Context(), sess, id)
	if err != nil {
		writeNoteError(w, err)
		return
	}
	pdf, err := s.pdf.Convert(r.Context(), doc.Data)
	if err != nil {
		slog.Error("note conversion failed", "note_id", id, "code", "pdf_unavailable")
		writeError(w, http.StatusServiceUnavailable, "pdf_unavailable")
		return
	}
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="nota-%d-%d.pdf"`, doc.Number, doc.Year))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(pdf)
}
