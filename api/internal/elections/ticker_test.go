package elections_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/GagaismoTuc/centro-estudiantes-tuc/api/internal/auth"
	"github.com/GagaismoTuc/centro-estudiantes-tuc/api/internal/elections"
)

type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func cleanSchools(t *testing.T, ctx context.Context) {
	t.Helper()
	if _, err := tdb.Super.Exec(ctx, `TRUNCATE organizations CASCADE`); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = tdb.Super.Exec(context.Background(), `TRUNCATE organizations CASCADE`)
	})
}

func setupHandoverElection(t *testing.T, ctx context.Context) (voting, string) {
	t.Helper()
	v := newVoting(t, ctx)
	if _, err := tdb.Super.Exec(ctx, `
		INSERT INTO election_positions (tenant_id, election_id, position_order, name) VALUES ($1, $2, 1, 'Presidente'), ($1, $2, 2, 'Vocal')`,
		v.tenant, v.election); err != nil {
		t.Fatal(err)
	}
	dana := addRosterMember(t, ctx, v.tenant, "Dana Duarte", "200")
	if _, err := tdb.Super.Exec(ctx, `
		INSERT INTO election_list_candidates (tenant_id, election_id, list_id, position_order, candidate_id) VALUES ($1, $2, $3, 1, $4), ($1, $2, $3, 2, $5)`,
		v.tenant, v.election, v.azul, v.carla, dana); err != nil {
		t.Fatal(err)
	}
	officerSession(t, ctx, v.school)
	if _, err := tdb.Super.Exec(ctx, `INSERT INTO officer_positions (tenant_id, roster_member_id, position) VALUES ($1, $2, 'Presidente')`,
		v.tenant, v.beto); err != nil {
		t.Fatal(err)
	}
	return v, dana
}

func TestPublishDuePublishesDueElection(t *testing.T) {
	ctx := integration(t)
	cleanSchools(t, ctx)
	clk := &fakeClock{on2025(9, 0)}
	st := newStore(clk)
	v, dana := setupHandoverElection(t, ctx)

	if err := st.CastVote(ctx, v.tenant, v.election, v.ana, v.azul); err != nil {
		t.Fatal(err)
	}
	clk.t = on2025(18, 0)

	if err := st.PublishDue(ctx); err != nil {
		t.Fatalf("PublishDue = %v, want nil", err)
	}

	wantBoard := []string{"position:" + v.carla + ":Presidente", "position:" + dana + ":Vocal"}
	slices.Sort(wantBoard)
	got := readBoardState(t, ctx, v.tenant, v.election)
	if !slices.Equal(got.board, wantBoard) || !got.published || got.winner != v.azul || !got.ended {
		t.Fatalf("after PublishDue = %+v, want board %v, published with %s, commission ended", got, wantBoard, v.azul)
	}

	var studentStillExists bool
	if err := tdb.Super.QueryRow(ctx, `
		SELECT EXISTS (SELECT FROM memberships WHERE tenant_id = $1 AND roster_member_id = $2 AND role = 'student')`,
		v.tenant, v.beto).Scan(&studentStillExists); err != nil || !studentStillExists {
		t.Fatalf("outgoing officer student membership = %v, err=%v; want true", studentStillExists, err)
	}

	if err := st.PublishDue(ctx); err != nil {
		t.Fatalf("second PublishDue = %v, want nil", err)
	}
	if again := readBoardState(t, ctx, v.tenant, v.election); !slices.Equal(again.board, got.board) || !again.published || again.winner != v.azul || !again.ended {
		t.Fatalf("after second PublishDue = %+v, want %+v", again, got)
	}
}

