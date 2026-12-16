package finance

import (
	"context"
	"errors"
	"sort"
	"strings"
	"time"

	"github.com/GagaismoTuc/centro-estudiantes-tuc/api/internal/auth"
	"github.com/jackc/pgx/v5"
)

// ErrInvalidRange is a missing or malformed date, or from after to.
var ErrInvalidRange = errors.New("finance: invalid range")

// CategoryTotal is the signed net (income +, expense −) of one Category's Entries in a range.
// A Reversal counts in its original's Category with the opposite sign, so it can turn an income
// Category negative.
type CategoryTotal struct {
	CategoryID, Direction, Name string
	TotalCents                  int64
}

// EventTotal summarizes the signed income, expense and net balance of one Calendar Event.
type EventTotal struct {
	EventID      string `json:"eventId"`
	EventTitle   string `json:"eventTitle"`
	IncomeCents  int64  `json:"incomeCents"`
	ExpenseCents int64  `json:"expenseCents"`
	NetCents     int64  `json:"netCents"`
}

// ReportEvent is a Calendar Event option available for filtering Fund reports.
type ReportEvent struct {
	ID, SchoolYearID, Title, StartsOn, EndsOn string
}

// Report is the Fund report (Informe de caja) for the inclusive range [From, To] by Entry date,
// optionally filtered by Calendar Event. ClosingCents is OpeningCents plus the sum of Totals.
type Report struct {
	From, To, EventID, EventTitle string
	OpeningCents, ClosingCents    int64
	// Entries in the range, oldest first (entry date, then recording time).
	Entries []Entry
	// Totals of the Categories with Entries in the range: income Categories first, then by name.
	Totals []CategoryTotal
	// EventTotals breaks down Entries tagged with a Calendar Event within the report.
	EventTotals []EventTotal
	// SeesPayers reports whether the reader may see who paid a Due (see seesPayers).
	SeesPayers bool
}

// Ledger is the ledger a member exports: Entries oldest first, the names of the school's
// Categories by id and whether the reader may see who paid a Due.
type Ledger struct {
	Entries    []Entry
	Categories map[string]string
	SeesPayers bool
}

// ledgerQuery selects a tenant's Entries oldest first; NULL bounds select the whole ledger or all dates.
const ledgerQuery = `SELECT ` + entryColumns + ` WHERE e.tenant_id=$1 AND ($2::date IS NULL OR e.entry_date BETWEEN $2::date AND $3::date) AND ($4::uuid IS NULL OR e.event_id=$4::uuid) ORDER BY e.entry_date,e.recorded_at,e.id`

