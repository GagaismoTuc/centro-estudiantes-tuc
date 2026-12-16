// Package ranking manages Courses, Ranking stages, Disciplines, immutable Point entries and leaderboards (#189).
package ranking

import (
	"context"
	"errors"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/GagaismoTuc/centro-estudiantes-tuc/api/internal/auth"
	"github.com/GagaismoTuc/centro-estudiantes-tuc/api/internal/db"
	"github.com/GagaismoTuc/centro-estudiantes-tuc/api/internal/portal"
	"github.com/GagaismoTuc/centro-estudiantes-tuc/api/internal/portal/schoolyears"
)

const (
	MaxCourseNameLen  = 80
	MaxColorLen       = 32
	MaxBadgeLen       = 32
	MaxStageNameLen   = 120
	MaxDescriptionLen = 500
	MaxReasonLen      = 200
	MaxDetailLen      = 1000
	MaxAbsPoints      = 1_000_000
)

var (
	ErrForbidden             = errors.New("ranking: forbidden")
	ErrNotFound              = errors.New("ranking: not found")
	ErrNoActiveSchoolYear    = errors.New("ranking: no active school year")
	ErrSchoolYearClosed      = errors.New("ranking: school year closed")
	ErrInvalidName           = errors.New("ranking: invalid name")
	ErrInvalidColor          = errors.New("ranking: invalid color")
	ErrInvalidBadge          = errors.New("ranking: invalid badge")
	ErrCourseExists          = errors.New("ranking: course already exists")
	ErrCourseArchived        = errors.New("ranking: course archived")
	ErrCourseAlreadyArchived = errors.New("ranking: course already archived")
	ErrCourseNotArchived     = errors.New("ranking: course not archived")
	ErrStageExists           = errors.New("ranking: stage already exists")
	ErrInvalidSortOrder      = errors.New("ranking: invalid sort order")
	ErrInvalidStageOrder     = errors.New("ranking: invalid stage order")
	ErrInvalidRankingLink    = errors.New("ranking: invalid link")
	ErrDisciplineExists      = errors.New("ranking: discipline already exists")
	ErrInvalidDescription    = errors.New("ranking: invalid description")
	ErrInvalidPoints         = errors.New("ranking: invalid points")
	ErrInvalidDate           = errors.New("ranking: invalid date")
	ErrFutureDate            = errors.New("ranking: future date")
	ErrReasonRequired        = errors.New("ranking: reason required")
	ErrReasonTooLong         = errors.New("ranking: reason too long")
	ErrInvalidDetail         = errors.New("ranking: invalid detail")
	ErrAlreadyReversed       = errors.New("ranking: already reversed")
	ErrCannotReverseReversal = errors.New("ranking: cannot reverse a reversal")
)

var (
	uuidPattern   = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)
	argentinaZone = time.FixedZone("Argentina", -3*60*60)
)

type Course struct {
	ID           string
	SchoolYearID string
	Name         string
	Color        *string
	Badge        *string
	ArchivedAt   *time.Time
	CreatedAt    time.Time
}

type CoursesResult struct {
	SchoolYearID *string
	Courses      []Course
	CanManage    bool
}

type CreateCourseInput struct {
	SchoolYearID *string
	Name         string
	Color        *string
	Badge        *string
}

type UpdateCourseInput struct {
	Name     *string
	Color    *string
	HasColor bool
	Badge    *string
	HasBadge bool
}

type Discipline struct {
	ID          string
	StageID     string
	Name        string
	Description *string
	CreatedAt   time.Time
}

type Stage struct {
	ID           string
	SchoolYearID string
	Name         string
	SortOrder    int
	EventID      *string
	Disciplines  []Discipline
	CreatedAt    time.Time
}

type StagesResult struct {
	SchoolYearID *string
	Stages       []Stage
	CanManage    bool
}

type CreateStageInput struct {
	SchoolYearID *string
	Name         string
	SortOrder    *int
	EventID      *string
}

type UpdateStageInput struct {
	Name       *string
	SortOrder  *int
	EventID    *string
	HasEventID bool
}

type PointEntry struct {
	ID                string
	SchoolYearID      string
	StageID           string
	StageName         string
	DisciplineID      *string
	DisciplineName    *string
	CourseID          string
	CourseName        string
	Points            int
	OccurredOn        string
	Reason            string
	Detail            *string
	RecordedBy        string
	RecordedByName    string
	ReversesEntryID   *string
	ReversedByEntryID *string
	CreatedAt         time.Time
}

type PointEntriesFilter struct {
	SchoolYearID *string
	CourseID     *string
	StageID      *string
}

type PointEntriesResult struct {
	SchoolYearID *string
	Entries      []PointEntry
	CanManage    bool
}

type CreatePointEntryInput struct {
	SchoolYearID *string
	StageID      string
	DisciplineID *string
	CourseID     string
	Points       int
	OccurredOn   string
	Reason       string
	Detail       *string
}

type ReversePointEntryInput struct {
	Reason string
	Detail *string
}

type CourseStanding struct {
	Rank        int
	Course      Course
	TotalPoints int
	IsChampion  bool
}

type LeaderboardResult struct {
	SchoolYearID     *string
	Standings        []CourseStanding
	Stages           []Stage
	CanManage        bool
	CanManageCourses bool
}

// Public DTOs (ADR 0008): separate types from authenticated audit types so recorder identity is never serialized publicly.

type PublicDiscipline struct {
	ID          string
	Name        string
	Description *string
}

type PublicStage struct {
	ID          string
	Name        string
	SortOrder   int
	EventID     *string
	Disciplines []PublicDiscipline
}

type PublicCourseSummary struct {
	ID       string
	Name     string
	Color    *string
	Badge    *string
	Archived bool
}

type PublicCourseStanding struct {
	Rank        int
	Course      PublicCourseSummary
	TotalPoints int
	IsChampion  bool
}

type PublicRankingResult struct {
	SchoolYearID *string
	Standings    []PublicCourseStanding
	Stages       []PublicStage
}

type PublicPointEntry struct {
	ID                string
	OccurredOn        string
	Points            int
	Reason            string
	Detail            *string
	ReversesEntryID   *string
	ReversedByEntryID *string
	CreatedAt         time.Time
}

type PublicDisciplineBreakdown struct {
	Discipline     PublicDiscipline
	SubtotalPoints int
	Entries        []PublicPointEntry
}

type PublicStageBreakdown struct {
	Stage          PublicStage
	SubtotalPoints int
	StageEntries   []PublicPointEntry
	Disciplines    []PublicDisciplineBreakdown
}

type PublicCourseBreakdown struct {
	SchoolYearID *string
	Course       PublicCourseSummary
	Rank         *int
	TotalPoints  int
	IsChampion   bool
	Stages       []PublicStageBreakdown
}

type ScoredItem struct {
	ID          string
	Name        string
	TotalPoints int
}

