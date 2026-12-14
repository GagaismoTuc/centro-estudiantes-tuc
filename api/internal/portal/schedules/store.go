package schedules

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/GagaismoTuc/centro-estudiantes-tuc/api/internal/auth"
	"github.com/GagaismoTuc/centro-estudiantes-tuc/api/internal/db"
	"github.com/GagaismoTuc/centro-estudiantes-tuc/api/internal/portal"
	"github.com/GagaismoTuc/centro-estudiantes-tuc/api/internal/portal/events"
	"github.com/GagaismoTuc/centro-estudiantes-tuc/api/internal/portal/schoolyears"
)

type CourseSummary struct {
	ID       string
	Name     string
	Color    *string
	Badge    *string
	Archived bool
}

type Block struct {
	ID              string
	EventID         string
	SchoolYearID    string
	Day             string
	StartTime       string
	EndTime         *string
	Shift           *string
	Title           string
	StageID         *string
	StageName       *string
	DisciplineID    *string
	DisciplineName  *string
	ParticipantMode string
	Courses         []CourseSummary
	Space           string
	Status          string
	PointsAtStake   *int
	StatusNote      *string
	CreatedAt       time.Time
	UpdatedAt       time.Time
}

// PublicBlock omits internal identifiers and timestamps for unauthenticated feeds (ADR 0008).
type PublicBlock struct {
	ID              string
	Day             string
	StartTime       string
	EndTime         *string
	Shift           *string
	Title           string
	StageID         *string
	StageName       *string
	DisciplineID    *string
	DisciplineName  *string
	ParticipantMode string
	Courses         []CourseSummary
	Space           string
	Status          string
	PointsAtStake   *int
	StatusNote      *string
}

type Filter struct {
	Day   *string
	Shift *string
}

type EventScheduleResult struct {
	Event     events.Event
	Blocks    []Block
	CanManage bool
}

type PublicEventScheduleResult struct {
	Event  events.PublicEvent
	Blocks []PublicBlock
}

type CreateBlockInput struct {
	Day             string
	StartTime       string
	EndTime         *string
	Shift           *string
	Title           string
	StageID         *string
	DisciplineID    *string
	ParticipantMode string
	CourseIDs       []string
	Space           *string
	Status          *string
	PointsAtStake   *int
	StatusNote      *string
}

type UpdateBlockInput struct {
	Day              *string
	StartTime        *string
	EndTime          *string
	HasEndTime       bool
	Shift            *string
	HasShift         bool
	Title            *string
	StageID          *string
	HasStageID       bool
	DisciplineID     *string
	HasDisciplineID  bool
	ParticipantMode  *string
	CourseIDs        []string
	HasCourseIDs     bool
	Space            *string
	HasSpace         bool
	Status           *string
	PointsAtStake    *int
	HasPointsAtStake bool
	StatusNote       *string
	HasStatusNote    bool
}

type Store struct {
	pool     *pgxpool.Pool
	now      func() time.Time
	officers *auth.OfficerChecker
}

func NewStore(pool *pgxpool.Pool, now func() time.Time) *Store {
	return &Store{
		pool:     pool,
		now:      now,
		officers: auth.NewOfficerChecker(nil),
	}
}

func (s *Store) SetPublisher(publish auth.ElectionPublisher) {
	s.officers = auth.NewOfficerChecker(publish)
}

func (s *Store) AuthorizeWrite(ctx context.Context, sess auth.Session) error {
	return s.asManager(ctx, sess, func(pgx.Tx) error { return nil })
}

func (s *Store) withReader(ctx context.Context, sess auth.Session, fn func(pgx.Tx, bool) error) error {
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
		canManage := isOfficer
		if !isOfficer && isAdmin {
			hasOfficers, err := auth.HasOfficers(ctx, tx, sess.TenantID)
			if err != nil {
				return err
			}
			canManage = !hasOfficers
		}
		return fn(tx, canManage)
	})
}