// seesPayers reports whether sess may see who paid a Due (ADR 0004): the Board or a School admin,
// with the two-factor session the Due list already requires of them. Everyone else, Students
// included, reads the ledger without payer names.
// shortcut: the Veedor role does not exist yet; add it here when #28 creates it.
func seesPayers(ctx context.Context, tx pgx.Tx, sess auth.Session) (bool, error) {
	if auth.RequireMFA(sess) != nil {
		return false, nil
	}
	var ok bool
	err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM memberships m WHERE m.tenant_id=$1 AND m.user_id=$2 AND (m.role IN ('officer','school_admin')
  OR EXISTS (SELECT 1 FROM officer_positions p WHERE p.tenant_id=m.tenant_id AND p.roster_member_id=m.roster_member_id)))`, sess.TenantID, sess.UserID).Scan(&ok)
	return ok, err
}

func seesAllEvents(ctx context.Context, tx pgx.Tx, sess auth.Session) (bool, error) {
	if auth.RequireMFA(sess) != nil {
		return false, nil
	}
	var ok bool
	err := tx.QueryRow(ctx, `SELECT EXISTS (
		SELECT 1 FROM memberships m
		WHERE m.tenant_id = $1 AND m.user_id = $2 AND (
			m.role IN ('officer', 'school_admin', 'veedor')
			OR EXISTS (SELECT 1 FROM officer_positions p WHERE p.tenant_id = m.tenant_id AND p.roster_member_id = m.roster_member_id)
		)
	)`, sess.TenantID, sess.UserID).Scan(&ok)
	return ok, err
}

// ReportEvents lists the Calendar Events a member may select when filtering Fund reports.
func (s *Store) ReportEvents(ctx context.Context, sess auth.Session) (out []ReportEvent, err error) {
	out = []ReportEvent{}
	err = s.withMember(ctx, sess, false, func(tx pgx.Tx) error {
		includeAll, e := seesAllEvents(ctx, tx, sess)
		if e != nil {
			return e
		}
		rows, e := tx.Query(ctx, `
			SELECT ev.id::text, ev.school_year_id::text, ev.title, ev.starts_on::text, ev.ends_on::text
			FROM events ev
			WHERE ev.tenant_id = $1
			  AND (
			      $2::boolean
			      OR ev.status IN ('published', 'cancelled')
			      OR EXISTS (SELECT 1 FROM finance_entries fe WHERE fe.tenant_id = ev.tenant_id AND fe.event_id = ev.id)
			  )
			ORDER BY ev.starts_on DESC, lower(ev.title), ev.id`, sess.TenantID, includeAll)
		if e != nil {
			return e
		}
		defer rows.Close()
		out, e = pgx.CollectRows(rows, pgx.RowToStructByPos[ReportEvent])
		return e
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// Ledger reads the ledger for export by any member of the school; it writes nothing. With from and
// to empty it returns every Entry; otherwise both are validated like the report's range.
func (s *Store) Ledger(ctx context.Context, sess auth.Session, from, to string) (out Ledger, err error) {
	var lo, hi any
	if from != "" || to != "" {
		if err := ValidateRange(from, to); err != nil {
			return Ledger{}, err
		}
		lo, hi = from, to
	}
	err = s.withMember(ctx, sess, false, func(tx pgx.Tx) error {
		rows, e := tx.Query(ctx, ledgerQuery, sess.TenantID, lo, hi, nil)
		if e != nil {
			return e
		}
		if out.Entries, e = pgx.CollectRows(rows, pgx.RowToStructByPos[Entry]); e != nil {
			return e
		}
		if e = hidePayers(ctx, tx, sess, out.Entries); e != nil {
			return e
		}
		cats, e := tx.Query(ctx, `SELECT id::text,name FROM finance_categories WHERE tenant_id=$1`, sess.TenantID)
		if e != nil {
			return e
		}
		out.Categories = map[string]string{}
		var id, name string
		if _, e = pgx.ForEachRow(cats, []any{&id, &name}, func() error { out.Categories[id] = name; return nil }); e != nil {
			return e
		}
		out.SeesPayers, e = seesPayers(ctx, tx, sess)
		return e
	})
	if err != nil {
		return Ledger{}, err
	}
	return out, nil
}

// ValidateRange checks that from and to are YYYY-MM-DD dates and from is not after to.
func ValidateRange(from, to string) error {
	f, err := time.Parse("2006-01-02", from)
	if err != nil || f.Format("2006-01-02") != from {
		return ErrInvalidRange
	}
	t, err := time.Parse("2006-01-02", to)
	if err != nil || t.Format("2006-01-02") != to {
		return ErrInvalidRange
	}
	if f.After(t) {
		return ErrInvalidRange
	}
	return nil
}

// reportTotalsQuery returns, in one snapshot, the opening balance (the row with an empty
// Category id, always first) and the signed total of each Category in the scope.
const reportTotalsQuery = `WITH s AS (
  SELECT category_id, entry_date, CASE direction WHEN 'income' THEN amount_cents ELSE -amount_cents END AS cents
  FROM finance_entries
  WHERE tenant_id=$1
    AND ($3::date IS NULL OR entry_date <= $3::date)
    AND ($4::uuid IS NULL OR event_id=$4::uuid))
SELECT id, direction, name, cents FROM (
  SELECT '' AS id, '' AS direction, '' AS name,
         CASE WHEN $2::date IS NULL THEN 0::bigint
              ELSE COALESCE((SELECT sum(cents)::bigint FROM s WHERE entry_date < $2::date), 0::bigint)
         END AS cents
  UNION ALL
  SELECT c.id::text, c.direction, c.name, sum(s.cents)::bigint FROM s JOIN finance_categories c ON c.tenant_id=$1 AND c.id=s.category_id
    WHERE ($2::date IS NULL OR s.entry_date >= $2::date) GROUP BY c.id, c.direction, c.name) t
