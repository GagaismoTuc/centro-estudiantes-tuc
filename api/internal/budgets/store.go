// Package budgets stores event budgets for a school.
package budgets

import (
	"context"
	"errors"
	"fmt"
	"math/big"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/GagaismoTuc/centro-estudiantes-tuc/api/internal/auth"
	"github.com/GagaismoTuc/centro-estudiantes-tuc/api/internal/db"
	"github.com/GagaismoTuc/centro-estudiantes-tuc/api/internal/portal/schoolyears"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	ErrForbidden    = errors.New("budgets: forbidden")
	ErrNameRequired = errors.New("budgets: name required")
	ErrNameTooLong  = errors.New("budgets: name too long")
	ErrInvalidRange = errors.New("budgets: invalid range")
)

type Budget struct {
	ID, EventID, Name, StartsOn, EndsOn string
	Archived                            bool
}
type Store struct{ pool *pgxpool.Pool }

func NewStore(pool *pgxpool.Pool) *Store { return &Store{pool: pool} }

func (s *Store) asOfficer(ctx context.Context, sess auth.Session, fn func(pgx.Tx) error) error {
	if sess.TenantID == "" {
		return ErrForbidden
	}
	return s.withRole(ctx, sess, false, fn)
}

func (s *Store) asReader(ctx context.Context, sess auth.Session, fn func(pgx.Tx) error) error {
	return s.withRole(ctx, sess, true, fn)
}
func (s *Store) withRole(ctx context.Context, sess auth.Session, read bool, fn func(pgx.Tx) error) error {
	if sess.TenantID == "" {
		return ErrForbidden
	}
	return db.WithTenant(ctx, s.pool, sess.TenantID, func(tx pgx.Tx) error {
		var allowed bool
		err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM memberships m WHERE m.tenant_id=$1 AND m.user_id=$2 AND (m.role='officer' OR ($3 AND m.role IN ('school_admin','veedor')) OR EXISTS (SELECT 1 FROM officer_positions p WHERE p.tenant_id=m.tenant_id AND p.roster_member_id=m.roster_member_id)))`, sess.TenantID, sess.UserID, read).Scan(&allowed)
		if err != nil {
			return err
		}
		if !allowed {
			return ErrForbidden
		}
		if err := auth.RequireMFA(sess); err != nil {
			return err
		}
		return fn(tx)
	})
}
func (s *Store) AuthorizeWrite(ctx context.Context, sess auth.Session) error {
	return s.asOfficer(ctx, sess, func(pgx.Tx) error { return nil })
}
func (s *Store) Create(ctx context.Context, sess auth.Session, name, start, end string, eventID *string) (Budget, error) {
	var result Budget
	err := s.asOfficer(ctx, sess, func(tx pgx.Tx) error {
		name = strings.TrimSpace(name)
		if err := validateBudget(name, start, end); err != nil {
			return err
		}
		targetEventID, err := resolveBudgetEvent(ctx, tx, sess.TenantID, name, start, end, eventID)
		if err != nil {
			return err
		}
		err = tx.QueryRow(ctx, `INSERT INTO event_budgets (tenant_id,event_id,name,starts_on,ends_on) VALUES ($1,$2,$3,$4,$5) RETURNING id::text,event_id::text,name,starts_on::text,ends_on::text,archived_at IS NOT NULL`, sess.TenantID, targetEventID, name, start, end).Scan(&result.ID, &result.EventID, &result.Name, &result.StartsOn, &result.EndsOn, &result.Archived)
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == "event_budgets_tenant_event_uidx" {
			return ErrEventBudgetExists
		}
		return err
	})
	return result, err
}

func resolveBudgetEvent(ctx context.Context, tx pgx.Tx, tenantID, name, start, end string, eventID *string) (string, error) {
	if eventID != nil {
		id := strings.TrimSpace(*eventID)
		if !validUUID(id) {
			return "", ErrNotFound
		}
		var schoolYearID string
		err := tx.QueryRow(ctx, `SELECT school_year_id::text FROM events WHERE tenant_id=$1 AND id=$2 FOR SHARE`, tenantID, id).Scan(&schoolYearID)
		if errors.Is(err, pgx.ErrNoRows) {
			return "", ErrNotFound
		}
		if err != nil {
			return "", err
		}
		if err := schoolyears.EnsureActive(ctx, tx, tenantID, schoolYearID); err != nil {
			if errors.Is(err, schoolyears.ErrClosed) {
				return "", ErrSchoolYearClosed
			}
			if errors.Is(err, schoolyears.ErrNotFound) {
				return "", ErrNotFound
			}
			return "", err
		}
		return id, nil
	}

	schoolYearID, err := ensureActiveSchoolYear(ctx, tx, tenantID, start[:4])
	if err != nil {
		return "", err
	}
	title := truncateRunes(name, 200)
	var createdID string
	err = tx.QueryRow(ctx, `
		INSERT INTO events (tenant_id, school_year_id, title, starts_on, ends_on, category, awards_points, status, schedule_enabled)
		VALUES ($1, $2, $3, $4::date, $5::date, 'institucional', false, 'draft', false)
		RETURNING id::text`,
		tenantID, schoolYearID, title, start, end,
	).Scan(&createdID)
	return createdID, err
}

func ensureActiveSchoolYear(ctx context.Context, tx pgx.Tx, tenantID, fallbackYear string) (string, error) {
	var id string
	err := tx.QueryRow(ctx, `SELECT id::text FROM school_years WHERE tenant_id=$1 AND status='active' FOR SHARE`, tenantID).Scan(&id)
	if err == nil {
		return id, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return "", err
	}
	candidates := []string{
		fallbackYear,
		fallbackYear + " (presupuestos)",
		fallbackYear + " (" + tenantID[:8] + ")",
		fallbackYear + "-" + fmt.Sprintf("%d", time.Now().UnixNano()),
	}
	for _, candidate := range candidates {
		var taken bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM school_years WHERE tenant_id=$1 AND lower(btrim(name))=lower(btrim($2)))`, tenantID, candidate).Scan(&taken); err != nil {
			return "", err
		}
		if taken {
			continue
		}
		err = tx.QueryRow(ctx, `INSERT INTO school_years (tenant_id, name, status) VALUES ($1, $2, 'active') RETURNING id::text`, tenantID, candidate).Scan(&id)
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			if pgErr.ConstraintName == "school_years_one_active_per_tenant_idx" {
				if err := tx.QueryRow(ctx, `SELECT id::text FROM school_years WHERE tenant_id=$1 AND status='active' FOR SHARE`, tenantID).Scan(&id); err == nil {
					return id, nil
				}
			}
			continue
		}
		return id, err
	}
	return "", errors.New("budgets: unable to provision active school year")
}

