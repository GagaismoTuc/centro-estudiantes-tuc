package httpapi

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/GagaismoTuc/centro-estudiantes-tuc/api/internal/auth"
	"github.com/GagaismoTuc/centro-estudiantes-tuc/api/internal/oapi"
	"github.com/GagaismoTuc/centro-estudiantes-tuc/api/internal/portal"
	"github.com/GagaismoTuc/centro-estudiantes-tuc/api/internal/portal/schedules"
)

func writeScheduleError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, schedules.ErrForbidden):
		writeError(w, http.StatusForbidden, "forbidden")
	case errors.Is(err, auth.ErrMFARequired):
		writeError(w, http.StatusForbidden, "mfa_required")
	case errors.Is(err, portal.ErrSchoolNotFound), errors.Is(err, schedules.ErrNotFound):
		writeError(w, http.StatusNotFound, "not_found")
	case errors.Is(err, schedules.ErrSchoolYearClosed):
		writeError(w, http.StatusConflict, "school_year_closed")
	case errors.Is(err, schedules.ErrScheduleDisabled):
		writeError(w, http.StatusConflict, "schedule_disabled")
	case errors.Is(err, schedules.ErrCourseArchived):
		writeError(w, http.StatusConflict, "course_archived")
	case errors.Is(err, schedules.ErrInvalidTitle):
		writeError(w, http.StatusUnprocessableEntity, "invalid_title")
	case errors.Is(err, schedules.ErrInvalidDate):
		writeError(w, http.StatusUnprocessableEntity, "invalid_date")
	case errors.Is(err, schedules.ErrDayOutOfEventRange):
		writeError(w, http.StatusUnprocessableEntity, "day_out_of_event_range")
	case errors.Is(err, schedules.ErrInvalidTime):
		writeError(w, http.StatusUnprocessableEntity, "invalid_time")
	case errors.Is(err, schedules.ErrInvalidShift):
		writeError(w, http.StatusUnprocessableEntity, "invalid_shift")
	case errors.Is(err, schedules.ErrInvalidParticipantMode):
		writeError(w, http.StatusUnprocessableEntity, "invalid_participant_mode")
	case errors.Is(err, schedules.ErrInvalidParticipants):
		writeError(w, http.StatusUnprocessableEntity, "invalid_participants")
	case errors.Is(err, schedules.ErrInvalidSpace):
		writeError(w, http.StatusUnprocessableEntity, "invalid_space")
	case errors.Is(err, schedules.ErrInvalidScheduleStatus):
		writeError(w, http.StatusUnprocessableEntity, "invalid_schedule_status")
	case errors.Is(err, schedules.ErrInvalidPointsAtStake):
		writeError(w, http.StatusUnprocessableEntity, "invalid_points_at_stake")
	case errors.Is(err, schedules.ErrInvalidStatusNote):
		writeError(w, http.StatusUnprocessableEntity, "invalid_status_note")
	case errors.Is(err, schedules.ErrInvalidRankingLink):
		writeError(w, http.StatusUnprocessableEntity, "invalid_ranking_link")
	default:
		slog.Error("schedule operation failed", "err", err)
		writeError(w, http.StatusInternalServerError, "internal")
	}
}

func oapiScheduleCourses(cs []schedules.CourseSummary) []oapi.PublicCourseSummary {
	out := make([]oapi.PublicCourseSummary, len(cs))
	for i, c := range cs {
		out[i] = oapi.PublicCourseSummary{
			Id:       c.ID,
			Name:     c.Name,
			Color:    c.Color,
			Badge:    c.Badge,
			Archived: c.Archived,
		}
	}
	return out
}

func oapiScheduleShift(v *string) *oapi.ScheduleShift {
	if v == nil {
		return nil
	}
	s := oapi.ScheduleShift(*v)
	return &s
}

func oapiScheduleBlock(b schedules.Block) oapi.ScheduleBlock {
	return oapi.ScheduleBlock{
		Id:              b.ID,
		EventId:         b.EventID,
		SchoolYearId:    b.SchoolYearID,
		Day:             b.Day,
		StartTime:       b.StartTime,
		EndTime:         b.EndTime,
		Shift:           oapiScheduleShift(b.Shift),
		Title:           b.Title,
		StageId:         b.StageID,
		StageName:       b.StageName,
		DisciplineId:    b.DisciplineID,
		DisciplineName:  b.DisciplineName,
		ParticipantMode: oapi.ScheduleParticipantMode(b.ParticipantMode),
		Courses:         oapiScheduleCourses(b.Courses),
		Space:           b.Space,
		Status:          oapi.ScheduleBlockStatus(b.Status),
		PointsAtStake:   b.PointsAtStake,
		StatusNote:      b.StatusNote,
		CreatedAt:       b.CreatedAt,
		UpdatedAt:       b.UpdatedAt,
	}
}

