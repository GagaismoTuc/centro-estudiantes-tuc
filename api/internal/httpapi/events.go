package httpapi

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"

	"github.com/GagaismoTuc/centro-estudiantes-tuc/api/internal/auth"
	"github.com/GagaismoTuc/centro-estudiantes-tuc/api/internal/oapi"
	"github.com/GagaismoTuc/centro-estudiantes-tuc/api/internal/portal"
	"github.com/GagaismoTuc/centro-estudiantes-tuc/api/internal/portal/events"
)

const maxEventBodyBytes = 16 << 10

func writeEventError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, events.ErrForbidden):
		writeError(w, http.StatusForbidden, "forbidden")
	case errors.Is(err, auth.ErrMFARequired):
		writeError(w, http.StatusForbidden, "mfa_required")
	case errors.Is(err, portal.ErrSchoolNotFound), errors.Is(err, events.ErrNotFound):
		writeError(w, http.StatusNotFound, "not_found")
	case errors.Is(err, events.ErrNoActiveSchoolYear):
		writeError(w, http.StatusConflict, "no_active_school_year")
	case errors.Is(err, events.ErrSchoolYearClosed):
		writeError(w, http.StatusConflict, "school_year_closed")
	case errors.Is(err, events.ErrEventNotDraft):
		writeError(w, http.StatusConflict, "event_not_draft")
	case errors.Is(err, events.ErrEventNotPublished):
		writeError(w, http.StatusConflict, "event_not_published")
	case errors.Is(err, events.ErrEventCancelled):
		writeError(w, http.StatusConflict, "event_cancelled")
	case errors.Is(err, events.ErrInvalidTitle):
		writeError(w, http.StatusUnprocessableEntity, "invalid_title")
	case errors.Is(err, events.ErrInvalidRange):
		writeError(w, http.StatusUnprocessableEntity, "invalid_range")
	case errors.Is(err, events.ErrInvalidTime):
		writeError(w, http.StatusUnprocessableEntity, "invalid_time")
	case errors.Is(err, events.ErrInvalidSport):
		writeError(w, http.StatusUnprocessableEntity, "invalid_sport")
	case errors.Is(err, events.ErrInvalidCategory):
		writeError(w, http.StatusUnprocessableEntity, "invalid_category")
	case errors.Is(err, events.ErrInvalidLocation):
		writeError(w, http.StatusUnprocessableEntity, "invalid_location")
	case errors.Is(err, events.ErrInvalidDescription):
		writeError(w, http.StatusUnprocessableEntity, "invalid_description")
	case errors.Is(err, events.ErrInvalidStatus):
		writeError(w, http.StatusUnprocessableEntity, "invalid_status")
	case errors.Is(err, events.ErrInvalidCancellationReason):
		writeError(w, http.StatusUnprocessableEntity, "invalid_cancellation_reason")
	default:
		slog.Error("event operation failed", "err", err)
		writeError(w, http.StatusInternalServerError, "internal")
	}
}

func oapiCalendarEvent(ev events.Event) oapi.CalendarEvent {
	return oapi.CalendarEvent{
		Id:                 ev.ID,
		SchoolYearId:       ev.SchoolYearID,
		Title:              ev.Title,
		StartsOn:           ev.StartsOn,
		EndsOn:             ev.EndsOn,
		StartTime:          ev.StartTime,
		EndTime:            ev.EndTime,
		Location:           ev.Location,
		Description:        ev.Description,
		Category:           oapi.EventCategory(ev.Category),
		AwardsPoints:       ev.AwardsPoints,
		Status:             oapi.EventStatus(ev.Status),
		CancellationReason: ev.CancellationReason,
		ScheduleEnabled:    ev.ScheduleEnabled,
		Sport:              ev.Sport,
		Featured:           &ev.Featured,
		HasBudget:          ev.HasBudget,
		BudgetId:           ev.BudgetID,
		StageId:            ev.StageID,
		CreatedAt:          ev.CreatedAt,
		UpdatedAt:          ev.UpdatedAt,
	}
}