func truncateRunes(s string, max int) string {
	if utf8.RuneCountInString(s) <= max {
		return s
	}
	var count int
	for i := range s {
		if count == max {
			return strings.TrimSpace(s[:i])
		}
		count++
	}
	return s
}

var (
	ErrNotFound          = errors.New("budgets: not found")
	ErrArchived          = errors.New("budgets: archived")
	ErrHasEntries        = errors.New("budgets: has linked entries")
	ErrEventBudgetExists = errors.New("budgets: event already has budget")
	ErrSchoolYearClosed  = errors.New("budgets: school year closed")
	ErrQuantity          = errors.New("budgets: invalid quantity")
	ErrAmount            = errors.New("budgets: invalid amount")
	ErrDay               = errors.New("budgets: invalid day")
	ErrDescriptionLong   = errors.New("budgets: description too long")
	ErrKind              = errors.New("budgets: invalid kind")
)

type LineInput struct {
	Kind, Description                           string
	HeadingID, ContactID, ReferencePriceID, Day *string
	Quantity, UnitAmountCents                   *int64
}
type Line struct {
	ID string
	LineInput
}

func (s *Store) AddLine(ctx context.Context, sess auth.Session, budgetID string, in LineInput) (Line, error) {
	return s.saveLine(ctx, sess, budgetID, "", in)
}
func (s *Store) UpdateLine(ctx context.Context, sess auth.Session, budgetID, lineID string, in LineInput) (Line, error) {
	return s.saveLine(ctx, sess, budgetID, lineID, in)
}
func (s *Store) saveLine(ctx context.Context, sess auth.Session, budgetID, lineID string, in LineInput) (Line, error) {
	var out Line
	err := s.asOfficer(ctx, sess, func(tx pgx.Tx) error {
		if !validUUID(budgetID) {
			return ErrNotFound
		}
		var start, end string
		var archived bool
		err := tx.QueryRow(ctx, `SELECT starts_on::text,ends_on::text,archived_at IS NOT NULL FROM event_budgets WHERE tenant_id=$1 AND id=$2 FOR UPDATE`, sess.TenantID, budgetID).Scan(&start, &end, &archived)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if archived {
			return ErrArchived
		}
		if utf8.RuneCountInString(strings.TrimSpace(in.Description)) > 200 {
			return ErrDescriptionLong
		}
		switch in.Kind {
		case "cost", "ticket", "foodtruck", "sponsor", "due":
		default:
			return ErrKind
		}
		if in.Kind != "ticket" && (in.Quantity == nil || *in.Quantity <= 0) {
			return ErrQuantity
		}
		if in.Kind == "due" && (in.Quantity == nil || *in.Quantity != 1) {
			return ErrQuantity
		}
		if in.Kind == "ticket" && in.Quantity != nil && *in.Quantity < 0 {
			return ErrQuantity
		}
		if in.Day != nil {
			d, err := time.Parse("2006-01-02", *in.Day)
			if err != nil || d.Format("2006-01-02") < start || d.Format("2006-01-02") > end {
				return ErrDay
			}
		}
		for _, v := range []*string{in.HeadingID, in.ContactID, in.ReferencePriceID} {
			if v != nil && !validUUID(*v) {
				return ErrNotFound
			}
		}
		if in.Kind == "cost" && in.HeadingID == nil {
			return ErrNotFound
		}
		if in.HeadingID != nil {
			var exists bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM contact_headings WHERE tenant_id=$1 AND id=$2)`, sess.TenantID, *in.HeadingID).Scan(&exists); err != nil {
				return err
			}
			if !exists {
				return ErrNotFound
			}
		}
		if in.ContactID != nil {
			var exists bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM contacts WHERE tenant_id=$1 AND id=$2)`, sess.TenantID, *in.ContactID).Scan(&exists); err != nil {
				return err
			}
			if !exists {
				return ErrNotFound
			}
		}
		if in.ReferencePriceID != nil {
			if in.ContactID == nil {
				return ErrNotFound
			}
			var amount int64
			err := tx.QueryRow(ctx, `SELECT amount_cents FROM contact_reference_prices WHERE tenant_id=$1 AND contact_id=$2 AND id=$3`, sess.TenantID, *in.ContactID, *in.ReferencePriceID).Scan(&amount)
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
			if err != nil {
				return err
			}
			if in.UnitAmountCents == nil {
				in.UnitAmountCents = &amount
			}
		}
		if (in.UnitAmountCents == nil && in.Kind != "ticket") || (in.UnitAmountCents != nil && *in.UnitAmountCents <= 0) {
			return ErrAmount
		}
		if lineID == "" {
			err = tx.QueryRow(ctx, `INSERT INTO event_budget_lines (tenant_id,budget_id,heading_id,contact_id,kind,description,quantity,unit_amount_cents,day) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9) RETURNING id::text`, sess.TenantID, budgetID, in.HeadingID, in.ContactID, in.Kind, in.Description, in.Quantity, in.UnitAmountCents, in.Day).Scan(&out.ID)
		} else {
			if !validUUID(lineID) {
				return ErrNotFound
			}
			err = tx.QueryRow(ctx, `UPDATE event_budget_lines SET heading_id=$3,contact_id=$4,kind=$5,description=$6,quantity=$7,unit_amount_cents=$8,day=$9 WHERE tenant_id=$1 AND budget_id=$2 AND id=$10 RETURNING id::text`, sess.TenantID, budgetID, in.HeadingID, in.ContactID, in.Kind, in.Description, in.Quantity, in.UnitAmountCents, in.Day, lineID).Scan(&out.ID)
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
		}
		if err != nil {
			return err
		}
		if err := CheckTotals(ctx, tx, sess.TenantID, budgetID, start, end); err != nil {
			return err
		}
		out.LineInput = in
		return nil
	})
	return out, err
}

var uuidPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

func validUUID(s string) bool { return uuidPattern.MatchString(s) }

type Totals struct {
	Cost, Income, Result int64
	BreakEven            *int64
}
type DayTotals struct {
	Day    string
	Totals Totals
}
type HeadingComparison struct {
	HeadingID              string
	HeadingName            string
	BudgetedExpenseCents   int64
	ActualExpenseCents     int64
	ExpenseDifferenceCents int64
	BudgetedIncomeCents    int64
	ActualIncomeCents      int64
	IncomeDifferenceCents  int64
}
type Detail struct {
	Budget
	Lines     []Line
	Totals    Totals
	Days      []DayTotals
	ByHeading []HeadingComparison
}

type headingAccumulator struct {
	id, name                                                     string
	budgetedExpense, actualExpense, budgetedIncome, actualIncome big.Int
}

// errTotalsOverflow marks a budget whose totals do not fit in int64 cents.
var errTotalsOverflow = errors.New("budgets: totals overflow")

func (h *headingAccumulator) comparison() (HeadingComparison, error) {
	expDiff := new(big.Int).Sub(&h.budgetedExpense, &h.actualExpense)
	incDiff := new(big.Int).Sub(&h.actualIncome, &h.budgetedIncome)
	if !h.budgetedExpense.IsInt64() || !h.actualExpense.IsInt64() || !expDiff.IsInt64() ||
		!h.budgetedIncome.IsInt64() || !h.actualIncome.IsInt64() || !incDiff.IsInt64() {
		return HeadingComparison{}, fmt.Errorf("heading comparison: %w", errTotalsOverflow)
	}
	return HeadingComparison{
		HeadingID:              h.id,
		HeadingName:            h.name,
		BudgetedExpenseCents:   h.budgetedExpense.Int64(),
		ActualExpenseCents:     h.actualExpense.Int64(),
		ExpenseDifferenceCents: expDiff.Int64(),
		BudgetedIncomeCents:    h.budgetedIncome.Int64(),
		ActualIncomeCents:      h.actualIncome.Int64(),
		IncomeDifferenceCents:  incDiff.Int64(),
	}, nil
}

