package httpapi

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/GagaismoTuc/centro-estudiantes-tuc/api/internal/auth"
	"github.com/GagaismoTuc/centro-estudiantes-tuc/api/internal/oapi"
	"github.com/GagaismoTuc/centro-estudiantes-tuc/api/internal/portal"
	"github.com/GagaismoTuc/centro-estudiantes-tuc/api/internal/portal/ranking"
)

func writeRankingError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ranking.ErrForbidden):
		writeError(w, http.StatusForbidden, "forbidden")
	case errors.Is(err, auth.ErrMFARequired):
		writeError(w, http.StatusForbidden, "mfa_required")
	case errors.Is(err, portal.ErrSchoolNotFound), errors.Is(err, ranking.ErrNotFound):
		writeError(w, http.StatusNotFound, "not_found")
	case errors.Is(err, ranking.ErrNoActiveSchoolYear):
		writeError(w, http.StatusConflict, "no_active_school_year")
	case errors.Is(err, ranking.ErrSchoolYearClosed):
		writeError(w, http.StatusConflict, "school_year_closed")
	case errors.Is(err, ranking.ErrCourseExists):
		writeError(w, http.StatusConflict, "course_exists")
	case errors.Is(err, ranking.ErrCourseArchived):
		writeError(w, http.StatusConflict, "course_archived")
	case errors.Is(err, ranking.ErrCourseAlreadyArchived):
		writeError(w, http.StatusConflict, "course_already_archived")
	case errors.Is(err, ranking.ErrCourseNotArchived):
		writeError(w, http.StatusConflict, "course_not_archived")
	case errors.Is(err, ranking.ErrStageExists):
		writeError(w, http.StatusConflict, "stage_exists")
	case errors.Is(err, ranking.ErrDisciplineExists):
		writeError(w, http.StatusConflict, "discipline_exists")
	case errors.Is(err, ranking.ErrAlreadyReversed):
		writeError(w, http.StatusConflict, "already_reversed")
	case errors.Is(err, ranking.ErrInvalidName):
		writeError(w, http.StatusUnprocessableEntity, "invalid_name")
	case errors.Is(err, ranking.ErrInvalidColor):
		writeError(w, http.StatusUnprocessableEntity, "invalid_color")
	case errors.Is(err, ranking.ErrInvalidBadge):
		writeError(w, http.StatusUnprocessableEntity, "invalid_badge")
	case errors.Is(err, ranking.ErrInvalidSortOrder):
		writeError(w, http.StatusUnprocessableEntity, "invalid_sort_order")
	case errors.Is(err, ranking.ErrInvalidStageOrder):
		writeError(w, http.StatusUnprocessableEntity, "invalid_stage_order")
	case errors.Is(err, ranking.ErrInvalidRankingLink):
		writeError(w, http.StatusUnprocessableEntity, "invalid_ranking_link")
	case errors.Is(err, ranking.ErrInvalidDescription):
		writeError(w, http.StatusUnprocessableEntity, "invalid_description")
	case errors.Is(err, ranking.ErrInvalidPoints):
		writeError(w, http.StatusUnprocessableEntity, "invalid_points")
	case errors.Is(err, ranking.ErrInvalidDate):
		writeError(w, http.StatusUnprocessableEntity, "invalid_date")
	case errors.Is(err, ranking.ErrFutureDate):
		writeError(w, http.StatusUnprocessableEntity, "future_date")
	case errors.Is(err, ranking.ErrReasonRequired):
		writeError(w, http.StatusUnprocessableEntity, "reason_required")
	case errors.Is(err, ranking.ErrReasonTooLong):
		writeError(w, http.StatusUnprocessableEntity, "reason_too_long")
	case errors.Is(err, ranking.ErrInvalidDetail):
		writeError(w, http.StatusUnprocessableEntity, "invalid_detail")
	case errors.Is(err, ranking.ErrCannotReverseReversal):
		writeError(w, http.StatusUnprocessableEntity, "cannot_reverse_reversal")
	default:
		slog.Error("ranking operation failed", "err", err)
		writeError(w, http.StatusInternalServerError, "internal")
	}
}

func oapiCourse(c ranking.Course) oapi.Course {
	return oapi.Course{
		Id:           c.ID,
		SchoolYearId: c.SchoolYearID,
		Name:         c.Name,
		Color:        c.Color,
		Badge:        c.Badge,
		ArchivedAt:   c.ArchivedAt,
		CreatedAt:    c.CreatedAt,
	}
}