func TestPublishDueSkipsVotingPublishedAndAnnulledElections(t *testing.T) {
	ctx := integration(t)

	t.Run("still in voting", func(t *testing.T) {
		cleanSchools(t, ctx)
		clk := &fakeClock{on2025(9, 0)}
		st := newStore(clk)
		v, _ := setupHandoverElection(t, ctx)
		if err := st.CastVote(ctx, v.tenant, v.election, v.ana, v.azul); err != nil {
			t.Fatal(err)
		}
		clk.t = on2025(17, 59)
		before := readBoardState(t, ctx, v.tenant, v.election)

		if err := st.PublishDue(ctx); err != nil {
			t.Fatalf("PublishDue = %v, want nil", err)
		}
		got := readBoardState(t, ctx, v.tenant, v.election)
		if !slices.Equal(got.board, before.board) || got.published || got.ended || got.winner != "" {
			t.Fatalf("still in voting changed state: %+v, want %+v", got, before)
		}
		if vgot := votesOf(t, ctx, v.tenant); vgot.pending != 1 || vgot.box != 0 {
			t.Fatalf("votesOf = %+v, want pending=1, box=0", vgot)
		}
	})

	t.Run("already published", func(t *testing.T) {
		cleanSchools(t, ctx)
		clk := &fakeClock{on2025(9, 0)}
		st := newStore(clk)
		v, _ := setupHandoverElection(t, ctx)
		if err := st.CastVote(ctx, v.tenant, v.election, v.ana, v.azul); err != nil {
			t.Fatal(err)
		}
		clk.t = on2025(18, 0)
		if err := st.PublishDue(ctx); err != nil {
			t.Fatalf("initial PublishDue = %v", err)
		}
		before := readBoardState(t, ctx, v.tenant, v.election)

		elections.SetHandoverFault(st, func() error { return errors.New("must not re-run handover") })
		t.Cleanup(func() { elections.SetHandoverFault(st, nil) })

		if err := st.PublishDue(ctx); err != nil {
			t.Fatalf("second PublishDue = %v, want nil", err)
		}
		got := readBoardState(t, ctx, v.tenant, v.election)
		if !slices.Equal(got.board, before.board) || !got.published || got.winner != before.winner || !got.ended {
			t.Fatalf("already published changed state: %+v, want %+v", got, before)
		}
	})

	t.Run("annulled", func(t *testing.T) {
		cleanSchools(t, ctx)
		clk := &fakeClock{on2025(18, 0)}
		st := newStore(clk)
		s := newSchool(t, ctx)
		annulledAt := on2025(10, 0)
		election := insertElection(t, ctx, s.tenant, &annulledAt)
		if _, err := tdb.Super.Exec(ctx, `INSERT INTO officer_positions (tenant_id, roster_member_id, position) VALUES ($1, $2, 'Presidente')`,
			s.tenant, s.beto); err != nil {
			t.Fatal(err)
		}
		before := readBoardState(t, ctx, s.tenant, election)

		if err := st.PublishDue(ctx); err != nil {
			t.Fatalf("PublishDue = %v, want nil", err)
		}
		got := readBoardState(t, ctx, s.tenant, election)
		if !slices.Equal(got.board, before.board) || got.published || got.ended || got.winner != "" {
			t.Fatalf("annulled changed state: %+v, want %+v", got, before)
		}
	})

	t.Run("database clock before ends_at", func(t *testing.T) {
		cleanSchools(t, ctx)
		clk := &fakeClock{example2027.EndsAt.Add(1)}
		st := newStore(clk)
		s := newSchool(t, ctx)
		election := insertElectionAt(t, ctx, s.tenant, nil, example2027)
		if _, err := tdb.Super.Exec(ctx, `INSERT INTO officer_positions (tenant_id, roster_member_id, position) VALUES ($1, $2, 'Presidente')`,
			s.tenant, s.beto); err != nil {
			t.Fatal(err)
		}
		before := readBoardState(t, ctx, s.tenant, election)

		if err := st.PublishDue(ctx); err != nil {
			t.Fatalf("PublishDue = %v, want nil", err)
		}
		got := readBoardState(t, ctx, s.tenant, election)
		if !slices.Equal(got.board, before.board) || got.published || got.ended || got.winner != "" {
			t.Fatalf("future database clock changed state: %+v, want %+v", got, before)
		}
	})
}

