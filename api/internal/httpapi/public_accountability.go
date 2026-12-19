package httpapi

import (
	"errors"
	"net/http"

	"github.com/GagaismoTuc/centro-estudiantes-tuc/api/internal/auth"
	"github.com/GagaismoTuc/centro-estudiantes-tuc/api/internal/oapi"
	"github.com/GagaismoTuc/centro-estudiantes-tuc/api/internal/portal"
)

func (s *server) GetSchoolPortalSettings(w http.ResponseWriter, r *http.Request) {
	sess, ok := rosterSession(w, r)
	if !ok {
		return
	}
	enabled, err := s.finance.PublicAccountabilityEnabled(r.Context(), sess)
	if err != nil {
		writeFinanceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, oapi.SchoolPortalSettings{PublicAccountabilityEnabled: enabled})
}

func (s *server) visibilityRequest(w http.ResponseWriter, r *http.Request, key string) (auth.Session, *bool) {
	sess, ok := rosterSession(w, r)
	if !ok {
		return sess, nil
	}
	if err := s.finance.AuthorizeVisibility(r.Context(), sess); err != nil {
		writeFinanceError(w, err)
		return sess, nil
	}
	var body map[string]*bool
	if !decodeStrict(w, r, &body) {
		return sess, nil
	}
	if len(body) != 1 || body[key] == nil {
		writeError(w, http.StatusBadRequest, "bad_request")
		return sess, nil
	}
	return sess, body[key]
}

func (s *server) PutSchoolPortalSettings(w http.ResponseWriter, r *http.Request) {
	sess, enabled := s.visibilityRequest(w, r, "publicAccountabilityEnabled")
	if enabled == nil {
		return
	}
	if err := s.finance.SetPublicAccountability(r.Context(), sess, *enabled); err != nil {
		writeFinanceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, oapi.SchoolPortalSettings{PublicAccountabilityEnabled: *enabled})
}

func (s *server) PutFinanceAccountabilityReportVisibility(w http.ResponseWriter, r *http.Request, id string) {
	sess, visible := s.visibilityRequest(w, r, "publicVisible")
	if visible == nil {
		return
	}
	if err := s.finance.SetReportVisibility(r.Context(), sess, id, *visible); err != nil {
		writeFinanceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, oapi.AccountabilityReportVisibility{PublicVisible: *visible})
}

func (s *server) GetPublicSchoolAccountabilityReports(w http.ResponseWriter, r *http.Request, slug string) {
	reports, err := s.portal.PublicReports(r.Context(), slug)
	if errors.Is(err, portal.ErrSchoolNotFound) {
		writeError(w, http.StatusNotFound, "not_found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal")
		return
	}
	out := make([]oapi.PublicAccountabilityReport, 0, len(reports))
	for _, rep := range reports {
		item := oapi.PublicAccountabilityReport{
			From: rep.From, To: rep.To, Term: rep.Term, PublishedAt: rep.PublishedAt,
			OpeningCents: rep.OpeningCents, ClosingCents: rep.ClosingCents,
			Totals:      make([]oapi.PublicCategoryTotal, 0, len(rep.Totals)),
			EventTotals: make([]oapi.PublicEventTotal, 0, len(rep.EventTotals)),
		}
		for _, c := range rep.Totals {
			item.Totals = append(item.Totals, oapi.PublicCategoryTotal{
				Name: c.Name, Direction: oapi.PublicCategoryTotalDirection(c.Direction), TotalCents: c.TotalCents,
			})
		}
		for _, e := range rep.EventTotals {
			item.EventTotals = append(item.EventTotals, oapi.PublicEventTotal{
				EventTitle: e.EventTitle, IncomeCents: e.IncomeCents, ExpenseCents: e.ExpenseCents, NetCents: e.NetCents,
			})
		}
		out = append(out, item)
	}
	writeJSON(w, http.StatusOK, out)
}