func oapiRankingDiscipline(d ranking.Discipline) oapi.RankingDiscipline {
	return oapi.RankingDiscipline{
		Id:          d.ID,
		StageId:     d.StageID,
		Name:        d.Name,
		Description: d.Description,
		CreatedAt:   d.CreatedAt,
	}
}

func oapiRankingStage(st ranking.Stage) oapi.RankingStage {
	discs := make([]oapi.RankingDiscipline, len(st.Disciplines))
	for i, d := range st.Disciplines {
		discs[i] = oapiRankingDiscipline(d)
	}
	return oapi.RankingStage{
		Id:           st.ID,
		SchoolYearId: st.SchoolYearID,
		Name:         st.Name,
		SortOrder:    st.SortOrder,
		EventId:      st.EventID,
		Disciplines:  discs,
		CreatedAt:    st.CreatedAt,
	}
}

func oapiPointEntry(e ranking.PointEntry) oapi.PointEntry {
	return oapi.PointEntry{
		Id:                e.ID,
		SchoolYearId:      e.SchoolYearID,
		StageId:           e.StageID,
		StageName:         e.StageName,
		DisciplineId:      e.DisciplineID,
		DisciplineName:    e.DisciplineName,
		CourseId:          e.CourseID,
		CourseName:        e.CourseName,
		Points:            e.Points,
		OccurredOn:        e.OccurredOn,
		Reason:            e.Reason,
		Detail:            e.Detail,
		RecordedBy:        e.RecordedBy,
		RecordedByName:    e.RecordedByName,
		ReversesEntryId:   e.ReversesEntryID,
		ReversedByEntryId: e.ReversedByEntryID,
		CreatedAt:         e.CreatedAt,
	}
}

func oapiPublicStage(st ranking.PublicStage) oapi.PublicRankingStage {
	discs := make([]oapi.PublicRankingDiscipline, len(st.Disciplines))
	for i, d := range st.Disciplines {
		discs[i] = oapi.PublicRankingDiscipline{
			Id:          d.ID,
			Name:        d.Name,
			Description: d.Description,
		}
	}
	return oapi.PublicRankingStage{
		Id:          st.ID,
		Name:        st.Name,
		SortOrder:   st.SortOrder,
		EventId:     st.EventID,
		Disciplines: discs,
	}
}

func oapiPublicCourseSummary(c ranking.PublicCourseSummary) oapi.PublicCourseSummary {
	return oapi.PublicCourseSummary{
		Id:       c.ID,
		Name:     c.Name,
		Color:    c.Color,
		Badge:    c.Badge,
		Archived: c.Archived,
	}
}

func oapiPublicPointEntry(e ranking.PublicPointEntry) oapi.PublicPointEntry {
	return oapi.PublicPointEntry{
		Id:                e.ID,
		OccurredOn:        e.OccurredOn,
		Points:            e.Points,
		Reason:            e.Reason,
		Detail:            e.Detail,
		ReversesEntryId:   e.ReversesEntryID,
		ReversedByEntryId: e.ReversedByEntryID,
		CreatedAt:         e.CreatedAt,
	}
}

func (s *server) GetCourses(w http.ResponseWriter, r *http.Request, params oapi.GetCoursesParams) {
	sess, ok := rosterSession(w, r)
	if !ok {
		return
	}
	includeArchived := params.IncludeArchived != nil && *params.IncludeArchived
	res, err := s.ranking.ListCourses(r.Context(), sess, params.SchoolYearId, includeArchived)
	if err != nil {
		writeRankingError(w, err)
		return
	}
	items := make([]oapi.Course, len(res.Courses))
	for i, c := range res.Courses {
		items[i] = oapiCourse(c)
	}
	writeJSON(w, http.StatusOK, oapi.CoursesResponse{
		SchoolYearId: res.SchoolYearID,
		Courses:      items,
		CanManage:    res.CanManage,
	})
}

func (s *server) PostCourse(w http.ResponseWriter, r *http.Request) {
	sess, ok := rosterSession(w, r)
	if !ok {
		return
	}
	if err := s.ranking.AuthorizeCoursesWrite(r.Context(), sess); err != nil {
		writeRankingError(w, err)
		return
	}
	var req oapi.CreateCourseRequest
	if _, ok := decodeEventJSON(w, r, &req, false); !ok {
		return
	}
	created, err := s.ranking.CreateCourse(r.Context(), sess, ranking.CreateCourseInput{
		SchoolYearID: req.SchoolYearId,
		Name:         req.Name,
		Color:        req.Color,
		Badge:        req.Badge,
	})
	if err != nil {
		writeRankingError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, oapiCourse(created))
}

