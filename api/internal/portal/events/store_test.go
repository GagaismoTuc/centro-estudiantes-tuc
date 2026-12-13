package events

import (
	"context"
	"testing"
	"time"

	"github.com/GagaismoTuc/centro-estudiantes-tuc/api/internal/auth"
)

func TestNewStoreRequiresClock(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("expected NewStore(nil, nil) to panic")
		}
	}()
	NewStore(nil, nil)
}

func TestStoreGuardsWithoutPool(t *testing.T) {
	s := NewStore(nil, time.Now)
	ctx := context.Background()

	if err := s.AuthorizeWrite(ctx, auth.Session{}); err != ErrForbidden {
		t.Fatalf("empty session AuthorizeWrite err = %v, want %v", err, ErrForbidden)
	}
	if _, err := s.List(ctx, auth.Session{}, ListFilter{}); err != ErrForbidden {
		t.Fatalf("empty session List err = %v, want %v", err, ErrForbidden)
	}
	if _, err := s.Create(ctx, auth.Session{}, CreateInput{}); err != ErrForbidden {
		t.Fatalf("empty session Create err = %v, want %v", err, ErrForbidden)
	}
	if _, err := s.Update(ctx, auth.Session{}, "not-a-uuid", UpdateInput{}); err != ErrForbidden {
		t.Fatalf("empty session Update err = %v, want %v", err, ErrForbidden)
	}
	if _, err := s.Publish(ctx, auth.Session{}, "not-a-uuid"); err != ErrForbidden {
		t.Fatalf("empty session Publish err = %v, want %v", err, ErrForbidden)
	}
	if _, err := s.Cancel(ctx, auth.Session{}, "not-a-uuid", nil); err != ErrForbidden {
		t.Fatalf("empty session Cancel err = %v, want %v", err, ErrForbidden)
	}
}

func TestValidateEventFields(t *testing.T) {
	str := func(v string) *string { return &v }
	for _, tc := range []struct {
		name        string
		title       string
		startsOn    string
		endsOn      string
		category    string
		startTime   *string
		endTime     *string
		location    *string
		description *string
		wantErr     error
	}{
		{name: "blank title", title: "   ", startsOn: "2026-09-21", endsOn: "2026-09-21", category: CategoryDeportiva, wantErr: ErrInvalidTitle},
		{name: "reversed dates", title: "Torneo", startsOn: "2026-09-22", endsOn: "2026-09-21", category: CategoryDeportiva, wantErr: ErrInvalidRange},
		{name: "endTime without startTime", title: "Torneo", startsOn: "2026-09-21", endsOn: "2026-09-21", category: CategoryDeportiva, endTime: str("12:00"), wantErr: ErrInvalidTime},
		{name: "same day reversed times", title: "Torneo", startsOn: "2026-09-21", endsOn: "2026-09-21", category: CategoryDeportiva, startTime: str("14:00"), endTime: str("12:00"), wantErr: ErrInvalidTime},
		{name: "bad time format", title: "Torneo", startsOn: "2026-09-21", endsOn: "2026-09-21", category: CategoryDeportiva, startTime: str("9:00"), wantErr: ErrInvalidTime},
		{name: "bad category", title: "Torneo", startsOn: "2026-09-21", endsOn: "2026-09-21", category: "academica", wantErr: ErrInvalidCategory},
		{name: "valid multi-day", title: " Semana ", startsOn: "2026-09-21", endsOn: "2026-09-25", category: CategoryRecreativa, startTime: str("18:00"), endTime: str("09:00"), location: str(" Patio "), wantErr: nil},
	} {
		_, _, _, _, _, _, _, err := validateEventFields(tc.title, tc.startsOn, tc.endsOn, tc.category, tc.startTime, tc.endTime, tc.location, tc.description)
		if err != tc.wantErr {
			t.Fatalf("%s: got err=%v, want %v", tc.name, err, tc.wantErr)
		}
	}
}