// ComputeCompetitionRanks assigns standard competition ranks (1, 1, 3) preserving ties and negative scores.
func ComputeCompetitionRanks(items []ScoredItem) []int {
	ranks := make([]int, len(items))
	for i := range items {
		if i > 0 && items[i].TotalPoints == items[i-1].TotalPoints {
			ranks[i] = ranks[i-1]
		} else {
			ranks[i] = i + 1
		}
	}
	return ranks
}

type Store struct {
	pool     *pgxpool.Pool
	now      func() time.Time
	officers *auth.OfficerChecker
}

func NewStore(pool *pgxpool.Pool, now func() time.Time) *Store {
	if now == nil {
		panic("ranking: clock required")
	}
	return &Store{pool: pool, now: now, officers: auth.NewOfficerChecker(nil)}
}

func (s *Store) SetPublisher(publish auth.ElectionPublisher) {
	s.officers = auth.NewOfficerChecker(publish)
}

func mapSchoolYearErr(err error) error {
	switch {
	case errors.Is(err, schoolyears.ErrNotFound):
		return ErrNotFound
	case errors.Is(err, schoolyears.ErrClosed):
		return ErrSchoolYearClosed
	default:
		return err
	}
}

func normalizeRequiredText(raw string, maxRunes int, emptyErr, longErr error) (string, error) {
	trimmed := strings.TrimSpace(raw)
	n := utf8.RuneCountInString(trimmed)
	if n == 0 {
		return "", emptyErr
	}
	if n > maxRunes {
		return "", longErr
	}
	return trimmed, nil
}

func normalizeOptionalText(in *string, maxRunes int, tooLong error) (*string, error) {
	if in == nil {
		return nil, nil
	}
	trimmed := strings.TrimSpace(*in)
	if trimmed == "" {
		return nil, nil
	}
	if utf8.RuneCountInString(trimmed) > maxRunes {
		return nil, tooLong
	}
	return &trimmed, nil
}

func (s *Store) todayArgentina() string {
	return s.now().In(argentinaZone).Format("2006-01-02")
}

func (s *Store) parseOccurredOn(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if len(trimmed) != 10 {
		return "", ErrInvalidDate
	}
	t, err := time.Parse("2006-01-02", trimmed)
	if err != nil || t.Format("2006-01-02") != trimmed {
		return "", ErrInvalidDate
	}
	if trimmed > s.todayArgentina() {
		return "", ErrFutureDate
	}
	return trimmed, nil
}

func (s *Store) withReader(ctx context.Context, sess auth.Session, fn func(pgx.Tx, bool, bool) error) error {
	if sess.TenantID == "" || sess.UserID == "" {
		return ErrForbidden
	}
	return db.WithTenant(ctx, s.pool, sess.TenantID, func(tx pgx.Tx) error {
		isOfficer, err := s.officers.IsOfficer(ctx, tx, sess.TenantID, sess.UserID)
		if err != nil {
			return err
		}
		var isAdmin, isVeedor bool
		if err := tx.QueryRow(ctx, `
			SELECT EXISTS (SELECT 1 FROM memberships WHERE tenant_id = $1 AND user_id = $2 AND role = 'school_admin'),
			       EXISTS (SELECT 1 FROM memberships WHERE tenant_id = $1 AND user_id = $2 AND role = 'veedor')`,
			sess.TenantID, sess.UserID,
		).Scan(&isAdmin, &isVeedor); err != nil {
			return err
		}
		if !isOfficer && !isAdmin && !isVeedor {
			return ErrForbidden
		}
		if err := auth.RequireMFA(sess); err != nil {
			return err
		}
		canManageStudentLife := isOfficer
		canManageCourses := isOfficer || isAdmin
		if !isOfficer && isAdmin {
			hasOfficers, err := auth.HasOfficers(ctx, tx, sess.TenantID)
			if err != nil {
				return err
			}
			canManageStudentLife = !hasOfficers
		}
		return fn(tx, canManageStudentLife, canManageCourses)
	})
}

func (s *Store) asCourseManager(ctx context.Context, sess auth.Session, fn func(pgx.Tx) error) error {
	if sess.TenantID == "" || sess.UserID == "" {
		return ErrForbidden
	}
	return db.WithTenant(ctx, s.pool, sess.TenantID, func(tx pgx.Tx) error {
		if err := s.officers.RequireCoursesManager(ctx, tx, sess); err != nil {
			if errors.Is(err, auth.ErrForbidden) {
				return ErrForbidden
			}
			return err
		}
		return fn(tx)
	})
}

func (s *Store) asRankingManager(ctx context.Context, sess auth.Session, fn func(pgx.Tx) error) error {
	if sess.TenantID == "" || sess.UserID == "" {
		return ErrForbidden
	}
	return db.WithTenant(ctx, s.pool, sess.TenantID, func(tx pgx.Tx) error {
		if err := s.officers.RequireStudentLifeManager(ctx, tx, sess); err != nil {
			if errors.Is(err, auth.ErrForbidden) {
				return ErrForbidden
			}
			return err
		}
		return fn(tx)
	})
}

func (s *Store) AuthorizeCoursesWrite(ctx context.Context, sess auth.Session) error {
	return s.asCourseManager(ctx, sess, func(pgx.Tx) error { return nil })
}

func (s *Store) AuthorizeRankingWrite(ctx context.Context, sess auth.Session) error {
	return s.asRankingManager(ctx, sess, func(pgx.Tx) error { return nil })
}

func resolveReadSchoolYear(ctx context.Context, tx pgx.Tx, tenantID string, requested *string) (*string, []string, error) {
	if requested != nil {
		id := strings.TrimSpace(*requested)
		if !uuidPattern.MatchString(id) {
			return nil, nil, ErrNotFound
		}
		var champions []string
		err := tx.QueryRow(ctx,
			`SELECT champion_course_ids FROM school_years WHERE tenant_id = $1 AND id = $2`,
			tenantID, id,
		).Scan(&champions)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil, ErrNotFound
		}
		if err != nil {
			return nil, nil, err
		}
		return &id, champions, nil
	}
	var id string
	var champions []string
	err := tx.QueryRow(ctx, `
		SELECT id::text, champion_course_ids
		FROM school_years
		WHERE tenant_id = $1
		ORDER BY (status = 'active') DESC, created_at DESC, id DESC
		LIMIT 1`, tenantID).Scan(&id, &champions)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}
	return &id, champions, nil
}

func resolveActiveWriteSchoolYear(ctx context.Context, tx pgx.Tx, tenantID string, requested *string) (string, error) {
	if requested != nil {
		id := strings.TrimSpace(*requested)
		if err := schoolyears.EnsureActive(ctx, tx, tenantID, id); err != nil {
			return "", mapSchoolYearErr(err)
		}
		return id, nil
	}
	var id string
	err := tx.QueryRow(ctx,
		`SELECT id::text FROM school_years WHERE tenant_id = $1 AND status = 'active' FOR SHARE`,
		tenantID,
	).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrNoActiveSchoolYear
	}
	if err != nil {
		return "", err
	}
	return id, nil
}