func (s *server) PatchCourse(w http.ResponseWriter, r *http.Request, id string) {
	sess, ok := rosterSession(w, r)
	if !ok {
		return
	}
	if err := s.ranking.AuthorizeCoursesWrite(r.Context(), sess); err != nil {
		writeRankingError(w, err)
		return
	}
	var req oapi.UpdateCourseRequest
	fields, ok := decodeEventJSON(w, r, &req, false)
	if !ok {
		return
	}
	if hasJSONNull(fields, "name") {
		writeError(w, http.StatusBadRequest, "bad_request")
		return
	}
	_, hasColor := fields["color"]
	_, hasBadge := fields["badge"]
	updated, err := s.ranking.UpdateCourse(r.Context(), sess, id, ranking.UpdateCourseInput{
		Name:     req.Name,
		Color:    req.Color,
		HasColor: hasColor,
		Badge:    req.Badge,
		HasBadge: hasBadge,
	})
	if err != nil {
		writeRankingError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, oapiCourse(updated))
}

func (s *server) PostCourseArchive(w http.ResponseWriter, r *http.Request, id string) {
	sess, ok := rosterSession(w, r)
	if !ok {
		return
	}
	c, err := s.ranking.ArchiveCourse(r.Context(), sess, id)
	if err != nil {
		writeRankingError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, oapiCourse(c))
}

func (s *server) PostCourseUnarchive(w http.ResponseWriter, r *http.Request, id string) {
	sess, ok := rosterSession(w, r)
	if !ok {
		return
	}
	c, err := s.ranking.UnarchiveCourse(r.Context(), sess, id)
	if err != nil {
		writeRankingError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, oapiCourse(c))
}

func (s *server) GetRankingStages(w http.ResponseWriter, r *http.Request, params oapi.GetRankingStagesParams) {
	sess, ok := rosterSession(w, r)
	if !ok {
		return
	}
	res, err := s.ranking.ListStages(r.Context(), sess, params.SchoolYearId)
	if err != nil {
		writeRankingError(w, err)
		return
	}
	items := make([]oapi.RankingStage, len(res.Stages))
	for i, st := range res.Stages {
		items[i] = oapiRankingStage(st)
	}
	writeJSON(w, http.StatusOK, oapi.RankingStagesResponse{
		SchoolYearId: res.SchoolYearID,
		Stages:       items,
		CanManage:    res.CanManage,
	})
}

func (s *server) PostRankingStage(w http.ResponseWriter, r *http.Request) {
	sess, ok := rosterSession(w, r)
	if !ok {
		return
	}
	if err := s.ranking.AuthorizeRankingWrite(r.Context(), sess); err != nil {
		writeRankingError(w, err)
		return
	}
	var req oapi.CreateRankingStageRequest
	if _, ok := decodeEventJSON(w, r, &req, false); !ok {
		return
	}
	created, err := s.ranking.CreateStage(r.Context(), sess, ranking.CreateStageInput{
		SchoolYearID: req.SchoolYearId,
		Name:         req.Name,
		SortOrder:    req.SortOrder,
		EventID:      req.EventId,
	})
	if err != nil {
		writeRankingError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, oapiRankingStage(created))
}

func (s *server) PatchRankingStage(w http.ResponseWriter, r *http.Request, id string) {
	sess, ok := rosterSession(w, r)
	if !ok {
		return
	}
	if err := s.ranking.AuthorizeRankingWrite(r.Context(), sess); err != nil {
		writeRankingError(w, err)
		return
	}
	var req oapi.UpdateRankingStageRequest
	fields, ok := decodeEventJSON(w, r, &req, false)
	if !ok {
		return
	}
	for _, nonNullKey := range []string{"name", "sortOrder"} {
		if hasJSONNull(fields, nonNullKey) {
			writeError(w, http.StatusBadRequest, "bad_request")
			return
		}
	}
	_, hasEventID := fields["eventId"]
	updated, err := s.ranking.UpdateStage(r.Context(), sess, id, ranking.UpdateStageInput{
		Name:       req.Name,
		SortOrder:  req.SortOrder,
		EventID:    req.EventId,
		HasEventID: hasEventID,
	})
	if err != nil {
		writeRankingError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, oapiRankingStage(updated))
}