type accumulator struct{ cost, income, other, tickets big.Int }

func (a *accumulator) add(l Line) {
	if l.Quantity == nil {
		return
	}
	if l.Kind == "ticket" {
		a.tickets.Add(&a.tickets, big.NewInt(*l.Quantity))
	}
	if l.UnitAmountCents == nil {
		return
	}
	v := new(big.Int).Mul(big.NewInt(*l.Quantity), big.NewInt(*l.UnitAmountCents))
	if l.Kind == "cost" {
		a.cost.Add(&a.cost, v)
	} else {
		a.income.Add(&a.income, v)
		if l.Kind != "ticket" {
			a.other.Add(&a.other, v)
		}
	}
}
func (a *accumulator) totals() (Totals, error) {
	var out Totals
	delta := new(big.Int).Sub(&a.income, &a.cost)
	if !a.cost.IsInt64() || !a.income.IsInt64() || !delta.IsInt64() {
		return out, fmt.Errorf("totals: %w", errTotalsOverflow)
	}
	out.Cost = a.cost.Int64()
	out.Income = a.income.Int64()
	out.Result = delta.Int64()
	if a.tickets.Sign() > 0 {
		amount := new(big.Int).Sub(&a.cost, &a.other)
		if amount.Sign() < 0 {
			amount.SetInt64(0)
		}
		unit := new(big.Int).Mul(&a.tickets, big.NewInt(10000))
		amount.Add(amount, new(big.Int).Sub(unit, big.NewInt(1)))
		amount.Div(amount, unit)
		amount.Mul(amount, big.NewInt(10000))
		if !amount.IsInt64() {
			return out, fmt.Errorf("break-even price: %w", errTotalsOverflow)
		}
		v := amount.Int64()
		out.BreakEven = &v
	}
	return out, nil
}
func (s *Store) Get(ctx context.Context, sess auth.Session, id string) (Detail, error) {
	var out Detail
	err := s.asReader(ctx, sess, func(tx pgx.Tx) error {
		if !validUUID(id) {
			return ErrNotFound
		}
		err := tx.QueryRow(ctx, `SELECT id::text,event_id::text,name,starts_on::text,ends_on::text,archived_at IS NOT NULL FROM event_budgets WHERE tenant_id=$1 AND id=$2 FOR SHARE`, sess.TenantID, id).Scan(&out.ID, &out.EventID, &out.Name, &out.StartsOn, &out.EndsOn, &out.Archived)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		return loadDetail(ctx, tx, sess.TenantID, &out)
	})
	return out, err
}

