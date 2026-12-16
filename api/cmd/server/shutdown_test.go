package main

import (
	"context"
	"encoding/base64"
	"io"
	"net"
	"net/http"
	"net/netip"
	"reflect"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/GagaismoTuc/centro-estudiantes-tuc/api/internal/testdb"
)

func TestParseTrustedProxies(t *testing.T) {
	got, err := parseTrustedProxies(" 10.0.0.0/8, 192.168.1.10/32 ,fd00::/8")
	want := []netip.Prefix{netip.MustParsePrefix("10.0.0.0/8"), netip.MustParsePrefix("192.168.1.10/32"), netip.MustParsePrefix("fd00::/8")}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("parseTrustedProxies = %v, %v; want %v", got, err, want)
	}
	if got, err := parseTrustedProxies(""); err != nil || len(got) != 0 {
		t.Fatalf("empty: %v, %v; want none", got, err)
	}
	for _, in := range []string{"10.0.0.1", "10.0.0.0/33", "10.0.0.0/8,", "proxy.local/32", "10.0.0.5/8"} {
		if _, err := parseTrustedProxies(in); err == nil {
			t.Errorf("parseTrustedProxies(%q) = nil error, want error", in)
		}
	}
}

// An IPv4-mapped IPv6 prefix never matches: client addresses are unmapped before the check, so such
// an entry would silently trust nothing. It is refused at startup.
func TestParseTrustedProxiesRejectsIPv4MappedPrefixes(t *testing.T) {
	const want = "TRUSTED_PROXIES must list IPv4 proxies as plain IPv4 CIDRs, not IPv4-mapped IPv6 (::ffff:…)"
	for _, in := range []string{"::ffff:10.0.0.0/104", "10.0.0.0/8, ::ffff:192.168.1.10/128"} {
		if _, err := parseTrustedProxies(in); err == nil || err.Error() != want {
			t.Errorf("parseTrustedProxies(%q) = %v, want %q", in, err, want)
		}
	}
}

// Docker sends SIGKILL stop_grace_period after SIGTERM (the README asks for 30 s): shutting down
// HTTP and draining mail must fit inside it with margin.
func TestShutdownBudgetFitsTheStopGracePeriod(t *testing.T) {
	if shutdownTimeout != 15*time.Second || drainTimeout != 10*time.Second || shutdownTimeout+drainTimeout > 25*time.Second {
		t.Fatalf("shutdown %s + drain %s; want 15 s + 10 s (at most 25 s)", shutdownTimeout, drainTimeout)
	}
}

func TestRunRefusesToStartWithInvalidTrustedProxies(t *testing.T) {
	const want = "TRUSTED_PROXIES must be a comma-separated list of CIDRs, e.g. 10.0.0.0/8,192.168.1.10/32"
	key := base64.StdEncoding.EncodeToString(make([]byte, 32))
	env := map[string]string{
		"DATABASE_URL":         "postgres://nobody@127.0.0.1:1/none",
		"MIGRATE_DATABASE_URL": "postgres://nobody@127.0.0.1:1/none",
		"ACCESS_CODE_KEY":      key,
		"TOTP_ENC_KEY":         key,
		"MAIL_DEV_DIR":         t.TempDir(),
		"APP_BASE_URL":         "https://ce.example",
		"TRUSTED_PROXIES":      "10.0.0.1",
	}
	if err := run(func(k string) string { return env[k] }); err == nil || err.Error() != want {
		t.Fatalf("run() = %v, want %q", err, want)
	}
}

// On shutdown the server finishes in-flight requests, then stops the background loop, then drains
// the mail queue, in that order.
func TestServeShutsDownGracefully(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	inFlight, release := make(chan struct{}), make(chan struct{})
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		close(inFlight)
		<-release
		_, _ = io.WriteString(w, "done")
	})}
	var order []string
	var bgStopped atomic.Bool
	ctx, cancel := context.WithCancel(context.Background())
	served := make(chan error)
	go func() {
		served <- serve(ctx, srv, ln,
			func(bg context.Context) { <-bg.Done(); bgStopped.Store(true) },
			func(context.Context) error {
				if !bgStopped.Load() {
					order = append(order, "drain before background stopped")
				}
				order = append(order, "drain")
				return nil
			})
	}()
	body := make(chan string)
	go func() {
		resp, err := http.Get("http://" + ln.Addr().String())
		if err != nil {
			body <- err.Error()
			return
		}
		b, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		body <- string(b)
	}()
	<-inFlight
	cancel()
	select {
	case err := <-served:
		t.Fatalf("serve returned %v with a request in flight", err)
	case <-time.After(100 * time.Millisecond):
	}
	close(release)
	if got := <-body; got != "done" {
		t.Fatalf("in-flight response = %q, want done", got)
	}
	if err := <-served; err != nil {
		t.Fatalf("serve = %v, want nil", err)
	}
	if !reflect.DeepEqual(order, []string{"drain"}) {
		t.Fatalf("shutdown order = %q, want drain after the background loop stopped", order)
	}
}

