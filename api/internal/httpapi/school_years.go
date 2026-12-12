package httpapi

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/GagaismoTuc/centro-estudiantes-tuc/api/internal/auth"
	"github.com/GagaismoTuc/centro-estudiantes-tuc/api/internal/oapi"
	"github.com/GagaismoTuc/centro-estudiantes-tuc/api/internal/portal/schoolyears"
)

func writeSchoolYearError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, schoolyears.ErrForbidden):
		writeError(w, http.StatusForbidden, "forbidden")
	case errors.Is(err, auth.ErrMFARequired):
		writeError(w, http.StatusForbidden, "mfa_required")
	case errors.Is(err, schoolyears.ErrNotFound):
		writeError(w, http.StatusNotFound, "not_found")
	case errors.Is(err, schoolyears.ErrInvalidName):
		writeError(w, http.StatusUnprocessableEntity, "invalid_name")
	case errors.Is(err, schoolyears.ErrActiveExists):
		writeError(w, http.StatusConflict, "school_year_active_exists")
	case errors.Is(err, schoolyears.ErrNameExists):
		writeError(w, http.StatusConflict, "school_year_exists")
	case errors.Is(err, schoolyears.ErrClosed):
		writeError(w, http.StatusConflict, "school_year_closed")
	default:
		slog.Error("school year operation failed")
		writeError(w, http.StatusInternalServerError, "internal")
	}
}

func oapiSchoolYear(y schoolyears.SchoolYear) oapi.SchoolYear {
	champions := y.ChampionCourseIDs
	if champions == nil {
		champions = []string{}
	}
	return oapi.SchoolYear{
		Id:                y.ID,
		Name:              y.Name,
		Status:            oapi.SchoolYearStatus(y.Status),
		ClosedAt:          y.ClosedAt,
		ChampionCourseIds: champions,
		CreatedAt:         y.CreatedAt,
	}
}

func (s *server) GetSchoolYears(w http.ResponseWriter, r *http.Request) {
	sess, ok := rosterSession(w, r)
	if !ok {
		return
	}
	res, err := s.schoolYears.List(r.Context(), sess)
	if err != nil {
		writeSchoolYearError(w, err)
		return
	}
	items := make([]oapi.SchoolYear, len(res.SchoolYears))
	for i, y := range res.SchoolYears {
		items[i] = oapiSchoolYear(y)
	}
	writeJSON(w, http.StatusOK, oapi.SchoolYearsResponse{
		SchoolYears: items,
		CanManage:   res.CanManage,
	})
}

func (s *server) PostSchoolYear(w http.ResponseWriter, r *http.Request) {
	sess, ok := rosterSession(w, r)
	if !ok {
		return
	}
	var body oapi.CreateSchoolYearRequest
	if !decodeStrict(w, r, &body) {
		return
	}
	created, err := s.schoolYears.Create(r.Context(), sess, body.Name)
	if err != nil {
		writeSchoolYearError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, oapiSchoolYear(created))
}

func (s *server) PostSchoolYearClose(w http.ResponseWriter, r *http.Request, id string) {
	sess, ok := rosterSession(w, r)
	if !ok {
		return
	}
	closed, err := s.schoolYears.Close(r.Context(), sess, id)
	if err != nil {
		writeSchoolYearError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, oapiSchoolYear(closed))
}