func oapiPublicEvent(ev events.PublicEvent) oapi.PublicEvent {
	return oapi.PublicEvent{
		Id:                 ev.ID,
		SchoolYearId:       ev.SchoolYearID,
		Title:              ev.Title,
		StartsOn:           ev.StartsOn,
		EndsOn:             ev.EndsOn,
		StartTime:          ev.StartTime,
		EndTime:            ev.EndTime,
		Location:           ev.Location,
		Description:        ev.Description,
		Category:           oapi.EventCategory(ev.Category),
		AwardsPoints:       ev.AwardsPoints,
		Status:             oapi.PublicEventStatus(ev.Status),
		CancellationReason: ev.CancellationReason,
		HasSchedule:        ev.HasSchedule,
		StageId:            ev.StageID,
	}
}

func decodeEventJSON(w http.ResponseWriter, r *http.Request, dst any, allowEmpty bool) (map[string]json.RawMessage, bool) {
	rawBytes, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxEventBodyBytes))
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_request")
		return nil, false
	}
	trimmed := bytes.TrimSpace(rawBytes)
	if len(trimmed) == 0 {
		if allowEmpty {
			return map[string]json.RawMessage{}, true
		}
		writeError(w, http.StatusBadRequest, "bad_request")
		return nil, false
	}
	if len(trimmed) == 0 || trimmed[0] != '{' {
		writeError(w, http.StatusBadRequest, "bad_request")
		return nil, false
	}
	dec := json.NewDecoder(bytes.NewReader(trimmed))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil || dec.Decode(&struct{}{}) != io.EOF {
		writeError(w, http.StatusBadRequest, "bad_request")
		return nil, false
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(trimmed, &fields); err != nil || fields == nil || !validFeaturedKeys(trimmed, dst) {
		writeError(w, http.StatusBadRequest, "bad_request")
		return nil, false
	}
	return fields, true
}

func validFeaturedKeys(body []byte, dst any) bool {
	var exact []string
	switch dst.(type) {
	case *oapi.CreateEventRequest, *oapi.UpdateEventRequest:
		exact = []string{"sport"}
	case *oapi.PutFeaturedEventJSONRequestBody:
		exact = []string{"schoolYearId", "eventId"}
	default:
		return true
	}

	// #216: A struct folds key case and a map loses duplicates, so inspect decoded keys before trusting either.
	dec := json.NewDecoder(bytes.NewReader(body))
	if _, err := dec.Token(); err != nil {
		return false
	}
	seen := make(map[string]bool)
	for dec.More() {
		token, err := dec.Token()
		key, ok := token.(string)
		if err != nil || !ok {
			return false
		}
		for _, name := range exact {
			if strings.EqualFold(key, name) {
				if key != name || seen[name] {
					return false
				}
				seen[name] = true
			}
		}
		var value json.RawMessage
		if err := dec.Decode(&value); err != nil {
			return false
		}
	}
	return true
}

func hasJSONNull(fields map[string]json.RawMessage, key string) bool {
	v, ok := fields[key]
	return ok && bytes.Equal(bytes.TrimSpace(v), []byte("null"))
}

func (s *server) GetEvents(w http.ResponseWriter, r *http.Request, params oapi.GetEventsParams) {
	sess, ok := rosterSession(w, r)
	if !ok {
		return
	}
	res, err := s.events.List(r.Context(), sess, events.ListFilter{
		SchoolYearID: params.SchoolYearId,
		Category:     params.Category,
		Status:       params.Status,
	})
	if err != nil {
		writeEventError(w, err)
		return
	}
	items := make([]oapi.CalendarEvent, len(res.Events))
	for i, ev := range res.Events {
		items[i] = oapiCalendarEvent(ev)
	}
	writeJSON(w, http.StatusOK, oapi.CalendarEventsResponse{
		SchoolYearId: res.SchoolYearID,
		Events:       items,
		CanManage:    res.CanManage,
	})
}