func scanCourse(row pgx.Row) (Course, error) {
	var c Course
	err := row.Scan(&c.ID, &c.SchoolYearID, &c.Name, &c.Color, &c.Badge, &c.ArchivedAt, &c.CreatedAt)
	return c, err
}

func (s *Store) ListCourses(ctx context.Context, sess auth.Session, schoolYearID *string, includeArchived bool) (CoursesResult, error) {
	out := CoursesResult{Courses: []Course{}}
	err := s.withReader(ctx, sess, func(tx pgx.Tx, _ bool, canManageCourses bool) error {
		out.CanManage = canManageCourses
		syID, _, err := resolveReadSchoolYear(ctx, tx, sess.TenantID, schoolYearID)
		if err != nil || syID == nil {
			out.SchoolYearID = syID
			return err
		}
		out.SchoolYearID = syID
		rows, err := tx.Query(ctx, `
			SELECT id::text, school_year_id::text, name, color, badge, archived_at, created_at
			FROM courses
			WHERE tenant_id = $1
			  AND school_year_id = $2
			  AND ($3 OR archived_at IS NULL)
			ORDER BY created_at ASC, id ASC`,
			sess.TenantID, *syID, includeArchived)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			c, err := scanCourse(rows)
			if err != nil {
				return err
			}
			out.Courses = append(out.Courses, c)
		}
		return rows.Err()
	})
	return out, err
}

func (s *Store) CreateCourse(ctx context.Context, sess auth.Session, in CreateCourseInput) (Course, error) {
	var out Course
	err := s.asCourseManager(ctx, sess, func(tx pgx.Tx) error {
		syID, err := resolveActiveWriteSchoolYear(ctx, tx, sess.TenantID, in.SchoolYearID)
		if err != nil {
			return err
		}
		name, err := normalizeRequiredText(in.Name, MaxCourseNameLen, ErrInvalidName, ErrInvalidName)
		if err != nil {
			return err
		}
		color, err := normalizeOptionalText(in.Color, MaxColorLen, ErrInvalidColor)
		if err != nil {
			return err
		}
		badge, err := normalizeOptionalText(in.Badge, MaxBadgeLen, ErrInvalidBadge)
		if err != nil {
			return err
		}
		now := s.now().UTC().Truncate(time.Microsecond)
		c, err := scanCourse(tx.QueryRow(ctx, `
			INSERT INTO courses (tenant_id, school_year_id, name, color, badge, created_at)
			VALUES ($1, $2, $3, $4, $5, $6)
			RETURNING id::text, school_year_id::text, name, color, badge, archived_at, created_at`,
			sess.TenantID, syID, name, color, badge, now))
		if err != nil {
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == "courses_tenant_year_name_ci_idx" {
				return ErrCourseExists
			}
			return err
		}
		out = c
		return nil
	})
	return out, err
}

func (s *Store) UpdateCourse(ctx context.Context, sess auth.Session, id string, in UpdateCourseInput) (Course, error) {
	var out Course
	err := s.asCourseManager(ctx, sess, func(tx pgx.Tx) error {
		if !uuidPattern.MatchString(id) {
			return ErrNotFound
		}
		cur, err := scanCourse(tx.QueryRow(ctx, `
			SELECT id::text, school_year_id::text, name, color, badge, archived_at, created_at
			FROM courses
			WHERE tenant_id = $1 AND id = $2
			FOR UPDATE`, sess.TenantID, id))
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if err := mapSchoolYearErr(schoolyears.EnsureActive(ctx, tx, sess.TenantID, cur.SchoolYearID)); err != nil {
			return err
		}
		name := cur.Name
		if in.Name != nil {
			name, err = normalizeRequiredText(*in.Name, MaxCourseNameLen, ErrInvalidName, ErrInvalidName)
			if err != nil {
				return err
			}
		}
		color := cur.Color
		if in.HasColor {
			color, err = normalizeOptionalText(in.Color, MaxColorLen, ErrInvalidColor)
			if err != nil {
				return err
			}
		}
		badge := cur.Badge
		if in.HasBadge {
			badge, err = normalizeOptionalText(in.Badge, MaxBadgeLen, ErrInvalidBadge)
			if err != nil {
				return err
			}
		}
		updated, err := scanCourse(tx.QueryRow(ctx, `
			UPDATE courses
			SET name = $3, color = $4, badge = $5
			WHERE tenant_id = $1 AND id = $2
			RETURNING id::text, school_year_id::text, name, color, badge, archived_at, created_at`,
			sess.TenantID, id, name, color, badge))
		if err != nil {
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == "courses_tenant_year_name_ci_idx" {
				return ErrCourseExists
			}
			return err
		}
		out = updated
		return nil
	})
	return out, err
}

func (s *Store) ArchiveCourse(ctx context.Context, sess auth.Session, id string) (Course, error) {
	return s.setCourseArchiveState(ctx, sess, id, true)
}

func (s *Store) UnarchiveCourse(ctx context.Context, sess auth.Session, id string) (Course, error) {
	return s.setCourseArchiveState(ctx, sess, id, false)
}

func (s *Store) setCourseArchiveState(ctx context.Context, sess auth.Session, id string, archive bool) (Course, error) {
	var out Course
	err := s.asCourseManager(ctx, sess, func(tx pgx.Tx) error {
		if !uuidPattern.MatchString(id) {
			return ErrNotFound
		}
		cur, err := scanCourse(tx.QueryRow(ctx, `
			SELECT id::text, school_year_id::text, name, color, badge, archived_at, created_at
			FROM courses
			WHERE tenant_id = $1 AND id = $2
			FOR UPDATE`, sess.TenantID, id))
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if err := mapSchoolYearErr(schoolyears.EnsureActive(ctx, tx, sess.TenantID, cur.SchoolYearID)); err != nil {
			return err
		}
		if archive && cur.ArchivedAt != nil {
			return ErrCourseAlreadyArchived
		}
		if !archive && cur.ArchivedAt == nil {
			return ErrCourseNotArchived
		}
		var nextArchived *time.Time
		if archive {
			now := s.now().UTC().Truncate(time.Microsecond)
			nextArchived = &now
		}
		updated, err := scanCourse(tx.QueryRow(ctx, `
			UPDATE courses
			SET archived_at = $3
			WHERE tenant_id = $1 AND id = $2
			RETURNING id::text, school_year_id::text, name, color, badge, archived_at, created_at`,
			sess.TenantID, id, nextArchived))
		if err != nil {
			return err
		}
		out = updated
		return nil
	})
	return out, err
}

