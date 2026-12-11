package httpapi

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/GagaismoTuc/centro-estudiantes-tuc/api/internal/oapi"
	"github.com/GagaismoTuc/centro-estudiantes-tuc/api/internal/portal"
)

func (s *server) GetPublicSchool(w http.ResponseWriter, r *http.Request, slug string) {
	school, err := s.portal.GetPublicSchool(r.Context(), slug)
	if errors.Is(err, portal.ErrSchoolNotFound) {
		writeError(w, http.StatusNotFound, "not_found")
		return
	}
	if err != nil {
		slog.Error("public school", "err", err)
		writeError(w, http.StatusInternalServerError, "internal")
		return
	}
	writeJSON(w, http.StatusOK, oapi.PublicSchool{
		Slug:                        school.Slug,
		SchoolName:                  school.SchoolName,
		PublicAccountabilityEnabled: school.PublicAccountabilityEnabled,
	})
}