func (s *server) PostRankingStagesReorder(w http.ResponseWriter, r *http.Request) {
	sess, ok := rosterSession(w, r)
	if !ok {
		return
	}
	if err := s.ranking.AuthorizeRankingWrite(r.Context(), sess); err != nil {
		writeRankingError(w, err)
		return
	}
	var req oapi.ReorderRankingStagesRequest
	if _, ok := decodeEventJSON(w, r, &req, false); !ok {
		return
	}
	res, err := s.ranking.ReorderStages(r.Context(), sess, req.SchoolYearId, req.StageIds)
	if err != nil {
		writeRankingError(w, err)
		return
	}
	items := make([]oapi.RankingStage, len(res.Stages))
	for i, st := range res.Stages {
		items[i] = oapiRankingStage(st)
	}
	writeJSON(w, http.StatusOK, oapi.RankingStagesResponse{
		SchoolYearId: res.SchoolYearID,
		Stages:       items,
		CanManage:    res.CanManage,
	})
}

func (s *server) PostRankingDiscipline(w http.ResponseWriter, r *http.Request, id string) {
	sess, ok := rosterSession(w, r)
	if !ok {
		return
	}
	if err := s.ranking.AuthorizeRankingWrite(r.Context(), sess); err != nil {
		writeRankingError(w, err)
		return
	}
	var req oapi.CreateRankingDisciplineRequest
	if _, ok := decodeEventJSON(w, r, &req, false); !ok {
		return
	}
	created, err := s.ranking.CreateDiscipline(r.Context(), sess, id, req.Name, req.Description)
	if err != nil {
		writeRankingError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, oapiRankingDiscipline(created))
}

func (s *server) PatchRankingDiscipline(w http.ResponseWriter, r *http.Request, id string) {
	sess, ok := rosterSession(w, r)
	if !ok {
		return
	}
	if err := s.ranking.AuthorizeRankingWrite(r.Context(), sess); err != nil {
		writeRankingError(w, err)
		return
	}
	var req oapi.UpdateRankingDisciplineRequest
	fields, ok := decodeEventJSON(w, r, &req, false)
	if !ok {
		return
	}
	if hasJSONNull(fields, "name") {
		writeError(w, http.StatusBadRequest, "bad_request")
		return
	}
	_, hasDesc := fields["description"]
	updated, err := s.ranking.UpdateDiscipline(r.Context(), sess, id, req.Name, req.Description, hasDesc)
	if err != nil {
		writeRankingError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, oapiRankingDiscipline(updated))
}

func (s *server) GetRankingLeaderboard(w http.ResponseWriter, r *http.Request, params oapi.GetRankingLeaderboardParams) {
	sess, ok := rosterSession(w, r)
	if !ok {
		return
	}
	res, err := s.ranking.Leaderboard(r.Context(), sess, params.SchoolYearId)
	if err != nil {
		writeRankingError(w, err)
		return
	}
	standings := make([]oapi.CourseStanding, len(res.Standings))
	for i, st := range res.Standings {
		standings[i] = oapi.CourseStanding{
			Rank:        st.Rank,
			Course:      oapiCourse(st.Course),
			TotalPoints: st.TotalPoints,
			IsChampion:  st.IsChampion,
		}
	}
	stages := make([]oapi.RankingStage, len(res.Stages))
	for i, st := range res.Stages {
		stages[i] = oapiRankingStage(st)
	}
	writeJSON(w, http.StatusOK, oapi.RankingLeaderboardResponse{
		SchoolYearId:     res.SchoolYearID,
		Standings:        standings,
		Stages:           stages,
		CanManage:        res.CanManage,
		CanManageCourses: res.CanManageCourses,
	})
}

func (s *server) GetRankingPointEntries(w http.ResponseWriter, r *http.Request, params oapi.GetRankingPointEntriesParams) {
	sess, ok := rosterSession(w, r)
	if !ok {
		return
	}
	res, err := s.ranking.ListPointEntries(r.Context(), sess, ranking.PointEntriesFilter{
		SchoolYearID: params.SchoolYearId,
		CourseID:     params.CourseId,
		StageID:      params.StageId,
	})
	if err != nil {
		writeRankingError(w, err)
		return
	}
	entries := make([]oapi.PointEntry, len(res.Entries))
	for i, e := range res.Entries {
		entries[i] = oapiPointEntry(e)
	}
	writeJSON(w, http.StatusOK, oapi.PointEntriesResponse{
		SchoolYearId: res.SchoolYearID,
		Entries:      entries,
		CanManage:    res.CanManage,
	})
}

