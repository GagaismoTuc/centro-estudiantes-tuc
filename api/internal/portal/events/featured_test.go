package events

import (
	"testing"
	"time"

	"github.com/GagaismoTuc/centro-estudiantes-tuc/api/internal/auth"
)

func TestFeaturedSessionGuard(t *testing.T) {
	s := NewStore(nil, time.Now)
	if _, err := s.Featured(t.Context(), auth.Session{}); err != ErrForbidden {
		t.Fatalf("read without session: %v", err)
	}
	if err := s.SetFeatured(t.Context(), auth.Session{}, "", nil); err != ErrForbidden {
		t.Fatalf("clear without session: %v", err)
	}
}

func TestEventSport(t *testing.T) {
	football, other := "football", "other"
	for _, tc := range []struct {
		name, category string
		sport          *string
		valid          bool
	}{
		{"generic sport", CategoryDeportiva, nil, true},
		{"football", CategoryDeportiva, &football, true},
		{"unknown", CategoryDeportiva, &other, false},
		{"wrong category", CategoryCultural, &football, false},
		{"non-sports", CategoryCultural, nil, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if validSport(tc.category, tc.sport) != tc.valid {
				t.Fatalf("want valid=%v", tc.valid)
			}
		})
	}
}
