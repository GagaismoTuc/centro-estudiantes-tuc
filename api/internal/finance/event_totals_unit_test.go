package finance

import "testing"

func TestComputeEventTotalsReversalAndSorting(t *testing.T) {
	totals := []CategoryTotal{
		{CategoryID: "cat-inc", Direction: "income", Name: "Ventas", TotalCents: 30000},
		{CategoryID: "cat-exp", Direction: "expense", Name: "Alquileres", TotalCents: -5000},
	}
	entries := []Entry{
		{ID: "e1", CategoryID: "cat-inc", Direction: "income", AmountCents: 30000, EventID: "ev-b", EventTitle: "Peña", Date: "2026-10-01"},
		{ID: "e2", CategoryID: "cat-exp", Direction: "expense", AmountCents: 12000, EventID: "ev-b", EventTitle: "Peña", Date: "2026-10-02"},
		{ID: "e3", CategoryID: "cat-exp", Direction: "income", AmountCents: 12000, ReversesID: "e2", EventID: "ev-b", EventTitle: "Peña", Date: "2026-10-03"},
		{ID: "e4", CategoryID: "cat-exp", Direction: "expense", AmountCents: 5000, EventID: "ev-a", EventTitle: "Debate", Date: "2026-10-04"},
		{ID: "e5", CategoryID: "cat-inc", Direction: "income", AmountCents: 9000, EventID: "", Date: "2026-10-05"},
	}

	got := computeEventTotals(entries, totals)
	if len(got) != 2 {
		t.Fatalf("len = %d, want 2: %+v", len(got), got)
	}
	if got[0].EventID != "ev-a" || got[0].IncomeCents != 0 || got[0].ExpenseCents != -5000 || got[0].NetCents != -5000 {
		t.Fatalf("unexpected Debate totals: %+v", got[0])
	}
	if got[1].EventID != "ev-b" || got[1].IncomeCents != 30000 || got[1].ExpenseCents != 0 || got[1].NetCents != 30000 {
		t.Fatalf("unexpected Peña totals (reversal must cancel expenseCents): %+v", got[1])
	}
}
