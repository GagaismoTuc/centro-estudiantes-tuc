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
	years := make([]oapi.PublicSchoolYear, len(school.SchoolYears))
	for i, y := range school.SchoolYears {
		champions := y.ChampionCourseIDs
		if champions == nil {
			champions = []string{}
		}
		years[i] = oapi.PublicSchoolYear{
			Id:                y.ID,
			Name:              y.Name,
			Status:            oapi.SchoolYearStatus(y.Status),
			ClosedAt:          y.ClosedAt,
			ChampionCourseIds: champions,
		}
	}
	writeJSON(w, http.StatusOK, oapi.PublicSchool{
		Slug:                        school.Slug,
		SchoolName:                  school.SchoolName,
		PublicAccountabilityEnabled: school.PublicAccountabilityEnabled,
		SchoolYears:                 years,
	})
}