// CheckTotals checks the same totals used by Get while the caller holds the budget lock (#145).
func CheckTotals(ctx context.Context, tx pgx.Tx, tenantID, budgetID, start, end string) error {
	check := Detail{Budget: Budget{ID: budgetID, StartsOn: start, EndsOn: end}}
	if err := loadDetail(ctx, tx, tenantID, &check); errors.Is(err, errTotalsOverflow) {
		return ErrAmount
	} else {
		return err
	}
}

// loadDetail fills the lines and totals of out, whose ID, StartsOn and EndsOn are already set.
// It returns an error wrapping errTotalsOverflow when a total does not fit in int64 cents.
func loadDetail(ctx context.Context, tx pgx.Tx, tenantID string, out *Detail) error {
	id := out.ID
	rows, err := tx.Query(ctx, `SELECT l.id::text,l.kind,l.description,l.heading_id::text,l.contact_id::text,l.quantity,l.unit_amount_cents,l.day::text,COALESCE(ch.name,'') FROM event_budget_lines l LEFT JOIN contact_headings ch ON ch.tenant_id=l.tenant_id AND ch.id=l.heading_id WHERE l.tenant_id=$1 AND l.budget_id=$2 ORDER BY l.created_at,l.id`, tenantID, id)
	if err != nil {
		return err
	}
	defer rows.Close()
	out.Lines = []Line{}
	var all accumulator
	byDay := map[string]*accumulator{}
	byHeading := map[string]*headingAccumulator{}
	headingOf := func(hid, hname string) *headingAccumulator {
		acc := byHeading[hid]
		if acc == nil {
			acc = &headingAccumulator{id: hid, name: hname}
			byHeading[hid] = acc
		} else if acc.name == "" && hname != "" {
			acc.name = hname
		}
		return acc
	}
	for rows.Next() {
		var l Line
		var headingName string
		if err := rows.Scan(&l.ID, &l.Kind, &l.Description, &l.HeadingID, &l.ContactID, &l.Quantity, &l.UnitAmountCents, &l.Day, &headingName); err != nil {
			return err
		}
		out.Lines = append(out.Lines, l)
		all.add(l)
		if l.Day != nil {
			if byDay[*l.Day] == nil {
				byDay[*l.Day] = &accumulator{}
			}
			byDay[*l.Day].add(l)
		}
		if l.HeadingID != nil {
			acc := headingOf(*l.HeadingID, headingName)
			if l.Quantity != nil && l.UnitAmountCents != nil {
				v := new(big.Int).Mul(big.NewInt(*l.Quantity), big.NewInt(*l.UnitAmountCents))
				if l.Kind == "cost" {
					acc.budgetedExpense.Add(&acc.budgetedExpense, v)
				} else {
					acc.budgetedIncome.Add(&acc.budgetedIncome, v)
				}
			}
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	actualRows, err := tx.Query(ctx, `SELECT fe.heading_id::text, ch.name,
			COALESCE(SUM(CASE
				WHEN fe.reverses_id IS NULL AND fe.direction = 'expense' THEN fe.amount_cents
				WHEN fe.reverses_id IS NOT NULL AND fe.direction = 'income' THEN -fe.amount_cents
				ELSE 0
			END), 0)::text,
			COALESCE(SUM(CASE
				WHEN fe.reverses_id IS NULL AND fe.direction = 'income' THEN fe.amount_cents
				WHEN fe.reverses_id IS NOT NULL AND fe.direction = 'expense' THEN -fe.amount_cents
				ELSE 0
			END), 0)::text
			FROM finance_entries fe
			JOIN contact_headings ch ON ch.tenant_id = fe.tenant_id AND ch.id = fe.heading_id
			WHERE fe.tenant_id = $1 AND fe.event_budget_id = $2 AND fe.heading_id IS NOT NULL
			GROUP BY fe.heading_id, ch.name`, tenantID, id)
	if err != nil {
		return err
	}
	defer actualRows.Close()
	for actualRows.Next() {
		var hid, hname, expStr, incStr string
		if err := actualRows.Scan(&hid, &hname, &expStr, &incStr); err != nil {
			return err
		}
		acc := headingOf(hid, hname)
		if v, ok := new(big.Int).SetString(expStr, 10); ok {
			acc.actualExpense.Add(&acc.actualExpense, v)
		} else {
			return errors.New("budgets: invalid actual expense sum")
		}
		if v, ok := new(big.Int).SetString(incStr, 10); ok {
			acc.actualIncome.Add(&acc.actualIncome, v)
		} else {
			return errors.New("budgets: invalid actual income sum")
		}
	}
	if err := actualRows.Err(); err != nil {
		return err
	}
	sorted := make([]*headingAccumulator, 0, len(byHeading))
	for _, acc := range byHeading {
		sorted = append(sorted, acc)
	}
	sort.Slice(sorted, func(i, j int) bool {
		li, lj := strings.ToLower(sorted[i].name), strings.ToLower(sorted[j].name)
		if li != lj {
			return li < lj
		}
		if sorted[i].name != sorted[j].name {
			return sorted[i].name < sorted[j].name
		}
		return sorted[i].id < sorted[j].id
	})
	out.ByHeading = make([]HeadingComparison, 0, len(sorted))
	for _, acc := range sorted {
		cmp, err := acc.comparison()
		if err != nil {
			return err
		}
		out.ByHeading = append(out.ByHeading, cmp)
	}
	out.Totals, err = all.totals()
	if err != nil {
		return err
	}
	a, _ := time.Parse("2006-01-02", out.StartsOn)
	b, _ := time.Parse("2006-01-02", out.EndsOn)
	out.Days = []DayTotals{}
	for d := a; !d.After(b); d = d.AddDate(0, 0, 1) {
		day := d.Format("2006-01-02")
		v := byDay[day]
		if v == nil {
			v = &accumulator{}
		}
		totals, err := v.totals()
		if err != nil {
			return err
		}
		out.Days = append(out.Days, DayTotals{Day: day, Totals: totals})
	}
	return nil
}

func (s *Store) Delete(ctx context.Context, sess auth.Session, id string) error {
	return s.asOfficer(ctx, sess, func(tx pgx.Tx) error {
		if !validUUID(id) {
			return ErrNotFound
		}
		var exists int
		// FOR UPDATE serializes with finance.Store.Create (FOR SHARE) on event_budgets.
		err := tx.QueryRow(ctx, `SELECT 1 FROM event_budgets WHERE tenant_id=$1 AND id=$2 FOR UPDATE`, sess.TenantID, id).Scan(&exists)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		var hasEntries bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM finance_entries WHERE tenant_id=$1 AND event_budget_id=$2)`, sess.TenantID, id).Scan(&hasEntries); err != nil {
			return err
		}
		if hasEntries {
			return ErrHasEntries
		}
		tag, err := tx.Exec(ctx, `DELETE FROM event_budgets WHERE tenant_id=$1 AND id=$2`, sess.TenantID, id)
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && (pgErr.Code == "23001" || pgErr.Code == "23503") {
			return ErrHasEntries
		}
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		return nil
	})
}
func (s *Store) Archive(ctx context.Context, sess auth.Session, id string) (Budget, error) {
	var b Budget
	err := s.asOfficer(ctx, sess, func(tx pgx.Tx) error {
		if !validUUID(id) {
			return ErrNotFound
		}
		err := tx.QueryRow(ctx, `UPDATE event_budgets SET archived_at=coalesce(archived_at,now()) WHERE tenant_id=$1 AND id=$2 RETURNING id::text,event_id::text,name,starts_on::text,ends_on::text,archived_at IS NOT NULL`, sess.TenantID, id).Scan(&b.ID, &b.EventID, &b.Name, &b.StartsOn, &b.EndsOn, &b.Archived)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		return err
	})
	return b, err
}

func (s *Store) List(ctx context.Context, sess auth.Session) ([]Budget, error) {
	out := []Budget{}
	err := s.asReader(ctx, sess, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT id::text,event_id::text,name,starts_on::text,ends_on::text,archived_at IS NOT NULL FROM event_budgets WHERE tenant_id=$1 ORDER BY starts_on DESC,id`, sess.TenantID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var b Budget
			if err := rows.Scan(&b.ID, &b.EventID, &b.Name, &b.StartsOn, &b.EndsOn, &b.Archived); err != nil {
				return err
			}
			out = append(out, b)
		}
		return rows.Err()
	})
	return out, err
}

