// Package schedules manages per-event schedule blocks, course participants, quick rescheduling, and space autocomplete (#191).
package schedules

import (
	"errors"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	MaxTitleLen      = 200
	MaxSpaceLen      = 200
	MaxStatusNoteLen = 500
	MaxPointsAtStake = 1_000_000

	ShiftMorning   = "morning"
	ShiftAfternoon = "afternoon"

	ParticipantModeAll     = "all"
	ParticipantModeCourses = "courses"

	StatusScheduled   = "scheduled"
	StatusInProgress  = "in_progress"
	StatusFinished    = "finished"
	StatusRescheduled = "rescheduled"
)

var (
	ErrForbidden              = errors.New("schedules: forbidden")
	ErrNotFound               = errors.New("schedules: not found")
	ErrSchoolYearClosed       = errors.New("schedules: school year closed")
	ErrScheduleDisabled       = errors.New("schedules: schedule disabled")
	ErrCourseArchived         = errors.New("schedules: course archived")
	ErrInvalidTitle           = errors.New("schedules: invalid title")
	ErrInvalidDate            = errors.New("schedules: invalid date")
	ErrDayOutOfEventRange     = errors.New("schedules: day out of event range")
	ErrInvalidTime            = errors.New("schedules: invalid time")
	ErrInvalidShift           = errors.New("schedules: invalid shift")
	ErrInvalidParticipantMode = errors.New("schedules: invalid participant mode")
	ErrInvalidParticipants    = errors.New("schedules: invalid participants")
	ErrInvalidSpace           = errors.New("schedules: invalid space")
	ErrInvalidScheduleStatus  = errors.New("schedules: invalid schedule status")
	ErrInvalidPointsAtStake   = errors.New("schedules: invalid points at stake")
	ErrInvalidStatusNote      = errors.New("schedules: invalid status note")
	ErrInvalidRankingLink     = errors.New("schedules: invalid ranking link")
)

var (
	uuidPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)
	timePattern = regexp.MustCompile(`^([01][0-9]|2[0-3]):[0-5][0-9]$`)
)

func ValidateTitle(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if n := utf8.RuneCountInString(trimmed); n < 1 || n > MaxTitleLen {
		return "", ErrInvalidTitle
	}
	return trimmed, nil
}

func ValidateDate(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	t, err := time.Parse("2006-01-02", trimmed)
	if err != nil || t.Format("2006-01-02") != trimmed {
		return "", ErrInvalidDate
	}
	return trimmed, nil
}

func ValidateDay(day, startsOn, endsOn string) (string, error) {
	normDay, err := ValidateDate(day)
	if err != nil {
		return "", err
	}
	if normDay < startsOn || normDay > endsOn {
		return "", ErrDayOutOfEventRange
	}
	return normDay, nil
}

func normalizeTime(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if !timePattern.MatchString(trimmed) {
		return "", ErrInvalidTime
	}
	return trimmed, nil
}

func ValidateTimeRange(startTime string, endTime *string) (string, *string, error) {
	normStart, err := normalizeTime(startTime)
	if err != nil {
		return "", nil, err
	}
	if endTime == nil || strings.TrimSpace(*endTime) == "" {
		return normStart, nil, nil
	}
	normEnd, err := normalizeTime(*endTime)
	if err != nil {
		return "", nil, err
	}
	if normEnd < normStart {
		return "", nil, ErrInvalidTime
	}
	return normStart, &normEnd, nil
}

func ValidateShift(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	switch trimmed {
	case ShiftMorning, ShiftAfternoon:
		return trimmed, nil
	default:
		return "", ErrInvalidShift
	}
}

func ValidateParticipantMode(raw string) error {
	switch strings.TrimSpace(raw) {
	case ParticipantModeAll, ParticipantModeCourses:
		return nil
	default:
		return ErrInvalidParticipantMode
	}
}

func ValidateStatus(raw string) error {
	switch strings.TrimSpace(raw) {
	case StatusScheduled, StatusInProgress, StatusFinished, StatusRescheduled:
		return nil
	default:
		return ErrInvalidScheduleStatus
	}
}

func ValidatePointsAtStake(v *int) (*int, error) {
	if v == nil {
		return nil, nil
	}
	if *v <= 0 || *v > MaxPointsAtStake {
		return nil, ErrInvalidPointsAtStake
	}
	cp := *v
	return &cp, nil
}

func ValidateSpace(v *string) (string, error) {
	if v == nil {
		return "", nil
	}
	trimmed := strings.TrimSpace(*v)
	if utf8.RuneCountInString(trimmed) > MaxSpaceLen {
		return "", ErrInvalidSpace
	}
	return trimmed, nil
}

func ValidateStatusNote(v *string) (*string, error) {
	if v == nil {
		return nil, nil
	}
	trimmed := strings.TrimSpace(*v)
	if trimmed == "" {
		return nil, nil
	}
	if utf8.RuneCountInString(trimmed) > MaxStatusNoteLen {
		return nil, ErrInvalidStatusNote
	}
	return &trimmed, nil
}
