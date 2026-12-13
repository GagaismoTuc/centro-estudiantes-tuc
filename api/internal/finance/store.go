// Package finance implements a tenant's append-only fund ledger.
package finance

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/GagaismoTuc/centro-estudiantes-tuc/api/internal/auth"
	"github.com/GagaismoTuc/centro-estudiantes-tuc/api/internal/budgets"
	"github.com/GagaismoTuc/centro-estudiantes-tuc/api/internal/db"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	ErrForbidden          = errors.New("finance: forbidden")
	ErrNotFound           = errors.New("finance: not found")
	ErrAmount             = errors.New("finance: invalid amount")
	ErrDate               = errors.New("finance: invalid date")
	ErrFutureDate         = errors.New("finance: future date")
	ErrDescription        = errors.New("finance: description required")
	ErrDescriptionLong    = errors.New("finance: description too long")
	ErrCategory           = errors.New("finance: invalid category")
	ErrReserved           = errors.New("finance: reserved category")
	ErrAlreadyReversed    = errors.New("finance: entry already reversed")
	ErrReverseReversal    = errors.New("finance: cannot reverse a reversal")
	ErrInvalidEventLink   = errors.New("finance: invalid event link")
	ErrHeadingNotInBudget = errors.New("finance: heading not in budget")
)
var uuidPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)
var argentina = time.FixedZone("Argentina", -3*60*60)

type Category struct {
	ID, Direction, Name string
	Active, Reserved    bool
}
type Entry struct {
	ID, CategoryID, Direction, Date, Description, RecordedBy string
	AmountCents                                              int64
	RecordedAt                                               time.Time
	// ReversesID is set on a Reversal. ReversalID, ReversedBy and ReversedOn are set on an entry
	// that was reversed: its Reversal's id, recorder name and date.
	ReversesID, ReversalID, ReversedBy, ReversedOn string
	// RosterMemberID and RosterMemberName are set on a Due payment's Entry: who paid. List, Get,
	// Report and Ledger clear them for viewers who may not see who paid (ADR 0004).
	RosterMemberID, RosterMemberName string
	HasReceipt                       bool
	// EventID, EventTitle, EventBudgetID, EventBudgetName, HeadingID and HeadingName link the Entry
	// to a Calendar Event and optionally its Event budget and Heading. Visible in the school ledger.
	EventID, EventTitle                                    string
	EventBudgetID, EventBudgetName, HeadingID, HeadingName string
}

// entryColumns selects an Entry of finance_entries e, with its Reversal r, optional Due payment
// payer pm, optional Calendar Event ev, and optional Event budget eb and Heading ch (LEFT JOINs),
// in the field order of Entry.
const entryColumns = `e.id::text,e.category_id::text,e.direction,to_char(e.entry_date,'YYYY-MM-DD'),e.description,e.recorded_by_name,e.amount_cents,e.recorded_at,
  COALESCE(e.reverses_id::text,''),COALESCE(r.id::text,''),COALESCE(r.recorded_by_name,''),COALESCE(to_char(r.entry_date,'YYYY-MM-DD'),''),
  COALESCE(pm.id::text,''),COALESCE(pm.full_name,''),
  EXISTS(SELECT 1 FROM finance_receipts fr WHERE fr.tenant_id=e.tenant_id AND fr.entry_id=e.id),
  COALESCE(e.event_id::text,''),COALESCE(ev.title,''),
  COALESCE(e.event_budget_id::text,''),COALESCE(eb.name,''),COALESCE(e.heading_id::text,''),COALESCE(ch.name,'')
  FROM finance_entries e LEFT JOIN finance_entries r ON r.tenant_id=e.tenant_id AND r.reverses_id=e.id
  LEFT JOIN finance_due_payments dp ON dp.tenant_id=e.tenant_id AND dp.entry_id=e.id
  LEFT JOIN roster_members pm ON pm.tenant_id=dp.tenant_id AND pm.id=dp.roster_member_id
  LEFT JOIN events ev ON ev.tenant_id=e.tenant_id AND ev.id=e.event_id
  LEFT JOIN event_budgets eb ON eb.tenant_id=e.tenant_id AND eb.id=e.event_budget_id
  LEFT JOIN contact_headings ch ON ch.tenant_id=e.tenant_id AND ch.id=e.heading_id`