func TestPublishDueIsolatesSchoolsPerTenant(t *testing.T) {
	ctx := integration(t)
	cleanSchools(t, ctx)
	if _, err := tdb.Super.Exec(ctx, `INSERT INTO organizations (kind, name) VALUES ('municipality', 'Municipalidad')`); err != nil {
		t.Fatal(err)
	}

	clk := &fakeClock{on2025(9, 0)}
	st := newStore(clk)

	vA, danaA := setupHandoverElection(t, ctx)
	if err := st.CastVote(ctx, vA.tenant, vA.election, vA.ana, vA.azul); err != nil {
		t.Fatal(err)
	}

	sB := newSchool(t, ctx)
	stillOpen := elections.Election{
		SubmissionStartsAt: voting2025.SubmissionStartsAt,
		SubmissionEndsAt:   voting2025.SubmissionEndsAt,
		StartsAt:           on2025(8, 0),
		EndsAt:             on2025(20, 0),
	}
	bElection := insertElectionAt(t, ctx, sB.tenant, nil, stillOpen)
	bList := insertList(t, ctx, sB.tenant, bElection, sB.ana, "Lista Verde", "approved")
	if _, err := tdb.Super.Exec(ctx, `INSERT INTO officer_positions (tenant_id, roster_member_id, position) VALUES ($1, $2, 'Presidente')`,
		sB.tenant, sB.beto); err != nil {
		t.Fatal(err)
	}
	if err := st.CastVote(ctx, sB.tenant, bElection, sB.ana, bList); err != nil {
		t.Fatal(err)
	}

	vC, danaC := setupHandoverElection(t, ctx)
	if err := st.CastVote(ctx, vC.tenant, vC.election, vC.ana, vC.azul); err != nil {
		t.Fatal(err)
	}

	beforeB := readBoardState(t, ctx, sB.tenant, bElection)
	clk.t = on2025(18, 0)

	if err := st.PublishDue(ctx); err != nil {
		t.Fatalf("PublishDue = %v, want nil", err)
	}

	wantBoardA := []string{"position:" + vA.carla + ":Presidente", "position:" + danaA + ":Vocal"}
	slices.Sort(wantBoardA)
	gotA := readBoardState(t, ctx, vA.tenant, vA.election)
	if !slices.Equal(gotA.board, wantBoardA) || !gotA.published || gotA.winner != vA.azul || !gotA.ended {
		t.Fatalf("school A = %+v, want board %v published with %s", gotA, wantBoardA, vA.azul)
	}

	wantBoardC := []string{"position:" + vC.carla + ":Presidente", "position:" + danaC + ":Vocal"}
	slices.Sort(wantBoardC)
	gotC := readBoardState(t, ctx, vC.tenant, vC.election)
	if !slices.Equal(gotC.board, wantBoardC) || !gotC.published || gotC.winner != vC.azul || !gotC.ended {
		t.Fatalf("school C = %+v, want board %v published with %s", gotC, wantBoardC, vC.azul)
	}

	gotB := readBoardState(t, ctx, sB.tenant, bElection)
	if !slices.Equal(gotB.board, beforeB.board) || gotB.published || gotB.ended || gotB.winner != "" {
		t.Fatalf("school B changed = %+v, want %+v", gotB, beforeB)
	}
	if vgot := votesOf(t, ctx, sB.tenant); vgot.pending != 1 || vgot.box != 0 {
		t.Fatalf("school B votesOf = %+v, want pending=1, box=0", vgot)
	}
}