func oapiPublicScheduleBlock(b schedules.PublicBlock) oapi.PublicScheduleBlock {
	return oapi.PublicScheduleBlock{
		Id:              b.ID,
		Day:             b.Day,
		StartTime:       b.StartTime,
		EndTime:         b.EndTime,
		Shift:           oapiScheduleShift(b.Shift),
		Title:           b.Title,
		StageId:         b.StageID,
		StageName:       b.StageName,
		DisciplineId:    b.DisciplineID,
		DisciplineName:  b.DisciplineName,
		ParticipantMode: oapi.ScheduleParticipantMode(b.ParticipantMode),
		Courses:         oapiScheduleCourses(b.Courses),
		Space:           b.Space,
		Status:          oapi.ScheduleBlockStatus(b.Status),
		PointsAtStake:   b.PointsAtStake,
		StatusNote:      b.StatusNote,
	}
}

func (s *server) PatchEventSchedule(w http.ResponseWriter, r *http.Request, id string) {
	sess, ok := rosterSession(w, r)
	if !ok {
		return
	}
	if err := s.events.AuthorizeWrite(r.Context(), sess); err != nil {
		writeEventError(w, err)
		return
	}
	var req oapi.SetEventScheduleRequest
	fields, ok := decodeEventJSON(w, r, &req, false)
	if !ok {
		return
	}
	if _, has := fields["scheduleEnabled"]; !has || hasJSONNull(fields, "scheduleEnabled") {
		writeError(w, http.StatusBadRequest, "bad_request")
		return
	}
	updated, err := s.events.SetScheduleEnabled(r.Context(), sess, id, req.ScheduleEnabled)
	if err != nil {
		writeEventError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, oapiCalendarEvent(updated))
}

func (s *server) GetEventSchedule(w http.ResponseWriter, r *http.Request, id string, params oapi.GetEventScheduleParams) {
	sess, ok := rosterSession(w, r)
	if !ok {
		return
	}
	res, err := s.schedules.GetEventSchedule(r.Context(), sess, id, schedules.Filter{
		Day:   params.Day,
		Shift: params.Shift,
	})
	if err != nil {
		writeScheduleError(w, err)
		return
	}
	blocks := make([]oapi.ScheduleBlock, len(res.Blocks))
	for i, b := range res.Blocks {
		blocks[i] = oapiScheduleBlock(b)
	}
	writeJSON(w, http.StatusOK, oapi.EventScheduleResponse{
		Event:     oapiCalendarEvent(res.Event),
		Blocks:    blocks,
		CanManage: res.CanManage,
	})
}

func (s *server) PostScheduleBlock(w http.ResponseWriter, r *http.Request, id string) {
	sess, ok := rosterSession(w, r)
	if !ok {
		return
	}
	if err := s.schedules.AuthorizeWrite(r.Context(), sess); err != nil {
		writeScheduleError(w, err)
		return
	}
	var req oapi.CreateScheduleBlockRequest
	fields, ok := decodeEventJSON(w, r, &req, false)
	if !ok {
		return
	}
	for _, key := range []string{"day", "startTime", "title", "participantMode", "status", "courseIds"} {
		if hasJSONNull(fields, key) {
			writeError(w, http.StatusBadRequest, "bad_request")
			return
		}
	}
	var shift, status *string
	if req.Shift != nil {
		v := string(*req.Shift)
		shift = &v
	}
	if req.Status != nil {
		v := string(*req.Status)
		status = &v
	}
	var courseIDs []string
	if req.CourseIds != nil {
		courseIDs = *req.CourseIds
	}
	created, err := s.schedules.CreateBlock(r.Context(), sess, id, schedules.CreateBlockInput{
		Day:             req.Day,
		StartTime:       req.StartTime,
		EndTime:         req.EndTime,
		Shift:           shift,
		Title:           req.Title,
		StageID:         req.StageId,
		DisciplineID:    req.DisciplineId,
		ParticipantMode: string(req.ParticipantMode),
		CourseIDs:       courseIDs,
		Space:           req.Space,
		Status:          status,
		PointsAtStake:   req.PointsAtStake,
		StatusNote:      req.StatusNote,
	})
	if err != nil {
		writeScheduleError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, oapiScheduleBlock(created))
}