// scanEntry scans one row produced by entryColumns into dst.
func scanEntry(row pgx.Row, dst *Entry) error {
	return row.Scan(
		&dst.ID, &dst.CategoryID, &dst.Direction, &dst.Date, &dst.Description, &dst.RecordedBy,
		&dst.AmountCents, &dst.RecordedAt, &dst.ReversesID, &dst.ReversalID, &dst.ReversedBy,
		&dst.ReversedOn, &dst.RosterMemberID, &dst.RosterMemberName, &dst.HasReceipt,
		&dst.EventID, &dst.EventTitle,
		&dst.EventBudgetID, &dst.EventBudgetName, &dst.HeadingID, &dst.HeadingName,
	)
}

type NewEntry struct {
	CategoryID, Direction, Date, Description string
	AmountCents                              int64
	EventID, EventBudgetID, HeadingID        string
}
type Store struct {
	pool     *pgxpool.Pool
	now      func() time.Time
	officers *auth.OfficerChecker
	// afterReportRead runs, when set by a test, while a publication holds its snapshot: after the
	// Fund report was read and before the Due totals are.
	afterReportRead func()
}

func NewStore(pool *pgxpool.Pool, now func() time.Time) *Store {
	if now == nil {
		panic("finance: clock required")
	}
	return &Store{pool: pool, now: now, officers: auth.NewOfficerChecker(nil)}
}

// SetPublisher installs the closed-election publisher invoked by Officer write checks (ADR 0007, #160).
func (s *Store) SetPublisher(publish auth.ElectionPublisher) {
	s.officers = auth.NewOfficerChecker(publish)
}

func (s *Store) requireOfficer(ctx context.Context, tx pgx.Tx, sess auth.Session) error {
	err := s.officers.RequireOfficer(ctx, tx, sess)
	if errors.Is(err, auth.ErrForbidden) {
		return ErrForbidden
	}
	return err
}

// withMember rechecks the active tenant membership on every operation.
func (s *Store) withMember(ctx context.Context, sess auth.Session, officer bool, fn func(pgx.Tx) error) error {
	return s.withMemberOptions(ctx, sess, officer, pgx.TxOptions{}, fn)
}

const maxRepeatableReadAttempts = 3

func isSerializationFailure(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "40001"
}

// withMemberOptions is withMember with explicit transaction options.
func (s *Store) withMemberOptions(ctx context.Context, sess auth.Session, officer bool, opts pgx.TxOptions, fn func(pgx.Tx) error) error {
	if sess.TenantID == "" || sess.UserID == "" {
		return ErrForbidden
	}
	attempts := 1
	if opts.IsoLevel == pgx.RepeatableRead {
		attempts = maxRepeatableReadAttempts
	}
	var err error
	for range attempts {
		err = s.runMemberTx(ctx, sess, officer, opts, fn)
		if !isSerializationFailure(err) {
			return err
		}
	}
	return err
}