func TestPublishDueConcurrentWithViewResultHandsOverOnce(t *testing.T) {
	ctx := integration(t)
	cleanSchools(t, ctx)
	clk := &fakeClock{on2025(9, 0)}
	st := newStore(clk)
	v, dana := setupHandoverElection(t, ctx)
	if err := st.CastVote(ctx, v.tenant, v.election, v.ana, v.azul); err != nil {
		t.Fatal(err)
	}
	clk.t = on2025(18, 0)

	var calls atomic.Int32
	entered := make(chan struct{})
	release := make(chan struct{})
	var once sync.Once
	elections.SetHandoverFault(st, func() error {
		calls.Add(1)
		once.Do(func() { close(entered) })
		<-release
		return nil
	})
	t.Cleanup(func() { elections.SetHandoverFault(st, nil) })

	ana := auth.Session{UserID: v.anaUser, TenantID: v.tenant}
	pubErr := make(chan error, 1)
	viewErr := make(chan error, 1)
	viewRes := make(chan elections.Result, 1)

	go func() { pubErr <- st.PublishDue(ctx) }()
	go func() {
		r, err := st.ViewResult(ctx, ana, v.election)
		viewRes <- r
		viewErr <- err
	}()

	<-entered
	neverDone := make(chan struct{})
	waitFor(t, ctx, "transactionid", "FOR UPDATE", neverDone)
	close(release)

	if err := <-pubErr; err != nil {
		t.Fatalf("PublishDue = %v, want nil", err)
	}
	if err := <-viewErr; err != nil {
		t.Fatalf("ViewResult = %v, want nil", err)
	}
	r := <-viewRes
	if r.Outcome != elections.OutcomeWinner || r.Winner == nil || r.Winner.ID != v.azul {
		t.Fatalf("ViewResult = %+v, want winner %s", r, v.azul)
	}
	if calls.Load() != 1 {
		t.Fatalf("handOver calls = %d, want 1", calls.Load())
	}

	wantBoard := []string{"position:" + v.carla + ":Presidente", "position:" + dana + ":Vocal"}
	slices.Sort(wantBoard)
	got := readBoardState(t, ctx, v.tenant, v.election)
	if !slices.Equal(got.board, wantBoard) || !got.published || got.winner != v.azul || !got.ended {
		t.Fatalf("after concurrent publish = %+v, want board %v published with %s", got, wantBoard, v.azul)
	}
}

func TestPublishDueNoWinnerEndsCommissionWithoutChangingBoard(t *testing.T) {
	ctx := integration(t)
	cleanSchools(t, ctx)
	clk := &fakeClock{on2025(9, 0)}
	st := newStore(clk)
	v, _ := setupHandoverElection(t, ctx)

	if err := st.CastVote(ctx, v.tenant, v.election, v.ana, v.azul); err != nil {
		t.Fatal(err)
	}
	if err := st.CastVote(ctx, v.tenant, v.election, v.beto, v.roja); err != nil {
		t.Fatal(err)
	}
	clk.t = on2025(18, 0)
	before := readBoardState(t, ctx, v.tenant, v.election)

	if err := st.PublishDue(ctx); err != nil {
		t.Fatalf("PublishDue = %v, want nil", err)
	}
	got := readBoardState(t, ctx, v.tenant, v.election)
	if !slices.Equal(got.board, before.board) || !got.published || got.winner != "" || !got.ended {
		t.Fatalf("no-winner PublishDue = %+v, want board %v, published, no winner, commission ended", got, before.board)
	}
}