func validateBudget(name, start, end string) error {
	if name == "" {
		return ErrNameRequired
	}
	if utf8.RuneCountInString(name) > 120 {
		return ErrNameTooLong
	}
	a, e1 := time.Parse("2006-01-02", start)
	b, e2 := time.Parse("2006-01-02", end)
	if e1 != nil || e2 != nil || b.Before(a) || b.Sub(a) > 30*24*time.Hour {
		return ErrInvalidRange
	}
	return nil
}
func (s *Store) Update(ctx context.Context, sess auth.Session, id, name, start, end string) (Budget, error) {
	var out Budget
	err := s.asOfficer(ctx, sess, func(tx pgx.Tx) error {
		if !validUUID(id) {
			return ErrNotFound
		}
		var archived bool
		err := tx.QueryRow(ctx, `SELECT archived_at IS NOT NULL FROM event_budgets WHERE tenant_id=$1 AND id=$2 FOR UPDATE`, sess.TenantID, id).Scan(&archived)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if archived {
			return ErrArchived
		}
		name = strings.TrimSpace(name)
		if err := validateBudget(name, start, end); err != nil {
			return err
		}
		var outside bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM event_budget_lines WHERE tenant_id=$1 AND budget_id=$2 AND (day<$3::date OR day>$4::date))`, sess.TenantID, id, start, end).Scan(&outside); err != nil {
			return err
		}
		if outside {
			return ErrDay
		}
		return tx.QueryRow(ctx, `UPDATE event_budgets SET name=$3,starts_on=$4,ends_on=$5 WHERE tenant_id=$1 AND id=$2 RETURNING id::text,event_id::text,name,starts_on::text,ends_on::text,archived_at IS NOT NULL`, sess.TenantID, id, name, start, end).Scan(&out.ID, &out.EventID, &out.Name, &out.StartsOn, &out.EndsOn, &out.Archived)
	})
	return out, err
}

func (s *Store) DeleteLine(ctx context.Context, sess auth.Session, id, lineID string) error {
	return s.asOfficer(ctx, sess, func(tx pgx.Tx) error {
		if !validUUID(id) || !validUUID(lineID) {
			return ErrNotFound
		}
		var archived bool
		err := tx.QueryRow(ctx, `SELECT archived_at IS NOT NULL FROM event_budgets WHERE tenant_id=$1 AND id=$2 FOR UPDATE`, sess.TenantID, id).Scan(&archived)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if archived {
			return ErrArchived
		}
		tag, err := tx.Exec(ctx, `DELETE FROM event_budget_lines WHERE tenant_id=$1 AND budget_id=$2 AND id=$3`, sess.TenantID, id, lineID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		return nil
	})
}