func loadStages(ctx context.Context, tx pgx.Tx, tenantID, schoolYearID string) ([]Stage, error) {
	rows, err := tx.Query(ctx, `
		SELECT id::text, school_year_id::text, name, sort_order, event_id::text, created_at
		FROM ranking_stages
		WHERE tenant_id = $1 AND school_year_id = $2
		ORDER BY sort_order ASC, created_at ASC, id ASC`,
		tenantID, schoolYearID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	stages := []Stage{}
	idxByID := make(map[string]int)
	for rows.Next() {
		var st Stage
		st.Disciplines = []Discipline{}
		if err := rows.Scan(&st.ID, &st.SchoolYearID, &st.Name, &st.SortOrder, &st.EventID, &st.CreatedAt); err != nil {
			return nil, err
		}
		idxByID[st.ID] = len(stages)
		stages = append(stages, st)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(stages) == 0 {
		return stages, nil
	}
	dRows, err := tx.Query(ctx, `
		SELECT d.id::text, d.stage_id::text, d.name, d.description, d.created_at
		FROM ranking_disciplines d
		JOIN ranking_stages s ON s.tenant_id = d.tenant_id AND s.id = d.stage_id
		WHERE d.tenant_id = $1 AND s.school_year_id = $2
		ORDER BY d.created_at ASC, d.id ASC`,
		tenantID, schoolYearID)
	if err != nil {
		return nil, err
	}
	defer dRows.Close()
	for dRows.Next() {
		var d Discipline
		if err := dRows.Scan(&d.ID, &d.StageID, &d.Name, &d.Description, &d.CreatedAt); err != nil {
			return nil, err
		}
		if idx, ok := idxByID[d.StageID]; ok {
			stages[idx].Disciplines = append(stages[idx].Disciplines, d)
		}
	}
	return stages, dRows.Err()
}

func loadStageByID(ctx context.Context, tx pgx.Tx, tenantID, stageID string) (Stage, error) {
	var st Stage
	st.Disciplines = []Discipline{}
	err := tx.QueryRow(ctx, `
		SELECT id::text, school_year_id::text, name, sort_order, event_id::text, created_at
		FROM ranking_stages
		WHERE tenant_id = $1 AND id = $2`,
		tenantID, stageID).Scan(&st.ID, &st.SchoolYearID, &st.Name, &st.SortOrder, &st.EventID, &st.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Stage{}, ErrNotFound
	}
	if err != nil {
		return Stage{}, err
	}
	dRows, err := tx.Query(ctx, `
		SELECT id::text, stage_id::text, name, description, created_at
		FROM ranking_disciplines
		WHERE tenant_id = $1 AND stage_id = $2
		ORDER BY created_at ASC, id ASC`, tenantID, stageID)
	if err != nil {
		return Stage{}, err
	}
	defer dRows.Close()
	for dRows.Next() {
		var d Discipline
		if err := dRows.Scan(&d.ID, &d.StageID, &d.Name, &d.Description, &d.CreatedAt); err != nil {
			return Stage{}, err
		}
		st.Disciplines = append(st.Disciplines, d)
	}
	return st, dRows.Err()
}

func validateStageEventLink(ctx context.Context, tx pgx.Tx, tenantID, schoolYearID string, eventID *string) (*string, error) {
	if eventID == nil {
		return nil, nil
	}
	trimmed := strings.TrimSpace(*eventID)
	if trimmed == "" {
		return nil, nil
	}
	if !uuidPattern.MatchString(trimmed) {
		return nil, ErrNotFound
	}
	var evYear string
	err := tx.QueryRow(ctx,
		`SELECT school_year_id::text FROM events WHERE tenant_id = $1 AND id = $2`,
		tenantID, trimmed).Scan(&evYear)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if evYear != schoolYearID {
		return nil, ErrInvalidRankingLink
	}
	return &trimmed, nil
}

func (s *Store) ListStages(ctx context.Context, sess auth.Session, schoolYearID *string) (StagesResult, error) {
	out := StagesResult{Stages: []Stage{}}
	err := s.withReader(ctx, sess, func(tx pgx.Tx, canManageStudentLife bool, _ bool) error {
		out.CanManage = canManageStudentLife
		syID, _, err := resolveReadSchoolYear(ctx, tx, sess.TenantID, schoolYearID)
		if err != nil || syID == nil {
			out.SchoolYearID = syID
			return err
		}
		out.SchoolYearID = syID
		stages, err := loadStages(ctx, tx, sess.TenantID, *syID)
		if err != nil {
			return err
		}
		out.Stages = stages
		return nil
	})
	return out, err
}

func (s *Store) CreateStage(ctx context.Context, sess auth.Session, in CreateStageInput) (Stage, error) {
	var out Stage
	err := s.asRankingManager(ctx, sess, func(tx pgx.Tx) error {
		syID, err := resolveActiveWriteSchoolYear(ctx, tx, sess.TenantID, in.SchoolYearID)
		if err != nil {
			return err
		}
		name, err := normalizeRequiredText(in.Name, MaxStageNameLen, ErrInvalidName, ErrInvalidName)
		if err != nil {
			return err
		}
		var sortOrder int
		if in.SortOrder != nil {
			if *in.SortOrder < 0 {
				return ErrInvalidSortOrder
			}
			sortOrder = *in.SortOrder
		} else {
			if err := tx.QueryRow(ctx,
				`SELECT COALESCE(MAX(sort_order), -1) + 1 FROM ranking_stages WHERE tenant_id = $1 AND school_year_id = $2`,
				sess.TenantID, syID).Scan(&sortOrder); err != nil {
				return err
			}
		}
		eventID, err := validateStageEventLink(ctx, tx, sess.TenantID, syID, in.EventID)
		if err != nil {
			return err
		}
		now := s.now().UTC().Truncate(time.Microsecond)
		var id string
		err = tx.QueryRow(ctx, `
			INSERT INTO ranking_stages (tenant_id, school_year_id, name, sort_order, event_id, created_at)
			VALUES ($1, $2, $3, $4, $5, $6)
			RETURNING id::text`,
			sess.TenantID, syID, name, sortOrder, eventID, now).Scan(&id)
		if err != nil {
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == "ranking_stages_tenant_year_name_ci_idx" {
				return ErrStageExists
			}
			return err
		}
		out, err = loadStageByID(ctx, tx, sess.TenantID, id)
		return err
	})
	return out, err
}

func (s *Store) UpdateStage(ctx context.Context, sess auth.Session, id string, in UpdateStageInput) (Stage, error) {
	var out Stage
	err := s.asRankingManager(ctx, sess, func(tx pgx.Tx) error {
		if !uuidPattern.MatchString(id) {
			return ErrNotFound
		}
		var syID, name string
		var sortOrder int
		var eventID *string
		err := tx.QueryRow(ctx, `
			SELECT school_year_id::text, name, sort_order, event_id::text
			FROM ranking_stages
			WHERE tenant_id = $1 AND id = $2
			FOR UPDATE`, sess.TenantID, id).Scan(&syID, &name, &sortOrder, &eventID)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if err := mapSchoolYearErr(schoolyears.EnsureActive(ctx, tx, sess.TenantID, syID)); err != nil {
			return err
		}
		if in.Name != nil {
			name, err = normalizeRequiredText(*in.Name, MaxStageNameLen, ErrInvalidName, ErrInvalidName)
			if err != nil {
				return err
			}
		}
		if in.SortOrder != nil {
			if *in.SortOrder < 0 {
				return ErrInvalidSortOrder
			}
			sortOrder = *in.SortOrder
		}
		if in.HasEventID {
			eventID, err = validateStageEventLink(ctx, tx, sess.TenantID, syID, in.EventID)
			if err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `
			UPDATE ranking_stages
			SET name = $3, sort_order = $4, event_id = $5
			WHERE tenant_id = $1 AND id = $2`,
			sess.TenantID, id, name, sortOrder, eventID); err != nil {
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == "ranking_stages_tenant_year_name_ci_idx" {
				return ErrStageExists
			}
			return err
		}
		out, err = loadStageByID(ctx, tx, sess.TenantID, id)
		return err
	})
	return out, err
}

func (s *Store) ReorderStages(ctx context.Context, sess auth.Session, schoolYearID *string, stageIDs []string) (StagesResult, error) {
	out := StagesResult{Stages: []Stage{}}
	err := s.asRankingManager(ctx, sess, func(tx pgx.Tx) error {
		syID, err := resolveActiveWriteSchoolYear(ctx, tx, sess.TenantID, schoolYearID)
		if err != nil {
			return err
		}
		out.SchoolYearID = &syID
		out.CanManage = true
		rows, err := tx.Query(ctx, `
			SELECT id::text FROM ranking_stages
			WHERE tenant_id = $1 AND school_year_id = $2
			FOR UPDATE`, sess.TenantID, syID)
		if err != nil {
			return err
		}
		existing := make(map[string]bool)
		for rows.Next() {
			var sid string
			if err := rows.Scan(&sid); err != nil {
				rows.Close()
				return err
			}
			existing[sid] = false
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		if len(stageIDs) != len(existing) {
			return ErrInvalidStageOrder
		}
		for _, sid := range stageIDs {
			seen, ok := existing[sid]
			if !ok || seen {
				return ErrInvalidStageOrder
			}
			existing[sid] = true
		}
		for i, sid := range stageIDs {
			if _, err := tx.Exec(ctx,
				`UPDATE ranking_stages SET sort_order = $3 WHERE tenant_id = $1 AND id = $2`,
				sess.TenantID, sid, i); err != nil {
				return err
			}
		}
		stages, err := loadStages(ctx, tx, sess.TenantID, syID)
		if err != nil {
			return err
		}
		out.Stages = stages
		return nil
	})
	return out, err
}

func (s *Store) CreateDiscipline(ctx context.Context, sess auth.Session, stageID, rawName string, rawDesc *string) (Discipline, error) {
	var out Discipline
	err := s.asRankingManager(ctx, sess, func(tx pgx.Tx) error {
		if !uuidPattern.MatchString(stageID) {
			return ErrNotFound
		}
		var syID string
		err := tx.QueryRow(ctx, `
			SELECT school_year_id::text FROM ranking_stages
			WHERE tenant_id = $1 AND id = $2
			FOR SHARE`, sess.TenantID, stageID).Scan(&syID)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if err := mapSchoolYearErr(schoolyears.EnsureActive(ctx, tx, sess.TenantID, syID)); err != nil {
			return err
		}
		name, err := normalizeRequiredText(rawName, MaxStageNameLen, ErrInvalidName, ErrInvalidName)
		if err != nil {
			return err
		}
		desc, err := normalizeOptionalText(rawDesc, MaxDescriptionLen, ErrInvalidDescription)
		if err != nil {
			return err
		}
		now := s.now().UTC().Truncate(time.Microsecond)
		err = tx.QueryRow(ctx, `
			INSERT INTO ranking_disciplines (tenant_id, stage_id, name, description, created_at)
			VALUES ($1, $2, $3, $4, $5)
			RETURNING id::text, stage_id::text, name, description, created_at`,
			sess.TenantID, stageID, name, desc, now).
			Scan(&out.ID, &out.StageID, &out.Name, &out.Description, &out.CreatedAt)
		if err != nil {
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == "ranking_disciplines_tenant_stage_name_ci_idx" {
				return ErrDisciplineExists
			}
			return err
		}
		return nil
	})
	return out, err
}

func (s *Store) UpdateDiscipline(ctx context.Context, sess auth.Session, id string, rawName *string, rawDesc *string, hasDesc bool) (Discipline, error) {
	var out Discipline
	err := s.asRankingManager(ctx, sess, func(tx pgx.Tx) error {
		if !uuidPattern.MatchString(id) {
			return ErrNotFound
		}
		var syID, stageID, name string
		var desc *string
		err := tx.QueryRow(ctx, `
			SELECT s.school_year_id::text, d.stage_id::text, d.name, d.description
			FROM ranking_disciplines d
			JOIN ranking_stages s ON s.tenant_id = d.tenant_id AND s.id = d.stage_id
			WHERE d.tenant_id = $1 AND d.id = $2
			FOR UPDATE OF d`, sess.TenantID, id).Scan(&syID, &stageID, &name, &desc)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if err := mapSchoolYearErr(schoolyears.EnsureActive(ctx, tx, sess.TenantID, syID)); err != nil {
			return err
		}
		if rawName != nil {
			name, err = normalizeRequiredText(*rawName, MaxStageNameLen, ErrInvalidName, ErrInvalidName)
			if err != nil {
				return err
			}
		}
		if hasDesc {
			desc, err = normalizeOptionalText(rawDesc, MaxDescriptionLen, ErrInvalidDescription)
			if err != nil {
				return err
			}
		}
		err = tx.QueryRow(ctx, `
			UPDATE ranking_disciplines
			SET name = $3, description = $4
			WHERE tenant_id = $1 AND id = $2
			RETURNING id::text, stage_id::text, name, description, created_at`,
			sess.TenantID, id, name, desc).
			Scan(&out.ID, &out.StageID, &out.Name, &out.Description, &out.CreatedAt)
		if err != nil {
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == "ranking_disciplines_tenant_stage_name_ci_idx" {
				return ErrDisciplineExists
			}
			return err
		}
		return nil
	})
	return out, err
}

func recorderName(ctx context.Context, tx pgx.Tx, sess auth.Session) (string, error) {
	var name string
	err := tx.QueryRow(ctx, `
		SELECT COALESCE(NULLIF(btrim(rm.full_name), ''), u.email)
		FROM memberships m
		JOIN users u ON u.id = m.user_id
		LEFT JOIN roster_members rm ON rm.tenant_id = m.tenant_id AND rm.id = m.roster_member_id
		WHERE m.tenant_id = $1 AND m.user_id = $2
		ORDER BY (NULLIF(btrim(rm.full_name), '') IS NOT NULL) DESC, m.role ASC
		LIMIT 1`, sess.TenantID, sess.UserID).Scan(&name)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrForbidden
	}
	return name, err
}

const pointEntrySelectCols = `
	pe.id::text,
	pe.school_year_id::text,
	pe.stage_id::text,
	st.name,
	pe.discipline_id::text,
	disc.name,
	pe.course_id::text,
	c.name,
	pe.points,
	pe.occurred_on::text,
	pe.reason,
	pe.detail,
	pe.recorded_by::text,
	pe.recorded_by_name,
	pe.reverses_entry_id::text,
	rev.id::text,
	pe.created_at`

func fetchPointEntryByID(ctx context.Context, tx pgx.Tx, tenantID, entryID string) (PointEntry, error) {
	var e PointEntry
	err := tx.QueryRow(ctx, `
		SELECT `+pointEntrySelectCols+`
		FROM point_entries pe
		JOIN ranking_stages st ON st.tenant_id = pe.tenant_id AND st.id = pe.stage_id
		LEFT JOIN ranking_disciplines disc ON disc.tenant_id = pe.tenant_id AND disc.id = pe.discipline_id
		JOIN courses c ON c.tenant_id = pe.tenant_id AND c.id = pe.course_id
		LEFT JOIN point_entries rev ON rev.tenant_id = pe.tenant_id AND rev.reverses_entry_id = pe.id
		WHERE pe.tenant_id = $1 AND pe.id = $2`,
		tenantID, entryID).
		Scan(&e.ID, &e.SchoolYearID, &e.StageID, &e.StageName, &e.DisciplineID, &e.DisciplineName,
			&e.CourseID, &e.CourseName, &e.Points, &e.OccurredOn, &e.Reason, &e.Detail,
			&e.RecordedBy, &e.RecordedByName, &e.ReversesEntryID, &e.ReversedByEntryID, &e.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return PointEntry{}, ErrNotFound
	}
	return e, err
}

func (s *Store) RecordPointEntry(ctx context.Context, sess auth.Session, in CreatePointEntryInput) (PointEntry, error) {
	var out PointEntry
	err := s.asRankingManager(ctx, sess, func(tx pgx.Tx) error {
		syID, err := resolveActiveWriteSchoolYear(ctx, tx, sess.TenantID, in.SchoolYearID)
		if err != nil {
			return err
		}
		if in.Points == 0 || in.Points < -MaxAbsPoints || in.Points > MaxAbsPoints {
			return ErrInvalidPoints
		}
		occurredOn, err := s.parseOccurredOn(in.OccurredOn)
		if err != nil {
			return err
		}
		reason, err := normalizeRequiredText(in.Reason, MaxReasonLen, ErrReasonRequired, ErrReasonTooLong)
		if err != nil {
			return err
		}
		detail, err := normalizeOptionalText(in.Detail, MaxDetailLen, ErrInvalidDetail)
		if err != nil {
			return err
		}
		if !uuidPattern.MatchString(in.CourseID) || !uuidPattern.MatchString(in.StageID) {
			return ErrNotFound
		}
		var courseYear string
		var archivedAt *time.Time
		err = tx.QueryRow(ctx, `
			SELECT school_year_id::text, archived_at
			FROM courses WHERE tenant_id = $1 AND id = $2 FOR SHARE`,
			sess.TenantID, in.CourseID).Scan(&courseYear, &archivedAt)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if courseYear != syID {
			return ErrInvalidRankingLink
		}
		if archivedAt != nil {
			return ErrCourseArchived
		}
		var stageYear string
		err = tx.QueryRow(ctx, `
			SELECT school_year_id::text FROM ranking_stages
			WHERE tenant_id = $1 AND id = $2 FOR SHARE`,
			sess.TenantID, in.StageID).Scan(&stageYear)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if stageYear != syID {
			return ErrInvalidRankingLink
		}
		var discID *string
		if in.DisciplineID != nil && strings.TrimSpace(*in.DisciplineID) != "" {
			dID := strings.TrimSpace(*in.DisciplineID)
			if !uuidPattern.MatchString(dID) {
				return ErrNotFound
			}
			var discStageID string
			err = tx.QueryRow(ctx, `
				SELECT stage_id::text FROM ranking_disciplines
				WHERE tenant_id = $1 AND id = $2 FOR SHARE`,
				sess.TenantID, dID).Scan(&discStageID)
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
			if err != nil {
				return err
			}
			if discStageID != in.StageID {
				return ErrInvalidRankingLink
			}
			discID = &dID
		}
		byName, err := recorderName(ctx, tx, sess)
		if err != nil {
			return err
		}
		now := s.now().UTC().Truncate(time.Microsecond)
		var entryID string
		if err := tx.QueryRow(ctx, `
			INSERT INTO point_entries (tenant_id, school_year_id, stage_id, discipline_id, course_id, points, occurred_on, reason, detail, recorded_by, recorded_by_name, created_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7::date, $8, $9, $10, $11, $12)
			RETURNING id::text`,
			sess.TenantID, syID, in.StageID, discID, in.CourseID, in.Points, occurredOn, reason, detail, sess.UserID, byName, now).
			Scan(&entryID); err != nil {
			return err
		}
		out, err = fetchPointEntryByID(ctx, tx, sess.TenantID, entryID)
		return err
	})
	return out, err
}

func (s *Store) ReversePointEntry(ctx context.Context, sess auth.Session, entryID string, in ReversePointEntryInput) (PointEntry, error) {
	var out PointEntry
	err := s.asRankingManager(ctx, sess, func(tx pgx.Tx) error {
		if !uuidPattern.MatchString(entryID) {
			return ErrNotFound
		}
		var syID, stageID, courseID string
		var discID, reversesID *string
		var origPoints int
		err := tx.QueryRow(ctx, `
			SELECT school_year_id::text, stage_id::text, discipline_id::text, course_id::text, points, reverses_entry_id::text
			FROM point_entries
			WHERE tenant_id = $1 AND id = $2`,
			sess.TenantID, entryID).
			Scan(&syID, &stageID, &discID, &courseID, &origPoints, &reversesID)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if err := mapSchoolYearErr(schoolyears.EnsureActive(ctx, tx, sess.TenantID, syID)); err != nil {
			return err
		}
		if reversesID != nil {
			return ErrCannotReverseReversal
		}
		reason, err := normalizeRequiredText(in.Reason, MaxReasonLen, ErrReasonRequired, ErrReasonTooLong)
		if err != nil {
			return err
		}
		detail, err := normalizeOptionalText(in.Detail, MaxDetailLen, ErrInvalidDetail)
		if err != nil {
			return err
		}
		byName, err := recorderName(ctx, tx, sess)
		if err != nil {
			return err
		}
		now := s.now().UTC().Truncate(time.Microsecond)
		occurredOn := s.todayArgentina()
		var newID string
		err = tx.QueryRow(ctx, `
			INSERT INTO point_entries (tenant_id, school_year_id, stage_id, discipline_id, course_id, points, occurred_on, reason, detail, recorded_by, recorded_by_name, reverses_entry_id, created_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7::date, $8, $9, $10, $11, $12, $13)
			RETURNING id::text`,
			sess.TenantID, syID, stageID, discID, courseID, -origPoints, occurredOn, reason, detail, sess.UserID, byName, entryID, now).
			Scan(&newID)
		if err != nil {
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == "point_entries_reverses_uidx" {
				return ErrAlreadyReversed
			}
			return err
		}
		out, err = fetchPointEntryByID(ctx, tx, sess.TenantID, newID)
		return err
	})
	return out, err
}

func (s *Store) ListPointEntries(ctx context.Context, sess auth.Session, filter PointEntriesFilter) (PointEntriesResult, error) {
	out := PointEntriesResult{Entries: []PointEntry{}}
	err := s.withReader(ctx, sess, func(tx pgx.Tx, canManageStudentLife bool, _ bool) error {
		out.CanManage = canManageStudentLife
		syID, _, err := resolveReadSchoolYear(ctx, tx, sess.TenantID, filter.SchoolYearID)
		if err != nil || syID == nil {
			out.SchoolYearID = syID
			return err
		}
		out.SchoolYearID = syID
		courseFilter := ""
		if filter.CourseID != nil && strings.TrimSpace(*filter.CourseID) != "" {
			cid := strings.TrimSpace(*filter.CourseID)
			if !uuidPattern.MatchString(cid) {
				return ErrNotFound
			}
			var ok bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM courses WHERE tenant_id = $1 AND school_year_id = $2 AND id = $3)`,
				sess.TenantID, *syID, cid).Scan(&ok); err != nil {
				return err
			}
			if !ok {
				return ErrNotFound
			}
			courseFilter = cid
		}
		stageFilter := ""
		if filter.StageID != nil && strings.TrimSpace(*filter.StageID) != "" {
			sid := strings.TrimSpace(*filter.StageID)
			if !uuidPattern.MatchString(sid) {
				return ErrNotFound
			}
			var ok bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM ranking_stages WHERE tenant_id = $1 AND school_year_id = $2 AND id = $3)`,
				sess.TenantID, *syID, sid).Scan(&ok); err != nil {
				return err
			}
			if !ok {
				return ErrNotFound
			}
			stageFilter = sid
		}
		rows, err := tx.Query(ctx, `
			SELECT `+pointEntrySelectCols+`
			FROM point_entries pe
			JOIN ranking_stages st ON st.tenant_id = pe.tenant_id AND st.id = pe.stage_id
			LEFT JOIN ranking_disciplines disc ON disc.tenant_id = pe.tenant_id AND disc.id = pe.discipline_id
			JOIN courses c ON c.tenant_id = pe.tenant_id AND c.id = pe.course_id
			LEFT JOIN point_entries rev ON rev.tenant_id = pe.tenant_id AND rev.reverses_entry_id = pe.id
			WHERE pe.tenant_id = $1
			  AND pe.school_year_id = $2
			  AND ($3::text = '' OR pe.course_id = $3::uuid)
			  AND ($4::text = '' OR pe.stage_id = $4::uuid)
			ORDER BY pe.created_at DESC, pe.id DESC`,
			sess.TenantID, *syID, courseFilter, stageFilter)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var e PointEntry
			if err := rows.Scan(&e.ID, &e.SchoolYearID, &e.StageID, &e.StageName, &e.DisciplineID, &e.DisciplineName,
				&e.CourseID, &e.CourseName, &e.Points, &e.OccurredOn, &e.Reason, &e.Detail,
				&e.RecordedBy, &e.RecordedByName, &e.ReversesEntryID, &e.ReversedByEntryID, &e.CreatedAt); err != nil {
				return err
			}
			out.Entries = append(out.Entries, e)
		}
		return rows.Err()
	})
	return out, err
}

