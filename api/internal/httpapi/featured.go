package httpapi

import (
	"net/http"

	"github.com/GagaismoTuc/centro-estudiantes-tuc/api/internal/oapi"
)

func (s *server) GetFeaturedEvent(w http.ResponseWriter, r *http.Request) {
	sess, ok := rosterSession(w, r)
	if !ok {
		return
	}
	res, err := s.events.Featured(r.Context(), sess)
	if err != nil {
		writeEventError(w, err)
		return
	}
	out := oapi.FeaturedEventResponse{PrivateCalendar: res.PrivateCalendar, PublicSlug: res.PublicSlug}
	if ev := res.Event; ev != nil {
		out.Event = &oapi.FeaturedEvent{
			Id:          ev.ID,
			Title:       ev.Title,
			Category:    oapi.EventCategory(ev.Category),
			Sport:       ev.Sport,
			Location:    ev.Location,
			StartsOn:    ev.StartsOn,
			EndsOn:      ev.EndsOn,
			StartTime:   ev.StartTime,
			EndTime:     ev.EndTime,
			HasSchedule: ev.HasSchedule,
		}
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *server) PutFeaturedEvent(w http.ResponseWriter, r *http.Request) {
	sess, ok := rosterSession(w, r)
	if !ok {
		return
	}
	if err := s.events.AuthorizeWrite(r.Context(), sess); err != nil {
		writeEventError(w, err)
		return
	}
	var req oapi.PutFeaturedEventJSONRequestBody
	fields, ok := decodeEventJSON(w, r, &req, false)
	if !ok {
		return
	}
	if len(fields) != 2 || fields["eventId"] == nil || fields["schoolYearId"] == nil || req.SchoolYearId == "" {
		writeError(w, http.StatusBadRequest, "bad_request")
		return
	}
	if err := s.events.SetFeatured(r.Context(), sess, req.SchoolYearId, req.EventId); err != nil {
		writeEventError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
