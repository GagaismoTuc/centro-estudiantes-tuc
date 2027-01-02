package httpapi

import (
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/GagaismoTuc/centro-estudiantes-tuc/api/internal/oapi"
)

func TestFeaturedJSON(t *testing.T) {
	for _, tc := range []struct {
		name, body string
		dst        any
		accept     bool
	}{
		{"patch case", `{"Sport":"football"}`, &oapi.UpdateEventRequest{}, false},
		{"create case", `{"SPORT":"football"}`, &oapi.CreateEventRequest{}, false},
		{"duplicate sport", `{"sport":"football","s\u0070ort":null}`, &oapi.UpdateEventRequest{}, false},
		{"duplicate create", `{"sport":null,"sport":"football"}`, &oapi.CreateEventRequest{}, false},
		{"duplicate clear", `{"schoolYearId":"year","eventId":"pick","eventId":null}`, &oapi.PutFeaturedEventJSONRequestBody{}, false},
		{"duplicate year", `{"schoolYearId":"old","schoolYear\u0049d":"year","eventId":null}`, &oapi.PutFeaturedEventJSONRequestBody{}, false},
		{"year case", `{"schoolYearID":"year","eventId":null}`, &oapi.PutFeaturedEventJSONRequestBody{}, false},
		{"pick case", `{"schoolYearId":"year","eventID":null}`, &oapi.PutFeaturedEventJSONRequestBody{}, false},
		{"clear pick", `{"schoolYearId":"year","eventId":null}`, &oapi.PutFeaturedEventJSONRequestBody{}, true},
		{"clear sport", `{"sport":null}`, &oapi.UpdateEventRequest{}, true},
		{"legacy create", `{"schoolYearID":"year","Title":"A","title":"B","sport":"football"}`, &oapi.CreateEventRequest{}, true},
		{"legacy cancel", `{"CancellationReason":"A","cancellationReason":"B"}`, &oapi.CancelEventRequest{}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			req := httptest.NewRequest("POST", "/", strings.NewReader(tc.body))
			fields, ok := decodeEventJSON(rec, req, tc.dst, false)
			if tc.accept {
				if !ok || fields == nil || rec.Body.Len() != 0 {
					t.Fatalf("unexpected rejection: %d %s", rec.Code, rec.Body)
				}
			} else if ok || fields != nil || rec.Code != 400 || strings.TrimSpace(rec.Body.String()) != `{"error":"bad_request"}` {
				t.Fatalf("expected bad_request, got accepted=%v status=%d body=%s", ok, rec.Code, rec.Body)
			}
		})
	}
}