type activeCourseStandingRow struct {
	course      Course
	totalPoints int
}

func loadActiveCourseStandings(ctx context.Context, tx pgx.Tx, tenantID, schoolYearID string, champions []string) ([]CourseStanding, error) {
	rows, err := tx.Query(ctx, `
		SELECT c.id::text, c.school_year_id::text, c.name, c.color, c.badge, c.archived_at, c.created_at,
		       COALESCE(SUM(pe.points), 0)::bigint AS total_points
		FROM courses c
		LEFT JOIN point_entries pe
		  ON pe.tenant_id = c.tenant_id
		 AND pe.school_year_id = c.school_year_id
		 AND pe.course_id = c.id
		WHERE c.tenant_id = $1
		  AND c.school_year_id = $2
		  AND c.archived_at IS NULL
		GROUP BY c.id, c.school_year_id, c.name, c.color, c.badge, c.archived_at, c.created_at
		ORDER BY total_points DESC, c.name ASC, c.id ASC`,
		tenantID, schoolYearID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	raw := []activeCourseStandingRow{}
	scored := []ScoredItem{}
	for rows.Next() {
		var r activeCourseStandingRow
		var total int64
		if err := rows.Scan(&r.course.ID, &r.course.SchoolYearID, &r.course.Name, &r.course.Color, &r.course.Badge, &r.course.ArchivedAt, &r.course.CreatedAt, &total); err != nil {
			return nil, err
		}
		r.totalPoints = int(total)
		raw = append(raw, r)
		scored = append(scored, ScoredItem{ID: r.course.ID, Name: r.course.Name, TotalPoints: r.totalPoints})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	ranks := ComputeCompetitionRanks(scored)
	standings := make([]CourseStanding, len(raw))
	for i, r := range raw {
		standings[i] = CourseStanding{
			Rank:        ranks[i],
			Course:      r.course,
			TotalPoints: r.totalPoints,
			IsChampion:  slices.Contains(champions, r.course.ID),
		}
	}
	return standings, nil
}

func (s *Store) Leaderboard(ctx context.Context, sess auth.Session, schoolYearID *string) (LeaderboardResult, error) {
	out := LeaderboardResult{Standings: []CourseStanding{}, Stages: []Stage{}}
	err := s.withReader(ctx, sess, func(tx pgx.Tx, canManageStudentLife bool, canManageCourses bool) error {
		out.CanManage = canManageStudentLife
		out.CanManageCourses = canManageCourses
		syID, champions, err := resolveReadSchoolYear(ctx, tx, sess.TenantID, schoolYearID)
		if err != nil || syID == nil {
			out.SchoolYearID = syID
			return err
		}
		out.SchoolYearID = syID
		standings, err := loadActiveCourseStandings(ctx, tx, sess.TenantID, *syID, champions)
		if err != nil {
			return err
		}
		stages, err := loadStages(ctx, tx, sess.TenantID, *syID)
		if err != nil {
			return err
		}
		out.Standings = standings
		out.Stages = stages
		return nil
	})
	return out, err
}

func toPublicStage(st Stage) PublicStage {
	discs := make([]PublicDiscipline, len(st.Disciplines))
	for i, d := range st.Disciplines {
		discs[i] = PublicDiscipline{ID: d.ID, Name: d.Name, Description: d.Description}
	}
	return PublicStage{
		ID:          st.ID,
		Name:        st.Name,
		SortOrder:   st.SortOrder,
		EventID:     st.EventID,
		Disciplines: discs,
	}
}

func toPublicCourseSummary(c Course) PublicCourseSummary {
	return PublicCourseSummary{
		ID:       c.ID,
		Name:     c.Name,
		Color:    c.Color,
		Badge:    c.Badge,
		Archived: c.ArchivedAt != nil,
	}
}

func (s *Store) PublicLeaderboard(ctx context.Context, portalStore *portal.Store, slug string, schoolYearID *string) (PublicRankingResult, error) {
	out := PublicRankingResult{Standings: []PublicCourseStanding{}, Stages: []PublicStage{}}
	err := portalStore.WithSchoolReadOnly(ctx, slug, func(tx pgx.Tx, school portal.SchoolIdentity) error {
		syID, champions, err := resolveReadSchoolYear(ctx, tx, school.ID, schoolYearID)
		if err != nil || syID == nil {
			out.SchoolYearID = syID
			return err
		}
		out.SchoolYearID = syID
		standings, err := loadActiveCourseStandings(ctx, tx, school.ID, *syID, champions)
		if err != nil {
			return err
		}
		stages, err := loadStages(ctx, tx, school.ID, *syID)
		if err != nil {
			return err
		}
		out.Standings = make([]PublicCourseStanding, len(standings))
		for i, st := range standings {
			out.Standings[i] = PublicCourseStanding{
				Rank:        st.Rank,
				Course:      toPublicCourseSummary(st.Course),
				TotalPoints: st.TotalPoints,
				IsChampion:  st.IsChampion,
			}
		}
		out.Stages = make([]PublicStage, len(stages))
		for i, st := range stages {
			out.Stages[i] = toPublicStage(st)
		}
		return nil
	})
	return out, err
}

func (s *Store) PublicCourseBreakdown(ctx context.Context, portalStore *portal.Store, slug, courseID string, schoolYearID *string) (PublicCourseBreakdown, error) {
	var out PublicCourseBreakdown
	err := portalStore.WithSchoolReadOnly(ctx, slug, func(tx pgx.Tx, school portal.SchoolIdentity) error {
		if !uuidPattern.MatchString(courseID) {
			return ErrNotFound
		}
		course, err := scanCourse(tx.QueryRow(ctx, `
			SELECT id::text, school_year_id::text, name, color, badge, archived_at, created_at
			FROM courses
			WHERE tenant_id = $1 AND id = $2`, school.ID, courseID))
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if schoolYearID != nil && strings.TrimSpace(*schoolYearID) != "" {
			if strings.TrimSpace(*schoolYearID) != course.SchoolYearID {
				return ErrNotFound
			}
		}
		var champions []string
		if err := tx.QueryRow(ctx,
			`SELECT champion_course_ids FROM school_years WHERE tenant_id = $1 AND id = $2`,
			school.ID, course.SchoolYearID).Scan(&champions); err != nil {
			return err
		}
		standings, err := loadActiveCourseStandings(ctx, tx, school.ID, course.SchoolYearID, champions)
		if err != nil {
			return err
		}
		stages, err := loadStages(ctx, tx, school.ID, course.SchoolYearID)
		if err != nil {
			return err
		}
		var rankPtr *int
		var totalPoints int
		if course.ArchivedAt == nil {
			for _, st := range standings {
				if st.Course.ID == course.ID {
					r := st.Rank
					rankPtr = &r
					totalPoints = st.TotalPoints
					break
				}
			}
		}
		// Load only public columns (never recorded_by or recorded_by_name) per ADR 0008.
		rows, err := tx.Query(ctx, `
			SELECT pe.id::text,
			       pe.stage_id::text,
			       pe.discipline_id::text,
			       pe.occurred_on::text,
			       pe.points,
			       pe.reason,
			       pe.detail,
			       pe.reverses_entry_id::text,
			       rev.id::text,
			       pe.created_at
			FROM point_entries pe
			LEFT JOIN point_entries rev ON rev.tenant_id = pe.tenant_id AND rev.reverses_entry_id = pe.id
			WHERE pe.tenant_id = $1 AND pe.school_year_id = $2 AND pe.course_id = $3
			ORDER BY pe.occurred_on ASC, pe.created_at ASC, pe.id ASC`,
			school.ID, course.SchoolYearID, course.ID)
		if err != nil {
			return err
		}
		defer rows.Close()

		stageDirect := make(map[string][]PublicPointEntry)
		discEntries := make(map[string][]PublicPointEntry)
		var entrySum int
		for rows.Next() {
			var stageID string
			var discID *string
			var entry PublicPointEntry
			if err := rows.Scan(&entry.ID, &stageID, &discID, &entry.OccurredOn, &entry.Points,
				&entry.Reason, &entry.Detail, &entry.ReversesEntryID, &entry.ReversedByEntryID, &entry.CreatedAt); err != nil {
				return err
			}
			entrySum += entry.Points
			if discID == nil {
				stageDirect[stageID] = append(stageDirect[stageID], entry)
			} else {
				discEntries[*discID] = append(discEntries[*discID], entry)
			}
		}
		if err := rows.Err(); err != nil {
			return err
		}
		if course.ArchivedAt != nil {
			totalPoints = entrySum
		}

		stageBreakdowns := make([]PublicStageBreakdown, len(stages))
		for i, st := range stages {
			pubStage := toPublicStage(st)
			direct := stageDirect[st.ID]
			if direct == nil {
				direct = []PublicPointEntry{}
			}
			stageSub := 0
			for _, e := range direct {
				stageSub += e.Points
			}
			discBreakdowns := make([]PublicDisciplineBreakdown, len(st.Disciplines))
			for j, d := range st.Disciplines {
				entries := discEntries[d.ID]
				if entries == nil {
					entries = []PublicPointEntry{}
				}
				dSub := 0
				for _, e := range entries {
					dSub += e.Points
				}
				stageSub += dSub
				discBreakdowns[j] = PublicDisciplineBreakdown{
					Discipline:     pubStage.Disciplines[j],
					SubtotalPoints: dSub,
					Entries:        entries,
				}
			}
			stageBreakdowns[i] = PublicStageBreakdown{
				Stage:          pubStage,
				SubtotalPoints: stageSub,
				StageEntries:   direct,
				Disciplines:    discBreakdowns,
			}
		}

		syID := course.SchoolYearID
		out = PublicCourseBreakdown{
			SchoolYearID: &syID,
			Course:       toPublicCourseSummary(course),
			Rank:         rankPtr,
			TotalPoints:  totalPoints,
			IsChampion:   slices.Contains(champions, course.ID),
			Stages:       stageBreakdowns,
		}
		return nil
	})
	return out, err
}