func (s *Store) runMemberTx(ctx context.Context, sess auth.Session, officer bool, opts pgx.TxOptions, fn func(pgx.Tx) error) error {
	return db.WithTenantOptions(ctx, s.pool, sess.TenantID, opts, func(tx pgx.Tx) error {
		if officer {
			if err := s.requireOfficer(ctx, tx, sess); err != nil {
				return err
			}
			var hasRosterName bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM memberships m JOIN roster_members r ON r.tenant_id=m.tenant_id AND r.id=m.roster_member_id WHERE m.tenant_id=$1 AND m.user_id=$2)`, sess.TenantID, sess.UserID).Scan(&hasRosterName); err != nil {
				return err
			}
			if !hasRosterName {
				return ErrForbidden
			}
			return fn(tx)
		}
		var member, isVeedor bool
		err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM memberships WHERE tenant_id=$1 AND user_id=$2),
   EXISTS(SELECT 1 FROM memberships WHERE tenant_id=$1 AND user_id=$2 AND role='veedor')`, sess.TenantID, sess.UserID).Scan(&member, &isVeedor)
		if err != nil {
			return err
		}
		if !member {
			return ErrForbidden
		}
		if isVeedor {
			if err := auth.RequireMFA(sess); err != nil {
				return err
			}
		}
		return fn(tx)
	})
}
func (s *Store) Authorize(ctx context.Context, sess auth.Session) error {
	return s.withMember(ctx, sess, true, func(pgx.Tx) error { return nil })
}
func (s *Store) Categories(ctx context.Context, sess auth.Session) (out []Category, err error) {
	out = []Category{}
	err = s.withMember(ctx, sess, false, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT id::text,direction,name,active,reserved FROM finance_categories WHERE tenant_id=$1 ORDER BY direction,name,id`, sess.TenantID)
		if err != nil {
			return err
		}
		defer rows.Close()
		out, err = pgx.CollectRows(rows, pgx.RowToStructByPos[Category])
		return err
	})
	return
}
func (s *Store) Create(ctx context.Context, sess auth.Session, in NewEntry) (out Entry, err error) {
	err = s.withMember(ctx, sess, true, func(tx pgx.Tx) error {
		if in.AmountCents <= 0 {
			return ErrAmount
		}
		date, e := time.Parse("2006-01-02", in.Date)
		if e != nil || date.Format("2006-01-02") != in.Date {
			return ErrDate
		}
		if in.Date > s.now().In(argentina).Format("2006-01-02") {
			return ErrFutureDate
		}
		in.Description = strings.TrimSpace(in.Description)
		if in.Description == "" {
			return ErrDescription
		}
		if utf8.RuneCountInString(in.Description) > 500 {
			return ErrDescriptionLong
		}
		if !uuidPattern.MatchString(in.CategoryID) {
			return ErrNotFound
		}
		var direction string
		var active, reserved bool
		e = tx.QueryRow(ctx, `SELECT direction,active,reserved FROM finance_categories WHERE tenant_id=$1 AND id=$2 FOR KEY SHARE`, sess.TenantID, in.CategoryID).Scan(&direction, &active, &reserved)
		if errors.Is(e, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if e != nil {
			return e
		}
		if !active || direction != in.Direction {
			return ErrCategory
		}
		if reserved {
			return ErrReserved
		}
		link, e := resolveEventLink(ctx, tx, sess.TenantID, in)
		if e != nil {
			return e
		}
		name, e := officerName(ctx, tx, sess)
		if e != nil {
			return e
		}
		recordedAt := s.now()
		e = tx.QueryRow(ctx, `INSERT INTO finance_entries(tenant_id,category_id,direction,entry_date,amount_cents,description,recorded_by,recorded_by_name,recorded_at,event_id,event_budget_id,heading_id) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12) RETURNING id::text, recorded_at`, sess.TenantID, in.CategoryID, in.Direction, date, in.AmountCents, in.Description, sess.UserID, name, recordedAt, link.eventParam, link.budgetParam, link.headingParam).Scan(&out.ID, &out.RecordedAt)
		if e != nil {
			return e
		}
		if link.checkBudget {
			if e = checkBudgetTotals(ctx, tx, sess.TenantID, link.budgetID, link.budgetStart, link.budgetEnd); e != nil {
				return e
			}
		}
		out.CategoryID = in.CategoryID
		out.Direction = in.Direction
		out.Date = in.Date
		out.AmountCents = in.AmountCents
		out.Description = in.Description
		out.RecordedBy = name
		out.EventID = link.eventID
		out.EventTitle = link.eventTitle
		out.EventBudgetID = link.budgetID
		out.EventBudgetName = link.budgetName
		out.HeadingID = link.headingID
		out.HeadingName = link.headingName
		return nil
	})
	return
}

type resolvedEventLink struct {
	eventParam, budgetParam, headingParam any
	eventID, eventTitle                   string
	budgetID, budgetName                  string
	budgetStart, budgetEnd                string
	headingID, headingName                string
	checkBudget                           bool
}

func resolveHeadingInBudget(ctx context.Context, tx pgx.Tx, tenantID, budgetID, headingID string, archived bool) (string, error) {
	if !uuidPattern.MatchString(headingID) {
		return "", ErrNotFound
	}
	var headingName string
	err := tx.QueryRow(ctx, `SELECT name FROM contact_headings WHERE tenant_id=$1 AND id=$2`, tenantID, headingID).Scan(&headingName)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", err
	}
	if archived {
		return "", ErrInvalidEventLink
	}
	var hasLine bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM event_budget_lines WHERE tenant_id=$1 AND budget_id=$2 AND heading_id=$3)`, tenantID, budgetID, headingID).Scan(&hasLine); err != nil {
		return "", err
	}
	if !hasLine {
		return "", ErrHeadingNotInBudget
	}
	return headingName, nil
}