func (s *Store) asManager(ctx context.Context, sess auth.Session, fn func(pgx.Tx) error) error {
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

func ensureSchoolYearActive(ctx context.Context, tx pgx.Tx, tenantID, schoolYearID string) error {
	err := schoolyears.EnsureActive(ctx, tx, tenantID, schoolYearID)
	switch {
	case errors.Is(err, schoolyears.ErrNotFound):
		return ErrNotFound
	case errors.Is(err, schoolyears.ErrClosed):
		return ErrSchoolYearClosed
	default:
		return err
	}
}

func parseFilter(filter Filter) (day string, shift string, err error) {
	if filter.Day != nil && strings.TrimSpace(*filter.Day) != "" {
		day, err = ValidateDate(*filter.Day)
		if err != nil {
			return "", "", err
		}
	}
	if filter.Shift != nil && strings.TrimSpace(*filter.Shift) != "" {
		shift, err = ValidateShift(*filter.Shift)
		if err != nil {
			return "", "", err
		}
	}
	return day, shift, nil
}

func validateOptionalShift(v *string) (*string, error) {
	if v == nil || strings.TrimSpace(*v) == "" {
		return nil, nil
	}
	norm, err := ValidateShift(*v)
	if err != nil {
		return nil, err
	}
	return &norm, nil
}

func normalizeOptionalUUID(v *string) (*string, error) {
	if v == nil {
		return nil, nil
	}
	trimmed := strings.TrimSpace(*v)
	if trimmed == "" {
		return nil, nil
	}
	if !uuidPattern.MatchString(trimmed) {
		return nil, ErrInvalidRankingLink
	}
	return &trimmed, nil
}

func validateRankingLink(ctx context.Context, tx pgx.Tx, tenantID, schoolYearID string, rawStage, rawDisc *string) (*string, *string, error) {
	stageID, err := normalizeOptionalUUID(rawStage)
	if err != nil {
		return nil, nil, err
	}
	discID, err := normalizeOptionalUUID(rawDisc)
	if err != nil {
		return nil, nil, err
	}
	if discID != nil && stageID == nil {
		return nil, nil, ErrInvalidRankingLink
	}
	if stageID != nil {
		var exists bool
		if err := tx.QueryRow(ctx, `
			SELECT EXISTS (
				SELECT 1 FROM ranking_stages WHERE tenant_id = $1 AND school_year_id = $2 AND id = $3
			)`, tenantID, schoolYearID, *stageID).Scan(&exists); err != nil {
			return nil, nil, err
		}
		if !exists {
			return nil, nil, ErrInvalidRankingLink
		}
	}
	if discID != nil {
		var exists bool
		if err := tx.QueryRow(ctx, `
			SELECT EXISTS (
				SELECT 1 FROM ranking_disciplines WHERE tenant_id = $1 AND stage_id = $2 AND id = $3
			)`, tenantID, *stageID, *discID).Scan(&exists); err != nil {
			return nil, nil, err
		}
		if !exists {
			return nil, nil, ErrInvalidRankingLink
		}
	}
	return stageID, discID, nil
}

func resolveBlockCourseIDs(ctx context.Context, tx pgx.Tx, tenantID, schoolYearID, mode string, raw []string) ([]string, error) {
	unique := make([]string, 0, len(raw))
	for _, item := range raw {
		trimmed := strings.TrimSpace(item)
		if !uuidPattern.MatchString(trimmed) {
			return nil, ErrInvalidParticipants
		}
		if !slices.Contains(unique, trimmed) {
			unique = append(unique, trimmed)
		}
	}
	if mode == ParticipantModeAll {
		if len(unique) > 0 {
			return nil, ErrInvalidParticipants
		}
		return nil, nil
	}
	if len(unique) == 0 {
		return nil, ErrInvalidParticipants
	}

	rows, err := tx.Query(ctx, `
		SELECT id::text, archived_at IS NOT NULL
		FROM courses
		WHERE tenant_id = $1 AND school_year_id = $2 AND id = ANY($3::uuid[])`,
		tenantID, schoolYearID, unique)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	foundCount := 0
	hasArchived := false
	for rows.Next() {
		var id string
		var archived bool
		if err := rows.Scan(&id, &archived); err != nil {
			return nil, err
		}
		foundCount++
		if archived {
			hasArchived = true
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if foundCount != len(unique) {
		return nil, ErrInvalidParticipants
	}
	if hasArchived {
		return nil, ErrCourseArchived
	}
	return unique, nil
}

func insertBlockCourses(ctx context.Context, tx pgx.Tx, tenantID, schoolYearID, blockID string, courseIDs []string) error {
	for _, courseID := range courseIDs {
		if _, err := tx.Exec(ctx, `
			INSERT INTO schedule_block_courses (tenant_id, school_year_id, block_id, course_id)
			VALUES ($1, $2, $3, $4)`,
			tenantID, schoolYearID, blockID, courseID); err != nil {
			return err
		}
	}
	return nil
}

const blockSelectCols = `
	b.id::text,
	b.event_id::text,
	b.school_year_id::text,
	b.day::text,
	to_char(b.start_time, 'HH24:MI'),
	to_char(b.end_time, 'HH24:MI'),
	b.shift,
	b.title,
	b.stage_id::text,
	rs.name,
	b.discipline_id::text,
	rd.name,
	b.participant_mode,
	b.space,
	b.status,
	b.points_at_stake,
	b.status_note,
	b.created_at,
	b.updated_at`

func queryBlocks(ctx context.Context, tx pgx.Tx, tenantID, eventID, dayFilter, shiftFilter string) ([]Block, error) {
	rows, err := tx.Query(ctx, `
		SELECT `+blockSelectCols+`
		FROM schedule_blocks b
		LEFT JOIN ranking_stages rs ON rs.tenant_id = b.tenant_id AND rs.id = b.stage_id
		LEFT JOIN ranking_disciplines rd ON rd.tenant_id = b.tenant_id AND rd.id = b.discipline_id
		WHERE b.tenant_id = $1
		  AND b.event_id = $2
		  AND ($3::text = '' OR b.day = $3::date)
		  AND ($4::text = '' OR b.shift = $4)
		ORDER BY b.day ASC, b.start_time ASC, b.created_at ASC, b.id ASC`,
		tenantID, eventID, dayFilter, shiftFilter)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	blocks := make([]Block, 0)
	blockIDs := make([]string, 0)
	for rows.Next() {
		var b Block
		if err := rows.Scan(
			&b.ID, &b.EventID, &b.SchoolYearID, &b.Day, &b.StartTime, &b.EndTime, &b.Shift,
			&b.Title, &b.StageID, &b.StageName, &b.DisciplineID, &b.DisciplineName,
			&b.ParticipantMode, &b.Space, &b.Status, &b.PointsAtStake, &b.StatusNote,
			&b.CreatedAt, &b.UpdatedAt,
		); err != nil {
			return nil, err
		}
		b.Courses = make([]CourseSummary, 0)
		blocks = append(blocks, b)
		blockIDs = append(blockIDs, b.ID)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(blockIDs) == 0 {
		return blocks, nil
	}

	cRows, err := tx.Query(ctx, `
		SELECT sbc.block_id::text, c.id::text, c.name, c.color, c.badge, c.archived_at IS NOT NULL
		FROM schedule_block_courses sbc
		JOIN courses c ON c.tenant_id = sbc.tenant_id AND c.school_year_id = sbc.school_year_id AND c.id = sbc.course_id
		WHERE sbc.tenant_id = $1 AND sbc.block_id = ANY($2::uuid[])
		ORDER BY c.name ASC, c.id ASC`,
		tenantID, blockIDs)
	if err != nil {
		return nil, err
	}
	defer cRows.Close()

	byBlock := make(map[string][]CourseSummary, len(blockIDs))
	for cRows.Next() {
		var blockID string
		var cs CourseSummary
		if err := cRows.Scan(&blockID, &cs.ID, &cs.Name, &cs.Color, &cs.Badge, &cs.Archived); err != nil {
			return nil, err
		}
		byBlock[blockID] = append(byBlock[blockID], cs)
	}
	if err := cRows.Err(); err != nil {
		return nil, err
	}
	for i := range blocks {
		if list := byBlock[blocks[i].ID]; len(list) > 0 {
			blocks[i].Courses = list
		}
	}
	return blocks, nil
}

func fetchBlock(ctx context.Context, tx pgx.Tx, tenantID, eventID, blockID string) (Block, error) {
	blocks, err := queryBlocks(ctx, tx, tenantID, eventID, "", "")
	if err != nil {
		return Block{}, err
	}
	for _, b := range blocks {
		if b.ID == blockID {
			return b, nil
		}
	}
	return Block{}, ErrNotFound
}

func (s *Store) GetEventSchedule(ctx context.Context, sess auth.Session, eventID string, filter Filter) (EventScheduleResult, error) {
	var out EventScheduleResult
	err := s.withReader(ctx, sess, func(tx pgx.Tx, canManage bool) error {
		out.CanManage = canManage
		ev, err := events.FetchTx(ctx, tx, sess.TenantID, eventID)
		if errors.Is(err, events.ErrNotFound) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		dayFilter, shiftFilter, err := parseFilter(filter)
		if err != nil {
			return err
		}
		blocks, err := queryBlocks(ctx, tx, sess.TenantID, eventID, dayFilter, shiftFilter)
		if err != nil {
			return err
		}
		out.Event = ev
		out.Blocks = blocks
		return nil
	})
	return out, err
}

type validatedBlockFields struct {
	day           string
	startTime     string
	endTime       *string
	shift         *string
	title         string
	stageID       *string
	disciplineID  *string
	mode          string
	space         string
	status        string
	pointsAtStake *int
	statusNote    *string
}

func validateBlockFields(
	ctx context.Context, tx pgx.Tx, tenantID, schoolYearID, startsOn, endsOn string,
	day, startTime string, endTime, shift *string, title string,
	stageID, disciplineID *string, mode string, space *string, status string,
	pointsAtStake *int, statusNote *string,
) (validatedBlockFields, error) {
	var out validatedBlockFields
	var err error
	if out.day, err = ValidateDay(day, startsOn, endsOn); err != nil {
		return out, err
	}
	if out.startTime, out.endTime, err = ValidateTimeRange(startTime, endTime); err != nil {
		return out, err
	}
	if out.shift, err = validateOptionalShift(shift); err != nil {
		return out, err
	}
	if out.title, err = ValidateTitle(title); err != nil {
		return out, err
	}
	if out.stageID, out.disciplineID, err = validateRankingLink(ctx, tx, tenantID, schoolYearID, stageID, disciplineID); err != nil {
		return out, err
	}
	if err = ValidateParticipantMode(mode); err != nil {
		return out, err
	}
	out.mode = strings.TrimSpace(mode)
	if out.space, err = ValidateSpace(space); err != nil {
		return out, err
	}
	if err = ValidateStatus(status); err != nil {
		return out, err
	}
	out.status = strings.TrimSpace(status)
	if out.pointsAtStake, err = ValidatePointsAtStake(pointsAtStake); err != nil {
		return out, err
	}
	if out.statusNote, err = ValidateStatusNote(statusNote); err != nil {
		return out, err
	}
	return out, nil
}

func lockEventForScheduleMutation(ctx context.Context, tx pgx.Tx, tenantID, eventID string) (schoolYearID, startsOn, endsOn string, err error) {
	if !uuidPattern.MatchString(eventID) {
		return "", "", "", ErrNotFound
	}
	var scheduleEnabled bool
	err = tx.QueryRow(ctx, `
		SELECT school_year_id::text, starts_on::text, ends_on::text, schedule_enabled
		FROM events
		WHERE tenant_id = $1 AND id = $2
		FOR UPDATE`, tenantID, eventID).Scan(&schoolYearID, &startsOn, &endsOn, &scheduleEnabled)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", "", "", ErrNotFound
	}
	if err != nil {
		return "", "", "", err
	}
	if err := ensureSchoolYearActive(ctx, tx, tenantID, schoolYearID); err != nil {
		return "", "", "", err
	}
	if !scheduleEnabled {
		return "", "", "", ErrScheduleDisabled
	}
	return schoolYearID, startsOn, endsOn, nil
}

func (s *Store) CreateBlock(ctx context.Context, sess auth.Session, eventID string, in CreateBlockInput) (Block, error) {
	var out Block
	err := s.asManager(ctx, sess, func(tx pgx.Tx) error {
		schoolYearID, startsOn, endsOn, err := lockEventForScheduleMutation(ctx, tx, sess.TenantID, eventID)
		if err != nil {
			return err
		}
		status := StatusScheduled
		if in.Status != nil {
			status = *in.Status
		}
		fields, err := validateBlockFields(
			ctx, tx, sess.TenantID, schoolYearID, startsOn, endsOn,
			in.Day, in.StartTime, in.EndTime, in.Shift, in.Title,
			in.StageID, in.DisciplineID, in.ParticipantMode, in.Space, status,
			in.PointsAtStake, in.StatusNote,
		)
		if err != nil {
			return err
		}
		courseIDs, err := resolveBlockCourseIDs(ctx, tx, sess.TenantID, schoolYearID, fields.mode, in.CourseIDs)
		if err != nil {
			return err
		}

		now := s.now().UTC().Truncate(time.Microsecond)
		var blockID string
		if err := tx.QueryRow(ctx, `
			INSERT INTO schedule_blocks (
				tenant_id, school_year_id, event_id, day, start_time, end_time, shift,
				title, stage_id, discipline_id, participant_mode, space, status,
				points_at_stake, status_note, created_at, updated_at
			)
			VALUES ($1, $2, $3, $4::date, $5::time, $6::time, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $16)
			RETURNING id::text`,
			sess.TenantID, schoolYearID, eventID, fields.day, fields.startTime, fields.endTime, fields.shift,
			fields.title, fields.stageID, fields.disciplineID, fields.mode, fields.space, fields.status,
			fields.pointsAtStake, fields.statusNote, now,
		).Scan(&blockID); err != nil {
			return err
		}
		if err := insertBlockCourses(ctx, tx, sess.TenantID, schoolYearID, blockID, courseIDs); err != nil {
			return err
		}
		block, err := fetchBlock(ctx, tx, sess.TenantID, eventID, blockID)
		if err != nil {
			return err
		}
		out = block
		return nil
	})
	return out, err
}

func (s *Store) UpdateBlock(ctx context.Context, sess auth.Session, eventID, blockID string, in UpdateBlockInput) (Block, error) {
	var out Block
	err := s.asManager(ctx, sess, func(tx pgx.Tx) error {
		if !uuidPattern.MatchString(blockID) {
			return ErrNotFound
		}
		schoolYearID, startsOn, endsOn, err := lockEventForScheduleMutation(ctx, tx, sess.TenantID, eventID)
		if err != nil {
			return err
		}

		var curDay, curStartTime, curTitle, curMode, curSpace, curStatus string
		var curEndTime, curShift, curStageID, curDisciplineID, curStatusNote *string
		var curPoints *int
		err = tx.QueryRow(ctx, `
			SELECT day::text, to_char(start_time, 'HH24:MI'), to_char(end_time, 'HH24:MI'),
			       shift, title, stage_id::text, discipline_id::text, participant_mode,
			       space, status, points_at_stake, status_note
			FROM schedule_blocks
			WHERE tenant_id = $1 AND event_id = $2 AND id = $3
			FOR UPDATE`, sess.TenantID, eventID, blockID).Scan(
			&curDay, &curStartTime, &curEndTime, &curShift, &curTitle,
			&curStageID, &curDisciplineID, &curMode, &curSpace, &curStatus,
			&curPoints, &curStatusNote,
		)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}

		if in.Day != nil {
			curDay = *in.Day
		}
		if in.StartTime != nil {
			curStartTime = *in.StartTime
		}
		if in.HasEndTime {
			curEndTime = in.EndTime
		}
		if in.HasShift {
			curShift = in.Shift
		}
		if in.Title != nil {
			curTitle = *in.Title
		}
		if in.HasStageID {
			curStageID = in.StageID
			if curStageID == nil && !in.HasDisciplineID {
				curDisciplineID = nil
			}
		}
		if in.HasDisciplineID {
			curDisciplineID = in.DisciplineID
		}
		prevMode := curMode
		if in.ParticipantMode != nil {
			curMode = *in.ParticipantMode
		}
		if in.HasSpace {
			if in.Space != nil {
				curSpace = *in.Space
			} else {
				curSpace = ""
			}
		}
		if in.Status != nil {
			curStatus = *in.Status
		}
		if in.HasPointsAtStake {
			curPoints = in.PointsAtStake
		}
		if in.HasStatusNote {
			curStatusNote = in.StatusNote
		}

		fields, err := validateBlockFields(
			ctx, tx, sess.TenantID, schoolYearID, startsOn, endsOn,
			curDay, curStartTime, curEndTime, curShift, curTitle,
			curStageID, curDisciplineID, curMode, &curSpace, curStatus,
			curPoints, curStatusNote,
		)
		if err != nil {
			return err
		}

		var replaceCourses bool
		var nextCourseIDs []string
		switch {
		case fields.mode == ParticipantModeAll:
			if in.HasCourseIDs && len(in.CourseIDs) > 0 {
				return ErrInvalidParticipants
			}
			replaceCourses = true
		case in.HasCourseIDs:
			nextCourseIDs, err = resolveBlockCourseIDs(ctx, tx, sess.TenantID, schoolYearID, fields.mode, in.CourseIDs)
			if err != nil {
				return err
			}
			replaceCourses = true
		case prevMode == ParticipantModeAll:
			return ErrInvalidParticipants
		}

		now := s.now().UTC().Truncate(time.Microsecond)
		if _, err := tx.Exec(ctx, `
			UPDATE schedule_blocks
			SET day = $3::date,
			    start_time = $4::time,
			    end_time = $5::time,
			    shift = $6,
			    title = $7,
			    stage_id = $8,
			    discipline_id = $9,
			    participant_mode = $10,
			    space = $11,
			    status = $12,
			    points_at_stake = $13,
			    status_note = $14,
			    updated_at = $15
			WHERE tenant_id = $1 AND id = $2`,
			sess.TenantID, blockID, fields.day, fields.startTime, fields.endTime, fields.shift,
			fields.title, fields.stageID, fields.disciplineID, fields.mode, fields.space, fields.status,
			fields.pointsAtStake, fields.statusNote, now,
		); err != nil {
			return err
		}

		if replaceCourses {
			if _, err := tx.Exec(ctx, `
				DELETE FROM schedule_block_courses WHERE tenant_id = $1 AND block_id = $2`,
				sess.TenantID, blockID); err != nil {
				return err
			}
			if err := insertBlockCourses(ctx, tx, sess.TenantID, schoolYearID, blockID, nextCourseIDs); err != nil {
				return err
			}
		}

		block, err := fetchBlock(ctx, tx, sess.TenantID, eventID, blockID)
		if err != nil {
			return err
		}
		out = block
		return nil
	})
	return out, err
}

func (s *Store) DeleteBlock(ctx context.Context, sess auth.Session, eventID, blockID string) error {
	return s.asManager(ctx, sess, func(tx pgx.Tx) error {
		if !uuidPattern.MatchString(blockID) {
			return ErrNotFound
		}
		if _, _, _, err := lockEventForScheduleMutation(ctx, tx, sess.TenantID, eventID); err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `
			DELETE FROM schedule_blocks WHERE tenant_id = $1 AND event_id = $2 AND id = $3`,
			sess.TenantID, eventID, blockID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		return nil
	})
}

func (s *Store) ListSpaces(ctx context.Context, sess auth.Session, query *string) ([]string, error) {
	spaces := make([]string, 0)
	err := s.withReader(ctx, sess, func(tx pgx.Tx, _ bool) error {
		q := ""
		if query != nil {
			q = strings.TrimSpace(*query)
		}
		rows, err := tx.Query(ctx, `
			SELECT DISTINCT space
			FROM schedule_blocks
			WHERE tenant_id = $1
			  AND space <> ''
			  AND ($2::text = '' OR strpos(lower(space), lower($2)) > 0)
			ORDER BY space ASC
			LIMIT 50`, sess.TenantID, q)
		if err != nil {
			return err
		}
		defer rows.Close()

		for rows.Next() {
			var space string
			if err := rows.Scan(&space); err != nil {
				return err
			}
			spaces = append(spaces, space)
		}
		return rows.Err()
	})
	return spaces, err
}

func (s *Store) GetPublicEventSchedule(ctx context.Context, portalStore *portal.Store, slug, eventID string, filter Filter) (PublicEventScheduleResult, error) {
	var out PublicEventScheduleResult
	err := portalStore.WithSchoolReadOnly(ctx, slug, func(tx pgx.Tx, school portal.SchoolIdentity) error {
		pubEv, err := events.FetchPublicTx(ctx, tx, school.ID, eventID)
		if errors.Is(err, events.ErrNotFound) || err == nil && !pubEv.HasSchedule {
			return ErrNotFound
		}
		if err != nil {
			return err
		}

		dayFilter, shiftFilter, err := parseFilter(filter)
		if err != nil {
			return err
		}
		blocks, err := queryBlocks(ctx, tx, school.ID, eventID, dayFilter, shiftFilter)
		if err != nil {
			return err
		}

		pubBlocks := make([]PublicBlock, 0, len(blocks))
		for _, b := range blocks {
			pubBlocks = append(pubBlocks, PublicBlock{
				ID:              b.ID,
				Day:             b.Day,
				StartTime:       b.StartTime,
				EndTime:         b.EndTime,
				Shift:           b.Shift,
				Title:           b.Title,
				StageID:         b.StageID,
				StageName:       b.StageName,
				DisciplineID:    b.DisciplineID,
				DisciplineName:  b.DisciplineName,
				ParticipantMode: b.ParticipantMode,
				Courses:         b.Courses,
				Space:           b.Space,
				Status:          b.Status,
				PointsAtStake:   b.PointsAtStake,
				StatusNote:      b.StatusNote,
			})
		}
		out.Event = pubEv
		out.Blocks = pubBlocks
		return nil
	})
	return out, err
}