func (s *server) PostEvent(w http.ResponseWriter, r *http.Request) {
	sess, ok := rosterSession(w, r)
	if !ok {
		return
	}
	if err := s.events.AuthorizeWrite(r.Context(), sess); err != nil {
		writeEventError(w, err)
		return
	}
	var req oapi.CreateEventRequest
	if _, ok := decodeEventJSON(w, r, &req, false); !ok {
		return
	}
	created, err := s.events.Create(r.Context(), sess, events.CreateInput{
		SchoolYearID:    req.SchoolYearId,
		Title:           req.Title,
		StartsOn:        req.StartsOn,
		EndsOn:          req.EndsOn,
		StartTime:       req.StartTime,
		EndTime:         req.EndTime,
		Location:        req.Location,
		Description:     req.Description,
		Category:        string(req.Category),
		Sport:           req.Sport,
		AwardsPoints:    req.AwardsPoints != nil && *req.AwardsPoints,
		ScheduleEnabled: req.ScheduleEnabled != nil && *req.ScheduleEnabled,
	})
	if err != nil {
		writeEventError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, oapiCalendarEvent(created))
}

func (s *server) PatchEvent(w http.ResponseWriter, r *http.Request, id string) {
	sess, ok := rosterSession(w, r)
	if !ok {
		return
	}
	if err := s.events.AuthorizeWrite(r.Context(), sess); err != nil {
		writeEventError(w, err)
		return
	}
	var req oapi.UpdateEventRequest
	fields, ok := decodeEventJSON(w, r, &req, false)
	if !ok {
		return
	}
	for _, nonNullKey := range []string{"title", "startsOn", "endsOn", "category", "awardsPoints", "scheduleEnabled"} {
		if hasJSONNull(fields, nonNullKey) {
			writeError(w, http.StatusBadRequest, "bad_request")
			return
		}
	}
	var category *string
	if req.Category != nil {
		c := string(*req.Category)
		category = &c
	}
	_, hasStartTime := fields["startTime"]
	_, hasEndTime := fields["endTime"]
	_, hasLocation := fields["location"]
	_, hasDescription := fields["description"]
	_, hasSport := fields["sport"]
	updated, err := s.events.Update(r.Context(), sess, id, events.UpdateInput{
		Title:           req.Title,
		StartsOn:        req.StartsOn,
		EndsOn:          req.EndsOn,
		StartTime:       req.StartTime,
		HasStartTime:    hasStartTime,
		EndTime:         req.EndTime,
		HasEndTime:      hasEndTime,
		Location:        req.Location,
		HasLocation:     hasLocation,
		Description:     req.Description,
		HasDescription:  hasDescription,
		Category:        category,
		Sport:           req.Sport,
		HasSport:        hasSport,
		AwardsPoints:    req.AwardsPoints,
		ScheduleEnabled: req.ScheduleEnabled,
	})
	if err != nil {
		writeEventError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, oapiCalendarEvent(updated))
}

func (s *server) PostEventPublish(w http.ResponseWriter, r *http.Request, id string) {
	sess, ok := rosterSession(w, r)
	if !ok {
		return
	}
	published, err := s.events.Publish(r.Context(), sess, id)
	if err != nil {
		writeEventError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, oapiCalendarEvent(published))
}

func (s *server) PostEventCancel(w http.ResponseWriter, r *http.Request, id string) {
	sess, ok := rosterSession(w, r)
	if !ok {
		return
	}
	if err := s.events.AuthorizeWrite(r.Context(), sess); err != nil {
		writeEventError(w, err)
		return
	}
	var req oapi.CancelEventRequest
	if _, ok := decodeEventJSON(w, r, &req, true); !ok {
		return
	}
	cancelled, err := s.events.Cancel(r.Context(), sess, id, req.CancellationReason)
	if err != nil {
		writeEventError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, oapiCalendarEvent(cancelled))
}

func (s *server) GetPublicSchoolEvents(w http.ResponseWriter, r *http.Request, slug string, params oapi.GetPublicSchoolEventsParams) {
	res, err := s.events.ListPublic(r.Context(), s.portal, slug, events.PublicFilter{
		SchoolYearID: params.SchoolYearId,
		Category:     params.Category,
	})
	if err != nil {
		writeEventError(w, err)
		return
	}
	items := make([]oapi.PublicEvent, len(res.Events))
	for i, ev := range res.Events {
		items[i] = oapiPublicEvent(ev)
	}
	writeJSON(w, http.StatusOK, oapi.PublicEventsResponse{
		SchoolYearId: res.SchoolYearID,
		Events:       items,
	})
}
