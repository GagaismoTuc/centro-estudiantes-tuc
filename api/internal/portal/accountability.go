package portal

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
)

const visibleReportsSQL = `
	FROM finance_accountability_reports r
	JOIN school_portal_settings s ON s.tenant_id=r.tenant_id
	WHERE r.tenant_id=$1 AND s.public_accountability_enabled AND r.public_visible`

type PublicReport struct {
	From, To, Term             string
	PublishedAt                time.Time
	OpeningCents, ClosingCents int64
	Totals                     []struct {
		Direction, Name string
		TotalCents      int64
	}
	EventTotals []struct {
		EventTitle                          string
		IncomeCents, ExpenseCents, NetCents int64
	}
}

func (s *Store) PublicReports(ctx context.Context, slug string) ([]PublicReport, error) {
	var reports []PublicReport
	err := s.WithSchoolReadOnly(ctx, slug, func(tx pgx.Tx, school SchoolIdentity) error {
		rows, err := tx.Query(ctx, `
			SELECT to_char(r.period_from,'YYYY-MM-DD'), to_char(r.period_to,'YYYY-MM-DD'), r.term, r.published_at,
				(r.report->>'openingCents')::bigint, (r.report->>'closingCents')::bigint,
				r.report->'totals',
				(SELECT jsonb_agg(item ORDER BY ord)
				 FROM jsonb_array_elements(NULLIF(r.report->'eventTotals','null'::jsonb)) WITH ORDINALITY AS t(item, ord)
				 JOIN events e ON e.tenant_id=r.tenant_id AND e.id=(item->>'eventId')::uuid
				 WHERE e.status IN ('published','cancelled'))
			`+visibleReportsSQL+` ORDER BY r.published_at DESC, r.id DESC`, school.ID)
		if err != nil {
			return err
		}
		reports, err = pgx.CollectRows(rows, pgx.RowToStructByPos[PublicReport])
		return err
	})
	return reports, err
}
