package schedules_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/GagaismoTuc/centro-estudiantes-tuc/api/internal/portal/schedules"
)

func TestValidateScheduleFields(t *testing.T) {
	if _, err := schedules.ValidateDay("2026-09-21", "2026-09-21", "2026-09-25"); err != nil {
		t.Fatalf("valid boundary day err = %v", err)
	}
	if _, err := schedules.ValidateDay("2026-09-20", "2026-09-21", "2026-09-25"); !errors.Is(err, schedules.ErrDayOutOfEventRange) {
		t.Fatalf("before start err = %v, want ErrDayOutOfEventRange", err)
	}
	if _, err := schedules.ValidateDay("2026-09-26", "2026-09-21", "2026-09-25"); !errors.Is(err, schedules.ErrDayOutOfEventRange) {
		t.Fatalf("after end err = %v, want ErrDayOutOfEventRange", err)
	}
	if _, err := schedules.ValidateDay("2026-02-30", "2026-01-01", "2026-12-31"); !errors.Is(err, schedules.ErrInvalidDate) {
		t.Fatalf("invalid calendar day err = %v, want ErrInvalidDate", err)
	}

	if _, _, err := schedules.ValidateTimeRange("09:00", nil); err != nil {
		t.Fatalf("open endTime err = %v", err)
	}
	endEarlier := "08:59"
	if _, _, err := schedules.ValidateTimeRange("09:00", &endEarlier); !errors.Is(err, schedules.ErrInvalidTime) {
		t.Fatalf("end < start err = %v, want ErrInvalidTime", err)
	}

	if _, err := schedules.ValidateShift("morning"); err != nil {
		t.Fatalf("morning shift err = %v", err)
	}
	if _, err := schedules.ValidateShift("night"); !errors.Is(err, schedules.ErrInvalidShift) {
		t.Fatalf("invalid shift err = %v, want ErrInvalidShift", err)
	}

	if err := schedules.ValidateParticipantMode("all"); err != nil {
		t.Fatalf("all mode err = %v", err)
	}
	if err := schedules.ValidateParticipantMode("pairs"); !errors.Is(err, schedules.ErrInvalidParticipantMode) {
		t.Fatalf("invalid mode err = %v, want ErrInvalidParticipantMode", err)
	}

	if err := schedules.ValidateStatus("rescheduled"); err != nil {
		t.Fatalf("rescheduled status err = %v", err)
	}
	if err := schedules.ValidateStatus("cancelled"); !errors.Is(err, schedules.ErrInvalidScheduleStatus) {
		t.Fatalf("invalid status err = %v, want ErrInvalidScheduleStatus", err)
	}

	zero := 0
	if _, err := schedules.ValidatePointsAtStake(&zero); !errors.Is(err, schedules.ErrInvalidPointsAtStake) {
		t.Fatalf("zero pointsAtStake err = %v, want ErrInvalidPointsAtStake", err)
	}

	tooLongSpace := strings.Repeat("s", 201)
	if _, err := schedules.ValidateSpace(&tooLongSpace); !errors.Is(err, schedules.ErrInvalidSpace) {
		t.Fatalf("long space err = %v, want ErrInvalidSpace", err)
	}

	tooLongNote := strings.Repeat("n", 501)
	if _, err := schedules.ValidateStatusNote(&tooLongNote); !errors.Is(err, schedules.ErrInvalidStatusNote) {
		t.Fatalf("long note err = %v, want ErrInvalidStatusNote", err)
	}
}