func (s *server) PatchScheduleBlock(w http.ResponseWriter, r *http.Request, id string, blockId string) {
	sess, ok := rosterSession(w, r)
	if !ok {
		return
	}
	if err := s.schedules.AuthorizeWrite(r.Context(), sess); err != nil {
		writeScheduleError(w, err)
		return
	}
	var req oapi.UpdateScheduleBlockRequest
	fields, ok := decodeEventJSON(w, r, &req, false)
	if !ok {
		return
	}
	for _, key := range []string{"day", "startTime", "title", "participantMode", "status", "courseIds"} {
		if hasJSONNull(fields, key) {
			writeError(w, http.StatusBadRequest, "bad_request")
			return
		}
	}
	var shift, mode, status *string
	if req.Shift != nil {
		v := string(*req.Shift)
		shift = &v
	}
	if req.ParticipantMode != nil {
		v := string(*req.ParticipantMode)
		mode = &v
	}
	if req.Status != nil {
		v := string(*req.Status)
		status = &v
	}
	var courseIDs []string
	if req.CourseIds != nil {
		courseIDs = *req.CourseIds
	}
	_, hasEndTime := fields["endTime"]
	_, hasShift := fields["shift"]
	_, hasStageID := fields["stageId"]
	_, hasDisciplineID := fields["disciplineId"]
	_, hasCourseIDs := fields["courseIds"]
	_, hasSpace := fields["space"]
	_, hasPointsAtStake := fields["pointsAtStake"]
	_, hasStatusNote := fields["statusNote"]

	updated, err := s.schedules.UpdateBlock(r.Context(), sess, id, blockId, schedules.UpdateBlockInput{
		Day:              req.Day,
		StartTime:        req.StartTime,
		EndTime:          req.EndTime,
		HasEndTime:       hasEndTime,
		Shift:            shift,
		HasShift:         hasShift,
		Title:            req.Title,
		StageID:          req.StageId,
		HasStageID:       hasStageID,
		DisciplineID:     req.DisciplineId,
		HasDisciplineID:  hasDisciplineID,
		ParticipantMode:  mode,
		CourseIDs:        courseIDs,
		HasCourseIDs:     hasCourseIDs,
		Space:            req.Space,
		HasSpace:         hasSpace,
		Status:           status,
		PointsAtStake:    req.PointsAtStake,
		HasPointsAtStake: hasPointsAtStake,
		StatusNote:       req.StatusNote,
		HasStatusNote:    hasStatusNote,
	})
	if err != nil {
		writeScheduleError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, oapiScheduleBlock(updated))
}

func (s *server) DeleteScheduleBlock(w http.ResponseWriter, r *http.Request, id string, blockId string) {
	sess, ok := rosterSession(w, r)
	if !ok {
		return
	}
	if err := s.schedules.DeleteBlock(r.Context(), sess, id, blockId); err != nil {
		writeScheduleError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) GetScheduleSpaces(w http.ResponseWriter, r *http.Request, params oapi.GetScheduleSpacesParams) {
	sess, ok := rosterSession(w, r)
	if !ok {
		return
	}
	spaces, err := s.schedules.ListSpaces(r.Context(), sess, params.Q)
	if err != nil {
		writeScheduleError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, oapi.ScheduleSpacesResponse{Spaces: spaces})
}

func (s *server) GetPublicSchoolEventSchedule(w http.ResponseWriter, r *http.Request, slug string, eventId string, params oapi.GetPublicSchoolEventScheduleParams) {
	res, err := s.schedules.GetPublicEventSchedule(r.Context(), s.portal, slug, eventId, schedules.Filter{
		Day:   params.Day,
		Shift: params.Shift,
	})
	if err != nil {
		writeScheduleError(w, err)
		return
	}
	blocks := make([]oapi.PublicScheduleBlock, len(res.Blocks))
	for i, b := range res.Blocks {
		blocks[i] = oapiPublicScheduleBlock(b)
	}
	writeJSON(w, http.StatusOK, oapi.PublicEventScheduleResponse{
		Event:  oapiPublicEvent(res.Event),
		Blocks: blocks,
	})
}