func TestPublishDueFailureLeavesBoardUnchangedAndRetriesWithSafeLogs(t *testing.T) {
	ctx := integration(t)
	cleanSchools(t, ctx)
	clk := &fakeClock{on2025(9, 0)}
	st := newStore(clk)
	vA, danaA := setupHandoverElection(t, ctx)
	if err := st.CastVote(ctx, vA.tenant, vA.election, vA.ana, vA.azul); err != nil {
		t.Fatal(err)
	}
	clk.t = on2025(18, 0)
	beforeA := readBoardState(t, ctx, vA.tenant, vA.election)

	fault := errors.New("secret Ana Acosta 45891234")
	elections.SetHandoverFault(st, func() error { return fault })
	t.Cleanup(func() { elections.SetHandoverFault(st, nil) })

	if err := st.PublishDue(ctx); !errors.Is(err, fault) {
		t.Fatalf("PublishDue with fault = %v, want %v", err, fault)
	}
	afterFail := readBoardState(t, ctx, vA.tenant, vA.election)
	if !slices.Equal(afterFail.board, beforeA.board) || afterFail.published || afterFail.winner != "" || afterFail.ended {
		t.Fatalf("after failed PublishDue = %+v, want %+v", afterFail, beforeA)
	}

	var attempts atomic.Int32
	elections.SetHandoverFault(st, func() error {
		if attempts.Add(1) == 1 {
			return fault
		}
		return nil
	})

	var logs syncBuffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
	t.Cleanup(func() { slog.SetDefault(prev) })

	bgCtx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		st.PublishDueEvery(bgCtx, 15*time.Millisecond)
	}()

	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if readBoardState(t, ctx, vA.tenant, vA.election).published {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	cancel()
	<-done

	wantBoard := []string{"position:" + vA.carla + ":Presidente", "position:" + danaA + ":Vocal"}
	slices.Sort(wantBoard)
	got := readBoardState(t, ctx, vA.tenant, vA.election)
	if !slices.Equal(got.board, wantBoard) || !got.published || got.winner != vA.azul || !got.ended {
		t.Fatalf("after retry = %+v, want board %v published with %s", got, wantBoard, vA.azul)
	}

	logged := logs.String()
	for _, want := range []string{"tenant_id=" + vA.tenant, "sqlstate=none", "checked=1", "failed=1"} {
		if !strings.Contains(logged, want) {
			t.Fatalf("logs %q missing %q", logged, want)
		}
	}
	for _, forbidden := range []string{"Ana Acosta", "45891234", "secret"} {
		if strings.Contains(logged, forbidden) {
			t.Fatalf("logs %q leaked %q", logged, forbidden)
		}
	}
}

func TestPublishDueEveryPublishesAndStopsOnCancel(t *testing.T) {
	ctx := integration(t)
	cleanSchools(t, ctx)
	clk := &fakeClock{on2025(9, 0)}
	st := newStore(clk)
	v, dana := setupHandoverElection(t, ctx)
	if err := st.CastVote(ctx, v.tenant, v.election, v.ana, v.azul); err != nil {
		t.Fatal(err)
	}
	clk.t = on2025(18, 0)

	bgCtx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		st.PublishDueEvery(bgCtx, 15*time.Millisecond)
	}()

	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if readBoardState(t, ctx, v.tenant, v.election).published {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	cancel()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("PublishDueEvery did not stop on context cancel")
	}

	wantBoard := []string{"position:" + v.carla + ":Presidente", "position:" + dana + ":Vocal"}
	slices.Sort(wantBoard)
	got := readBoardState(t, ctx, v.tenant, v.election)
	if !slices.Equal(got.board, wantBoard) || !got.published || got.winner != v.azul || !got.ended {
		t.Fatalf("after ticker = %+v, want board %v published with %s", got, wantBoard, v.azul)
	}
}