func resolveEventLink(ctx context.Context, tx pgx.Tx, tenantID string, in NewEntry) (resolvedEventLink, error) {
	if in.EventID == "" && in.EventBudgetID == "" && in.HeadingID == "" {
		return resolvedEventLink{}, nil
	}
	if in.EventID == "" {
		if (in.EventBudgetID == "") != (in.HeadingID == "") {
			return resolvedEventLink{}, ErrInvalidEventLink
		}
		if !uuidPattern.MatchString(in.EventBudgetID) || !uuidPattern.MatchString(in.HeadingID) {
			return resolvedEventLink{}, ErrNotFound
		}
		var out resolvedEventLink
		var archived bool
		// Lock the budget before inserting an entry, matching saveLine and avoiding lock inversion (#145).
		e := tx.QueryRow(ctx, `SELECT name, archived_at IS NOT NULL, starts_on::text, ends_on::text, event_id::text FROM event_budgets WHERE tenant_id=$1 AND id=$2 FOR UPDATE`, tenantID, in.EventBudgetID).Scan(&out.budgetName, &archived, &out.budgetStart, &out.budgetEnd, &out.eventID)
		if errors.Is(e, pgx.ErrNoRows) {
			return resolvedEventLink{}, ErrNotFound
		}
		if e != nil {
			return resolvedEventLink{}, e
		}
		if e = tx.QueryRow(ctx, `SELECT title FROM events WHERE tenant_id=$1 AND id=$2`, tenantID, out.eventID).Scan(&out.eventTitle); e != nil && !errors.Is(e, pgx.ErrNoRows) {
			return resolvedEventLink{}, e
		}
		headingName, e := resolveHeadingInBudget(ctx, tx, tenantID, in.EventBudgetID, in.HeadingID, archived)
		if e != nil {
			return resolvedEventLink{}, e
		}
		out.budgetID = in.EventBudgetID
		out.headingID = in.HeadingID
		out.headingName = headingName
		out.eventParam = out.eventID
		out.budgetParam = out.budgetID
		out.headingParam = out.headingID
		out.checkBudget = true
		return out, nil
	}

	if !uuidPattern.MatchString(in.EventID) {
		return resolvedEventLink{}, ErrNotFound
	}
	var out resolvedEventLink
	e := tx.QueryRow(ctx, `SELECT title FROM events WHERE tenant_id=$1 AND id=$2 FOR KEY SHARE`, tenantID, in.EventID).Scan(&out.eventTitle)
	if errors.Is(e, pgx.ErrNoRows) {
		return resolvedEventLink{}, ErrNotFound
	}
	if e != nil {
		return resolvedEventLink{}, e
	}
	out.eventID = in.EventID
	out.eventParam = in.EventID

	var budgetID, budgetName, budgetStart, budgetEnd string
	var archived bool
	e = tx.QueryRow(ctx, `SELECT id::text, name, archived_at IS NOT NULL, starts_on::text, ends_on::text FROM event_budgets WHERE tenant_id=$1 AND event_id=$2 FOR UPDATE`, tenantID, in.EventID).Scan(&budgetID, &budgetName, &archived, &budgetStart, &budgetEnd)
	if errors.Is(e, pgx.ErrNoRows) {
		if in.HeadingID != "" || in.EventBudgetID != "" {
			return resolvedEventLink{}, ErrInvalidEventLink
		}
		return out, nil
	}
	if e != nil {
		return resolvedEventLink{}, e
	}
	if in.EventBudgetID != "" && in.EventBudgetID != budgetID {
		return resolvedEventLink{}, ErrInvalidEventLink
	}
	if in.HeadingID != "" {
		headingName, e := resolveHeadingInBudget(ctx, tx, tenantID, budgetID, in.HeadingID, archived)
		if e != nil {
			return resolvedEventLink{}, e
		}
		out.budgetID = budgetID
		out.budgetName = budgetName
		out.budgetStart = budgetStart
		out.budgetEnd = budgetEnd
		out.headingID = in.HeadingID
		out.headingName = headingName
		out.budgetParam = budgetID
		out.headingParam = in.HeadingID
		out.checkBudget = true
		return out, nil
	}
	if archived {
		if in.EventBudgetID != "" {
			return resolvedEventLink{}, ErrInvalidEventLink
		}
		return out, nil
	}
	out.budgetID = budgetID
	out.budgetName = budgetName
	out.budgetStart = budgetStart
	out.budgetEnd = budgetEnd
	out.budgetParam = budgetID
	out.checkBudget = true
	return out, nil
}