func (s *server) PostRankingPointEntry(w http.ResponseWriter, r *http.Request) {
	sess, ok := rosterSession(w, r)
	if !ok {
		return
	}
	if err := s.ranking.AuthorizeRankingWrite(r.Context(), sess); err != nil {
		writeRankingError(w, err)
		return
	}
	var req oapi.CreatePointEntryRequest
	if _, ok := decodeEventJSON(w, r, &req, false); !ok {
		return
	}
	created, err := s.ranking.RecordPointEntry(r.Context(), sess, ranking.CreatePointEntryInput{
		SchoolYearID: req.SchoolYearId,
		StageID:      req.StageId,
		DisciplineID: req.DisciplineId,
		CourseID:     req.CourseId,
		Points:       req.Points,
		OccurredOn:   req.OccurredOn,
		Reason:       req.Reason,
		Detail:       req.Detail,
	})
	if err != nil {
		writeRankingError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, oapiPointEntry(created))
}

func (s *server) PostRankingPointEntryReversal(w http.ResponseWriter, r *http.Request, id string) {
	sess, ok := rosterSession(w, r)
	if !ok {
		return
	}
	if err := s.ranking.AuthorizeRankingWrite(r.Context(), sess); err != nil {
		writeRankingError(w, err)
		return
	}
	var req oapi.ReversePointEntryRequest
	if _, ok := decodeEventJSON(w, r, &req, false); !ok {
		return
	}
	created, err := s.ranking.ReversePointEntry(r.Context(), sess, id, ranking.ReversePointEntryInput{
		Reason: req.Reason,
		Detail: req.Detail,
	})
	if err != nil {
		writeRankingError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, oapiPointEntry(created))
}

func (s *server) GetPublicSchoolRanking(w http.ResponseWriter, r *http.Request, slug string, params oapi.GetPublicSchoolRankingParams) {
	res, err := s.ranking.PublicLeaderboard(r.Context(), s.portal, slug, params.SchoolYearId)
	if err != nil {
		writeRankingError(w, err)
		return
	}
	standings := make([]oapi.PublicCourseStanding, len(res.Standings))
	for i, st := range res.Standings {
		standings[i] = oapi.PublicCourseStanding{
			Rank:        st.Rank,
			Course:      oapiPublicCourseSummary(st.Course),
			TotalPoints: st.TotalPoints,
			IsChampion:  st.IsChampion,
		}
	}
	stages := make([]oapi.PublicRankingStage, len(res.Stages))
	for i, st := range res.Stages {
		stages[i] = oapiPublicStage(st)
	}
	writeJSON(w, http.StatusOK, oapi.PublicRankingResponse{
		SchoolYearId: res.SchoolYearID,
		Standings:    standings,
		Stages:       stages,
	})
}

func (s *server) GetPublicSchoolCourseBreakdown(w http.ResponseWriter, r *http.Request, slug string, courseId string, params oapi.GetPublicSchoolCourseBreakdownParams) {
	res, err := s.ranking.PublicCourseBreakdown(r.Context(), s.portal, slug, courseId, params.SchoolYearId)
	if err != nil {
		writeRankingError(w, err)
		return
	}
	stages := make([]oapi.PublicStageBreakdown, len(res.Stages))
	for i, sb := range res.Stages {
		direct := make([]oapi.PublicPointEntry, len(sb.StageEntries))
		for j, e := range sb.StageEntries {
			direct[j] = oapiPublicPointEntry(e)
		}
		discs := make([]oapi.PublicDisciplineBreakdown, len(sb.Disciplines))
		for j, db := range sb.Disciplines {
			entries := make([]oapi.PublicPointEntry, len(db.Entries))
			for k, e := range db.Entries {
				entries[k] = oapiPublicPointEntry(e)
			}
			discs[j] = oapi.PublicDisciplineBreakdown{
				Discipline: oapi.PublicRankingDiscipline{
					Id:          db.Discipline.ID,
					Name:        db.Discipline.Name,
					Description: db.Discipline.Description,
				},
				SubtotalPoints: db.SubtotalPoints,
				Entries:        entries,
			}
		}
		stages[i] = oapi.PublicStageBreakdown{
			Stage:          oapiPublicStage(sb.Stage),
			SubtotalPoints: sb.SubtotalPoints,
			StageEntries:   direct,
			Disciplines:    discs,
		}
	}
	writeJSON(w, http.StatusOK, oapi.PublicCourseBreakdownResponse{
		SchoolYearId: res.SchoolYearID,
		Course:       oapiPublicCourseSummary(res.Course),
		Rank:         res.Rank,
		TotalPoints:  res.TotalPoints,
		IsChampion:   res.IsChampion,
		Stages:       stages,
	})
}
