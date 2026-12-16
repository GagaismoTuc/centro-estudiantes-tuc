package ranking_test

import (
	"slices"
	"testing"

	"github.com/GagaismoTuc/centro-estudiantes-tuc/api/internal/portal/ranking"
)

func TestComputeCompetitionRanks(t *testing.T) {
	items := []ranking.ScoredItem{
		{ID: "a", Name: "1° A", TotalPoints: 25},
		{ID: "b", Name: "1° B", TotalPoints: 25},
		{ID: "c", Name: "2° A", TotalPoints: 10},
		{ID: "d", Name: "3° A", TotalPoints: -5},
		{ID: "e", Name: "3° B", TotalPoints: -5},
		{ID: "f", Name: "4° A", TotalPoints: -15},
	}
	got := ranking.ComputeCompetitionRanks(items)
	want := []int{1, 1, 3, 4, 4, 6}
	if !slices.Equal(got, want) {
		t.Fatalf("ranks = %v, want %v", got, want)
	}
	if len(ranking.ComputeCompetitionRanks(nil)) != 0 {
		t.Fatal("expected empty ranks for empty slice")
	}
}