ORDER BY id <> '', direction = 'expense', name, id`

// Report computes the Fund report on demand for any member of the school; it writes nothing.
func (s *Store) Report(ctx context.Context, sess auth.Session, from, to string) (out Report, err error) {
	return s.ReportFiltered(ctx, sess, from, to, "")
}

// ReportFiltered computes the Fund report for an optional inclusive date range and optional Calendar Event.
func (s *Store) ReportFiltered(ctx context.Context, sess auth.Session, from, to, eventID string) (out Report, err error) {
	if eventID == "" || from != "" || to != "" {
		if err := ValidateRange(from, to); err != nil {
			return Report{}, err
		}
	}
	if eventID != "" && !uuidPattern.MatchString(eventID) {
		return Report{}, ErrNotFound
	}
	err = s.withMember(ctx, sess, false, func(tx pgx.Tx) error {
		var eventTitle string
		if eventID != "" {
			includeAll, e := seesAllEvents(ctx, tx, sess)
			if e != nil {
				return e
			}
			e = tx.QueryRow(ctx, `
				SELECT ev.title
				FROM events ev
				WHERE ev.tenant_id = $1 AND ev.id = $2
				  AND (
				      $3::boolean
				      OR ev.status IN ('published', 'cancelled')
				      OR EXISTS (SELECT 1 FROM finance_entries fe WHERE fe.tenant_id = ev.tenant_id AND fe.event_id = ev.id)
				  )`, sess.TenantID, eventID, includeAll).Scan(&eventTitle)
			if errors.Is(e, pgx.ErrNoRows) {
				return ErrNotFound
			}
			if e != nil {
				return e
			}
		}
		var e error
		if out, e = buildReport(ctx, tx, sess.TenantID, from, to, eventID, eventTitle); e != nil {
			return e
		}
		if e = hidePayers(ctx, tx, sess, out.Entries); e != nil {
			return e
		}
		out.SeesPayers, e = seesPayers(ctx, tx, sess)
		return e
	})
	if err != nil {
		return Report{}, err
	}
	return out, nil
}

// buildReport computes the Fund report of tenant for a validated scope inside tx, with payer names
// still set on payment Entries; callers decide who may see them.
func buildReport(ctx context.Context, tx pgx.Tx, tenant, from, to, eventID, eventTitle string) (out Report, err error) {
	var lo, hi, ev any
	if from != "" && to != "" {
		lo, hi = from, to
	}
	if eventID != "" {
		ev = eventID
	}
	rows, err := tx.Query(ctx, reportTotalsQuery, tenant, lo, hi, ev)
	if err != nil {
		return Report{}, err
	}
	all, err := pgx.CollectRows(rows, pgx.RowToStructByPos[CategoryTotal])
	if err != nil {
		return Report{}, err
	}
	out.OpeningCents, out.ClosingCents = all[0].TotalCents, all[0].TotalCents
	out.Totals = all[1:]
	for _, c := range out.Totals {
		out.ClosingCents += c.TotalCents
	}
	rows, err = tx.Query(ctx, ledgerQuery, tenant, lo, hi, ev)
	if err != nil {
		return Report{}, err
	}
	if out.Entries, err = pgx.CollectRows(rows, pgx.RowToStructByPos[Entry]); err != nil {
		return Report{}, err
	}
	out.From, out.To = from, to
	out.EventID, out.EventTitle = eventID, eventTitle
	out.EventTotals = computeEventTotals(out.Entries, out.Totals)
	return out, nil
}

func computeEventTotals(entries []Entry, totals []CategoryTotal) []EventTotal {
	catDir := make(map[string]string, len(totals))
	for _, t := range totals {
		catDir[t.CategoryID] = t.Direction
	}
	byEvent := map[string]*EventTotal{}
	for _, e := range entries {
		if e.EventID == "" {
			continue
		}
		acc := byEvent[e.EventID]
		if acc == nil {
			acc = &EventTotal{EventID: e.EventID, EventTitle: e.EventTitle}
			byEvent[e.EventID] = acc
		}
		signed := e.AmountCents
		if e.Direction != "income" {
			signed = -signed
		}
		dir := catDir[e.CategoryID]
		if dir == "" {
			dir = e.Direction
		}
		if dir == "income" {
			acc.IncomeCents += signed
		} else {
			acc.ExpenseCents += signed
		}
	}
	out := make([]EventTotal, 0, len(byEvent))
	for _, et := range byEvent {
		et.NetCents = et.IncomeCents + et.ExpenseCents
		out = append(out, *et)
	}
	sort.Slice(out, func(i, j int) bool {
		li, lj := strings.ToLower(out[i].EventTitle), strings.ToLower(out[j].EventTitle)
		if li != lj {
			return li < lj
		}
		if out[i].EventTitle != out[j].EventTitle {
			return out[i].EventTitle < out[j].EventTitle
		}
		return out[i].EventID < out[j].EventID
	})
	return out
}