func TestPublishIntervalIsThirtySeconds(t *testing.T) {
	if publishInterval != 30*time.Second {
		t.Fatalf("publishInterval = %s, want 30s", publishInterval)
	}
	if shutdownTimeout+drainTimeout > 25*time.Second {
		t.Fatalf("shutdown %s + drain %s; want at most 25s", shutdownTimeout, drainTimeout)
	}
}

func TestServeStopsAllBackgroundLoopsBeforeDrain(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	inFlight, release := make(chan struct{}), make(chan struct{})
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		close(inFlight)
		<-release
		_, _ = io.WriteString(w, "done")
	})}
	var order []string
	var sessionsStopped, electionsStopped atomic.Bool
	busyStarted := make(chan struct{})
	var busyOnce sync.Once
	ctx, cancel := context.WithCancel(context.Background())
	served := make(chan error, 1)
	go func() {
		served <- serve(ctx, srv, ln,
			func(bg context.Context) {
				runBackground(bg,
					func(c context.Context) { <-c.Done(); sessionsStopped.Store(true) },
					func(c context.Context) {
						tk := time.NewTicker(5 * time.Millisecond)
						defer tk.Stop()
						for {
							select {
							case <-c.Done():
								electionsStopped.Store(true)
								return
							case <-tk.C:
								busyOnce.Do(func() { close(busyStarted) })
								<-c.Done()
								electionsStopped.Store(true)
								return
							}
						}
					},
				)
			},
			func(context.Context) error {
				if !sessionsStopped.Load() || !electionsStopped.Load() {
					order = append(order, "drain before all background loops stopped")
				}
				order = append(order, "drain")
				return nil
			})
	}()
	body := make(chan string, 1)
	go func() {
		resp, err := http.Get("http://" + ln.Addr().String())
		if err != nil {
			body <- err.Error()
			return
		}
		b, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		body <- string(b)
	}()
	<-inFlight
	<-busyStarted
	shutdownStart := time.Now()
	cancel()
	select {
	case err := <-served:
		t.Fatalf("serve returned %v with a request in flight", err)
	case <-time.After(100 * time.Millisecond):
	}
	close(release)
	if got := <-body; got != "done" {
		t.Fatalf("in-flight response = %q, want done", got)
	}
	if err := <-served; err != nil {
		t.Fatalf("serve = %v, want nil", err)
	}
	if elapsed := time.Since(shutdownStart); elapsed > shutdownTimeout+drainTimeout {
		t.Fatalf("serve shutdown took %s, exceeds %s budget", elapsed, shutdownTimeout+drainTimeout)
	}
	if !reflect.DeepEqual(order, []string{"drain"}) {
		t.Fatalf("shutdown order = %q, want drain after all background loops stopped", order)
	}
}