// officerName is the Roster name an officer's entries are recorded under.
func officerName(ctx context.Context, tx pgx.Tx, sess auth.Session) (string, error) {
	var name string
	err := tx.QueryRow(ctx, `SELECT rm.full_name FROM memberships m JOIN roster_members rm ON rm.tenant_id=m.tenant_id AND rm.id=m.roster_member_id WHERE m.tenant_id=$1 AND m.user_id=$2 LIMIT 1`, sess.TenantID, sess.UserID).Scan(&name)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrForbidden
	}
	return name, err
}

// Reverse records, in one transaction, the Reversal of entry id: same amount and category, the
// opposite direction, today's date in Argentina and "Reversión: " plus the original description.
// The unique reference on reverses_id settles parallel reversals: the loser gets ErrAlreadyReversed.
func (s *Store) Reverse(ctx context.Context, sess auth.Session, id string) (out Entry, err error) {
	err = s.withMember(ctx, sess, true, func(tx pgx.Tx) error {
		if !uuidPattern.MatchString(id) {
			return ErrNotFound
		}
		var original Entry
		e := scanEntry(tx.QueryRow(ctx, `SELECT `+entryColumns+` WHERE e.tenant_id=$1 AND e.id=$2`, sess.TenantID, id), &original)
		if errors.Is(e, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if e != nil {
			return e
		}
		if original.ReversesID != "" {
			return ErrReverseReversal
		}
		if original.ReversalID != "" {
			return ErrAlreadyReversed
		}
		var budgetStart, budgetEnd string
		if original.EventBudgetID != "" {
			e = tx.QueryRow(ctx, `SELECT starts_on::text,ends_on::text FROM event_budgets WHERE tenant_id=$1 AND id=$2 FOR UPDATE`, sess.TenantID, original.EventBudgetID).Scan(&budgetStart, &budgetEnd)
			if e != nil {
				return e
			}
		}
		name, e := officerName(ctx, tx, sess)
		if e != nil {
			return e
		}
		out = Entry{
			CategoryID:      original.CategoryID,
			Direction:       "income",
			Date:            s.now().In(argentina).Format("2006-01-02"),
			Description:     "Reversión: " + original.Description,
			RecordedBy:      name,
			AmountCents:     original.AmountCents,
			ReversesID:      original.ID,
			EventID:         original.EventID,
			EventTitle:      original.EventTitle,
			EventBudgetID:   original.EventBudgetID,
			EventBudgetName: original.EventBudgetName,
			HeadingID:       original.HeadingID,
			HeadingName:     original.HeadingName,
		}
		if original.Direction == "income" {
			out.Direction = "expense"
		}
		e = tx.QueryRow(ctx, `INSERT INTO finance_entries(tenant_id,category_id,direction,entry_date,amount_cents,description,recorded_by,recorded_by_name,recorded_at,reverses_id,event_id,event_budget_id,heading_id) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,NULLIF($11,'')::uuid,NULLIF($12,'')::uuid,NULLIF($13,'')::uuid) RETURNING id::text, recorded_at`, sess.TenantID, out.CategoryID, out.Direction, out.Date, out.AmountCents, out.Description, sess.UserID, name, s.now(), out.ReversesID, out.EventID, out.EventBudgetID, out.HeadingID).Scan(&out.ID, &out.RecordedAt)
		var pgErr *pgconn.PgError
		if errors.As(e, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == "finance_entries_reverses_id_key" {
			return ErrAlreadyReversed
		}
		if e != nil {
			return e
		}
		if out.EventBudgetID != "" {
			return checkBudgetTotals(ctx, tx, sess.TenantID, out.EventBudgetID, budgetStart, budgetEnd)
		}
		return nil
	})
	if err != nil {
		return Entry{}, err
	}
	return
}

func checkBudgetTotals(ctx context.Context, tx pgx.Tx, tenantID, budgetID, start, end string) error {
	err := budgets.CheckTotals(ctx, tx, tenantID, budgetID, start, end)
	if errors.Is(err, budgets.ErrAmount) {
		return ErrAmount
	}
	return err
}

func (s *Store) List(ctx context.Context, sess auth.Session) (out []Entry, err error) {
	out = []Entry{}
	err = s.withMember(ctx, sess, false, func(tx pgx.Tx) error {
		rows, e := tx.Query(ctx, `SELECT `+entryColumns+` WHERE e.tenant_id=$1 ORDER BY e.recorded_at DESC,e.id DESC`, sess.TenantID)
		if e != nil {
			return e
		}
		defer rows.Close()
		if out, e = pgx.CollectRows(rows, pgx.RowToStructByPos[Entry]); e != nil {
			return e
		}
		return hidePayers(ctx, tx, sess, out)
	})
	return
}

// hidePayers clears who paid from Due payment Entries unless the session may see it: Officers,
// School admins and Veedores with a verified second factor, as for the per-student list (ADR 0004,
// ADR 0001 2FA rule 5); Students never do.
func hidePayers(ctx context.Context, tx pgx.Tx, sess auth.Session, entries []Entry) error {
	sees, err := hasDueRole(ctx, tx, sess, dueReaderRoles)
	if err != nil || (sees && auth.RequireMFA(sess) == nil) {
		return err
	}
	for i := range entries {
		entries[i].RosterMemberID, entries[i].RosterMemberName = "", ""
	}
	return nil
}
func (s *Store) Get(ctx context.Context, sess auth.Session, id string) (out Entry, err error) {
	err = s.withMember(ctx, sess, false, func(tx pgx.Tx) error {
		if !uuidPattern.MatchString(id) {
			return ErrNotFound
		}
		e := scanEntry(tx.QueryRow(ctx, `SELECT `+entryColumns+` WHERE e.tenant_id=$1 AND e.id=$2`, sess.TenantID, id), &out)
		if errors.Is(e, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if e != nil {
			return e
		}
		one := []Entry{out}
		e = hidePayers(ctx, tx, sess, one)
		out = one[0]
		return e
	})
	return
}
func (s *Store) Balance(ctx context.Context, sess auth.Session) (out string, err error) {
	err = s.withMember(ctx, sess, false, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT COALESCE(sum(CASE direction WHEN 'income' THEN amount_cents ELSE -amount_cents END),0)::text FROM finance_entries WHERE tenant_id=$1`, sess.TenantID).Scan(&out)
	})
	return
}