func TestPublishDueCounts5000BallotsUnderLock(t *testing.T) {
	ctx := integration(t)
	cleanSchools(t, ctx)
	clk := &fakeClock{on2025(18, 0)}
	st := newStore(clk)
	v, dana := setupHandoverElection(t, ctx)

	if _, err := tdb.Super.Exec(ctx, `
		INSERT INTO roster_members (tenant_id, full_name, document_number)
		SELECT $1, 'Estudiante ' || g::text, 'bulk-' || g::text
		FROM generate_series(1, 4996) g`, v.tenant); err != nil {
		t.Fatal(err)
	}
	if _, err := tdb.Super.Exec(ctx, `
		INSERT INTO election_electorates (tenant_id, election_id, size) VALUES ($1, $2, 5000)`,
		v.tenant, v.election); err != nil {
		t.Fatal(err)
	}
	if _, err := tdb.Super.Exec(ctx, `
		INSERT INTO election_electorate_members (tenant_id, election_id, roster_member_id)
		SELECT $1, $2, id FROM roster_members WHERE tenant_id = $1`,
		v.tenant, v.election); err != nil {
		t.Fatal(err)
	}
	if _, err := tdb.Super.Exec(ctx, `
		INSERT INTO election_voters (tenant_id, election_id, roster_member_id)
		SELECT $1, $2, roster_member_id FROM election_electorate_members WHERE tenant_id = $1 AND election_id = $2`,
		v.tenant, v.election); err != nil {
		t.Fatal(err)
	}
	if _, err := tdb.Super.Exec(ctx, `
		INSERT INTO election_ballot_pending (tenant_id, election_id, list_id)
		SELECT $1, $2, CASE WHEN g <= 2600 THEN $3::uuid WHEN g <= 4700 THEN $4::uuid ELSE NULL END
		FROM generate_series(1, 5000) g`,
		v.tenant, v.election, v.azul, v.roja); err != nil {
		t.Fatal(err)
	}

	var timings []elections.ResultTiming
	elections.SetResultTimingHook(st, func(rt elections.ResultTiming) {
		timings = append(timings, rt)
	})
	t.Cleanup(func() { elections.SetResultTimingHook(st, nil) })

	pubStart := time.Now()
	err := st.PublishDue(ctx)
	pubEnd := time.Now()
	publishElapsed := pubEnd.Sub(pubStart)
	elections.SetResultTimingHook(st, nil)
	if err != nil {
		t.Fatalf("PublishDue = %v, want nil", err)
	}
	if len(timings) != 1 {
		t.Fatalf("result timings count = %d, want 1", len(timings))
	}
	rt := timings[0]
	lockToCommit := pubEnd.Sub(rt.LockAcquired)
	if rt.Moved != 5000 {
		t.Fatalf("flushed ballots = %d, want 5000", rt.Moved)
	}
	if rt.Flush <= 0 || rt.Count <= 0 || rt.Publish <= 0 || rt.UnderLock <= 0 {
		t.Fatalf("non-positive timing phase: %+v", rt)
	}
	if rt.UnderLock < rt.Flush+rt.Electorate+rt.Count+rt.Publish {
		t.Fatalf("UnderLock %s < sum of phases %s", rt.UnderLock, rt.Flush+rt.Electorate+rt.Count+rt.Publish)
	}
	if lockToCommit < rt.UnderLock || publishElapsed < lockToCommit {
		t.Fatalf("invalid timing nesting: publish=%s lock_to_commit=%s under_lock=%s", publishElapsed, lockToCommit, rt.UnderLock)
	}

	wantVotes := storedVotes{electorates: 1, members: 5000, voters: 5000, pending: 0, box: 5000}
	if got := votesOf(t, ctx, v.tenant); got != wantVotes {
		t.Fatalf("votesOf = %+v, want %+v", got, wantVotes)
	}
	wantBoard := []string{"position:" + v.carla + ":Presidente", "position:" + dana + ":Vocal"}
	slices.Sort(wantBoard)
	got := readBoardState(t, ctx, v.tenant, v.election)
	if !slices.Equal(got.board, wantBoard) || !got.published || got.winner != v.azul || !got.ended {
		t.Fatalf("after PublishDue = %+v, want board %v published with %s", got, wantBoard, v.azul)
	}

	ana := auth.Session{UserID: v.anaUser, TenantID: v.tenant}
	res, err := st.ViewResult(ctx, ana, v.election)
	if err != nil {
		t.Fatalf("ViewResult = %v", err)
	}
	if res.Outcome != elections.OutcomeWinner || res.Winner == nil || res.Winner.ID != v.azul ||
		res.Voted != 5000 || res.Electorate != 5000 || res.Blank != 300 ||
		len(res.Lists) != 2 || res.Lists[0].Votes != 2600 || res.Lists[1].Votes != 2100 {
		t.Fatalf("ViewResult = %+v, want 2600/2100/300 out of 5000", res)
	}

	t.Logf("5000-ballot under-lock: count=%s flush=%s electorate=%s publish=%s under_lock=%s lock_to_commit=%s publish_due=%s",
		rt.Count, rt.Flush, rt.Electorate, rt.Publish, rt.UnderLock, lockToCommit, publishElapsed)
}