func TestRunStartsElectionTickerAndStopsBusyTickWithinShutdownBudget(t *testing.T) {
	if testing.Short() {
		t.Skip("integration test: needs Docker; skipped with -short")
	}
	if publishInterval != 30*time.Second {
		t.Fatalf("publishInterval = %s, want 30s", publishInterval)
	}
	prevInterval := publishInterval
	publishInterval = 20 * time.Millisecond
	t.Cleanup(func() { publishInterval = prevInterval })

	ctx, cancelTest := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancelTest()

	env, stop, err := testdb.Start(ctx)
	if err != nil {
		t.Fatalf("testdb.Start: %v", err)
	}
	defer stop()

	const (
		schoolA = "00000000-0000-0000-0000-000000000001"
		schoolB = "00000000-0000-0000-0000-000000000002"
	)
	var commA, electionA, electionB string
	for _, s := range []struct {
		id         string
		name       string
		commOut    *string
		electionID *string
	}{
		{schoolA, "Escuela A", &commA, &electionA},
		{schoolB, "Escuela B", nil, &electionB},
	} {
		if _, err := env.Super.Exec(ctx, `INSERT INTO organizations (id, kind, name) VALUES ($1, 'school', $2)`, s.id, s.name); err != nil {
			t.Fatal(err)
		}
		var cid string
		if err := env.Super.QueryRow(ctx, `INSERT INTO electoral_commissions (tenant_id) VALUES ($1) RETURNING id::text`, s.id).Scan(&cid); err != nil {
			t.Fatal(err)
		}
		if s.commOut != nil {
			*s.commOut = cid
		}
		if err := env.Super.QueryRow(ctx, `
			INSERT INTO elections (tenant_id, commission_id, name, mode, submission_starts_at, submission_ends_at, starts_at, ends_at)
			VALUES ($1, $2, 'Elección', 'secret', now() - interval '4 hours', now() - interval '3 hours', now() - interval '2 hours', now() - interval '1 hour')
			RETURNING id::text`, s.id, cid).Scan(s.electionID); err != nil {
			t.Fatal(err)
		}
	}

	holdTx, err := env.Super.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := holdTx.Exec(ctx, `SELECT FROM elections WHERE tenant_id = $1 AND id = $2 FOR UPDATE`, schoolB, electionB); err != nil {
		_ = holdTx.Rollback(context.Background())
		t.Fatal(err)
	}

	key := base64.StdEncoding.EncodeToString(make([]byte, 32))
	envMap := map[string]string{
		"ADDR":                 "127.0.0.1:0",
		"DATABASE_URL":         env.AppDSN,
		"MIGRATE_DATABASE_URL": env.SuperDSN,
		"ACCESS_CODE_KEY":      key,
		"TOTP_ENC_KEY":         key,
		"MAIL_DEV_DIR":         t.TempDir(),
		"APP_BASE_URL":         "http://localhost:5173",
	}

	srvCtx, cancelSrv := context.WithCancel(context.Background())
	done := make(chan struct{})
	var runErr error
	go func() {
		defer close(done)
		runErr = runContext(srvCtx, func(k string) string { return envMap[k] })
	}()
	defer func() {
		cancelSrv()
		<-done
	}()
	defer func() {
		_ = holdTx.Rollback(context.Background())
	}()

	deadline := time.Now().Add(15 * time.Second)
	for {
		var waiting bool
		if err := env.Super.QueryRow(ctx, `
			SELECT EXISTS (
				SELECT FROM pg_locks l JOIN pg_stat_activity a ON a.pid = l.pid
				WHERE NOT l.granted AND l.locktype = 'transactionid' AND strpos(a.query, 'FOR UPDATE') > 0
			)`).Scan(&waiting); err != nil {
			t.Fatal(err)
		}
		if waiting {
			break
		}
		select {
		case <-done:
			t.Fatalf("runContext exited before ticker reached election lock: %v", runErr)
		case <-time.After(10 * time.Millisecond):
		}
		if time.Now().After(deadline) {
			t.Fatal("timed out waiting for server election ticker to block on locked election")
		}
	}

	var publishedA bool
	if err := env.Super.QueryRow(ctx, `SELECT published_at IS NOT NULL FROM elections WHERE tenant_id = $1 AND id = $2`, schoolA, electionA).Scan(&publishedA); err != nil {
		t.Fatal(err)
	}
	if !publishedA {
		t.Fatal("expected runContext election ticker to publish due election in schoolA before hitting lock on schoolB")
	}
	var commEndedA bool
	if err := env.Super.QueryRow(ctx, `SELECT ended_at IS NOT NULL FROM electoral_commissions WHERE tenant_id = $1 AND id = $2`, schoolA, commA).Scan(&commEndedA); err != nil {
		t.Fatal(err)
	}
	if !commEndedA {
		t.Fatal("expected schoolA commission mandate to end when ticker published electionA")
	}

	cancelAt := time.Now()
	cancelSrv()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("runContext did not stop busy election ticker within 10s")
	}
	elapsed := time.Since(cancelAt)
	if runErr != nil {
		t.Fatalf("runContext = %v, want nil", runErr)
	}
	if elapsed > shutdownTimeout+drainTimeout || elapsed > 5*time.Second {
		t.Fatalf("shutdown with busy election ticker took %s, want < 5s and within %s budget", elapsed, shutdownTimeout+drainTimeout)
	}

	if err := holdTx.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	var publishedB bool
	if err := env.Super.QueryRow(ctx, `SELECT published_at IS NOT NULL FROM elections WHERE tenant_id = $1 AND id = $2`, schoolB, electionB).Scan(&publishedB); err != nil {
		t.Fatal(err)
	}
	if publishedB {
		t.Fatal("schoolB election was published despite ticker shutdown while blocked")
	}
}
