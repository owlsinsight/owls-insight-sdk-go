package owls

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"
)

// WithResume against the conformance server (conformance/server.mjs on 127.0.0.1).
// The server here only plays the two events and records each handshake; what the
// real server replays is its own business. Each behaviour has a control.
//
// The cursor is kept as it is READ, so "the reader has taken everything sent so
// far off the socket" is waited for with a cursor event sent last, never a sleep.

func resumeStream(t *testing.T, srv *wsServer, opts ...StreamOption) *Stream {
	t.Helper()
	opts = append([]StreamOption{WithSubscription(Subscription{Sports: []string{"nba"}})}, opts...)
	s := newTestClient(t, srv.URL).Stream(opts...)
	s.t = fastTiming()
	return s
}

func emit(srv *wsServer, event string, payload any) {
	srv.control(map[string]any{"op": "emit", "event": event, "payload": payload})
}

func emitCursor(srv *wsServer, cursor string) {
	emit(srv, EventResumeCursor, map[string]any{"cursor": cursor})
}

// authOf returns the handshake auth of attempt i, decoded.
func authOf(t *testing.T, srv *wsServer, i int) map[string]any {
	t.Helper()
	st := srv.state()
	if len(st.Attempts) <= i {
		t.Fatalf("only %d attempts, want attempt %d", len(st.Attempts), i)
	}
	var m map[string]any
	if err := json.Unmarshal(st.Attempts[i].Auth, &m); err != nil {
		t.Fatalf("attempt %d auth %s: %v", i, st.Attempts[i].Auth, err)
	}
	return m
}

// lastAuth is the handshake auth of the newest attempt.
func lastAuth(t *testing.T, srv *wsServer) map[string]any {
	t.Helper()
	return authOf(t, srv, len(srv.state().Attempts)-1)
}

// dropAndReconnect drops the connection and waits for connection number n (1-based).
func dropAndReconnect(t *testing.T, srv *wsServer, s *Stream, n int) {
	t.Helper()
	srv.control(map[string]any{"op": "drop"})
	until(t, 5*time.Second, "the reconnect", func() bool {
		return len(srv.state().Connections) == n && s.Connected()
	})
}

func cursorIs(s *Stream, want string) func() bool {
	return func() bool { return s.ResumeCursor() == want }
}

func answer(status, cursor string) map[string]any {
	m := map[string]any{"status": status, "replayed": 0, "streams": []string{}, "reload": []any{}, "windowMs": 60000}
	if cursor != "" {
		m["cursor"] = cursor
	}
	return m
}

func pv[T any](p *T) T {
	var zero T
	if p == nil {
		return zero
	}
	return *p
}

// seen records, in delivery order, what Resuming read inside each handler.
type seen struct {
	mu  sync.Mutex
	log []string
}

func (r *seen) add(s *Stream, what string) {
	v := "false"
	if s.Resuming() {
		v = "true"
	}
	r.mu.Lock()
	r.log = append(r.log, what+"="+v)
	r.mu.Unlock()
}

func (r *seen) all() string { r.mu.Lock(); defer r.mu.Unlock(); return strings.Join(r.log, " ") }
func (r *seen) n() int      { r.mu.Lock(); defer r.mu.Unlock(); return len(r.log) }

// watch records connect, disconnect, the answer and "frame" events.
func watch(s *Stream) *seen {
	r := &seen{}
	s.On(EventConnect, func(json.RawMessage) { r.add(s, "connect") })
	s.On(EventDisconnect, func(json.RawMessage) { r.add(s, "disconnect") })
	s.On(EventResume, func(json.RawMessage) { r.add(s, "answer") })
	s.On("frame", func(json.RawMessage) { r.add(s, "frame") })
	return r
}

// gate blocks the delivery goroutine inside a "gate" handler until released.
func gate(t *testing.T, s *Stream) (entered <-chan struct{}, release func()) {
	t.Helper()
	block := make(chan struct{})
	in := make(chan struct{}, 8)
	s.On("gate", func(json.RawMessage) { in <- struct{}{}; <-block })
	var once sync.Once
	release = func() { once.Do(func() { close(block) }) }
	t.Cleanup(release)
	return in, release
}

func enter(t *testing.T, srv *wsServer, entered <-chan struct{}) {
	t.Helper()
	emit(srv, "gate", map[string]any{})
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("the gate handler never ran")
	}
}

func TestResumeFirstConnectAsksWithTrueAndReconnectsHandTheNewestCursorBack(t *testing.T) {
	srv := startWSServer(t, testPingInterval, testPingTimeout)
	s := resumeStream(t, srv, WithResume())
	runStream(t, s)
	until(t, 5*time.Second, "the stream to connect", s.Connected)

	if a := authOf(t, srv, 0); a["resume"] != true || a["sdk"] != SDKLabel || a["subscription"] == nil {
		t.Fatalf("first handshake auth = %v, want resume true beside sdk and subscription", a)
	}
	if s.ResumeCursor() != "" || s.Resuming() {
		t.Fatalf("before any event: cursor %q, resuming %v", s.ResumeCursor(), s.Resuming())
	}
	emit(srv, EventResume, answer("fresh", "r1.ep01.a"))
	until(t, 5*time.Second, "the answer's cursor", cursorIs(s, "r1.ep01.a"))
	emitCursor(srv, "r1.ep01.b")
	emitCursor(srv, "r1.ep01.c")
	until(t, 5*time.Second, "the newest cursor", cursorIs(s, "r1.ep01.c"))

	dropAndReconnect(t, srv, s, 2)
	if a := authOf(t, srv, 1); a["resume"] != "r1.ep01.c" {
		t.Fatalf("reconnect handshake resume = %v, want the newest cursor", a["resume"])
	}
	// No cursor arrived on the second connection: the one it had is handed back again.
	dropAndReconnect(t, srv, s, 3)
	if a := authOf(t, srv, 2); a["resume"] != "r1.ep01.c" {
		t.Fatalf("second reconnect handshake resume = %v", a["resume"])
	}
}

func TestResumeControlWithoutTheOptionNothingIsAskedKeptOrHandedBack(t *testing.T) {
	srv := startWSServer(t, testPingInterval, testPingTimeout)
	s := resumeStream(t, srv)
	got := make(chan string, 4)
	s.On(EventResumeCursor, func(raw json.RawMessage) { got <- string(raw) })
	runStream(t, s)
	until(t, 5*time.Second, "the stream to connect", s.Connected)
	if a := authOf(t, srv, 0); len(a) != 2 || a["resume"] != nil {
		t.Fatalf("handshake auth = %v, want only sdk and subscription", a)
	}
	emitCursor(srv, "r1.ep01.a")
	select {
	case raw := <-got: // it arrived, and still
		if !strings.Contains(raw, "r1.ep01.a") {
			t.Fatalf("handler got %s", raw)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the event never reached the handler")
	}
	if c := s.ResumeCursor(); c != "" { // nothing is kept
		t.Fatalf("cursor kept without WithResume: %q", c)
	}
	dropAndReconnect(t, srv, s, 2)
	if a := authOf(t, srv, 1); len(a) != 2 || a["resume"] != nil {
		t.Fatalf("reconnect auth = %v", a)
	}
	if s.Resuming() {
		t.Fatal("Resuming without WithResume")
	}
	// A resume answer the stream never asked for is an event like any other.
	answered := make(chan struct{}, 1)
	s.On(EventResume, func(json.RawMessage) { answered <- struct{}{} })
	emit(srv, EventResume, answer("resumed", "r1.ep01.b"))
	select {
	case <-answered:
	case <-time.After(5 * time.Second):
		t.Fatal("the resume event never reached the handler")
	}
	if c := s.ResumeCursor(); c != "" || s.Resuming() {
		t.Fatalf("after an unasked answer: cursor %q, resuming %v", c, s.Resuming())
	}
}

func TestResumeOnlyAShortStringIsKeptAsACursor(t *testing.T) {
	srv := startWSServer(t, testPingInterval, testPingTimeout)
	s := resumeStream(t, srv, WithResume())
	var mu sync.Mutex
	got := 0
	s.On(EventResumeCursor, func(json.RawMessage) { mu.Lock(); got++; mu.Unlock() })
	count := func() int { mu.Lock(); defer mu.Unlock(); return got }
	runStream(t, s)
	until(t, 5*time.Second, "the stream to connect", s.Connected)

	emitCursor(srv, "r1.ep01.good")
	bad := []any{
		map[string]any{"cursor": nil},
		map[string]any{"cursor": ""},
		map[string]any{"cursor": 7},
		map[string]any{"cursor": []string{"r1.ep01.x"}},
		map[string]any{"cursor": map[string]any{"cursor": "r1.ep01.x"}},
		map[string]any{"cursor": strings.Repeat("x", 65)},
		map[string]any{},
		"not-an-object",
	}
	for _, p := range bad {
		emit(srv, EventResumeCursor, p)
	}
	// Every one of them was read and given to the handler, and none was kept.
	until(t, 5*time.Second, "every event to reach the handler", func() bool { return count() == 1+len(bad) })
	if c := s.ResumeCursor(); c != "r1.ep01.good" {
		t.Fatalf("cursor = %q, want the one good value kept", c)
	}
	longest := strings.Repeat("y", 64) // the longest that is kept
	emitCursor(srv, longest)
	until(t, 5*time.Second, "the 64-character cursor", cursorIs(s, longest))
}

// A reconnect made while the stream holds no position asks with true again, is
// answered fresh, and is not Resuming: frames were missed and nothing was replayed.
func TestResumeAReconnectBeforeAnyCursorAsksWithTrueAgain(t *testing.T) {
	srv := startWSServer(t, testPingInterval, testPingTimeout)
	s := resumeStream(t, srv, WithResume())
	log := watch(s)
	runStream(t, s)
	until(t, 5*time.Second, "the stream to connect", s.Connected)
	emit(srv, EventResume, map[string]any{"status": "unavailable", "reason": "disabled", "replayed": 0, "streams": []string{}, "reload": []any{}, "windowMs": 60000})
	until(t, 5*time.Second, "the first answer", func() bool { return log.n() == 2 })

	dropAndReconnect(t, srv, s, 2)
	if a := authOf(t, srv, 1); a["resume"] != true {
		t.Fatalf("reconnect without a cursor: handshake resume = %v, want true", a["resume"])
	}
	emit(srv, "frame", map[string]any{})
	emit(srv, EventResume, answer("fresh", "r1.ep01.a"))
	until(t, 5*time.Second, "the second answer", func() bool { return log.n() == 6 })
	if got, want := log.all(), "connect=false answer=false disconnect=false connect=false frame=false answer=false"; got != want {
		t.Fatalf("Resuming inside the handlers:\n got %s\nwant %s", got, want)
	}
	if c := s.ResumeCursor(); c != "r1.ep01.a" {
		t.Fatalf("cursor = %q", c)
	}
}

func TestResumingFromTheConnectEventUntilTheAnswerReachesTheHandlers(t *testing.T) {
	srv := startWSServer(t, testPingInterval, testPingTimeout)
	s := resumeStream(t, srv, WithResume())
	log := watch(s)
	var mu sync.Mutex
	var answers []*ResumeResult
	s.OnResume(func(r *ResumeResult, err error) {
		mu.Lock()
		defer mu.Unlock()
		if err != nil {
			t.Errorf("decode: %v", err)
		}
		answers = append(answers, r)
	})
	runStream(t, s)
	until(t, 5*time.Second, "the stream to connect", s.Connected)
	emit(srv, "frame", map[string]any{})
	emit(srv, EventResume, answer("fresh", "r1.ep01.a"))
	until(t, 5*time.Second, "the first answer", func() bool { return log.n() == 3 })
	if s.Resuming() {
		t.Fatal("Resuming on a first connect")
	}

	dropAndReconnect(t, srv, s, 2)
	emit(srv, "frame", map[string]any{}) // one the server sends again
	// An answer without a cursor (unavailable) ends Resuming and keeps the cursor.
	emit(srv, EventResume, map[string]any{"status": "unavailable", "reason": "disabled", "replayed": 0, "streams": []string{}, "reload": []any{}, "windowMs": 60000})
	emit(srv, "frame", map[string]any{}) // live again
	until(t, 5*time.Second, "the second answer", func() bool { return log.n() == 8 })
	if s.Resuming() || s.ResumeCursor() != "r1.ep01.a" {
		t.Fatalf("after unavailable: resuming %v, cursor %q", s.Resuming(), s.ResumeCursor())
	}

	dropAndReconnect(t, srv, s, 3)
	if a := authOf(t, srv, 2); a["resume"] != "r1.ep01.a" {
		t.Fatalf("third handshake resume = %v", a["resume"])
	}
	emit(srv, EventResume, map[string]any{"status": "partial", "replayed": 12, "streams": []string{"scores:nba"},
		"reload": []any{map[string]any{"stream": "v2:kalshi:nba:*", "reason": "not-replayable"}}, "windowMs": 60000, "cursor": "r1.ep01.b", "later": 1})
	// The decoding handler runs after the recording one: wait for it, not for the log.
	until(t, 5*time.Second, "the third answer", func() bool { mu.Lock(); defer mu.Unlock(); return len(answers) == 3 })

	want := "connect=false frame=false answer=false" +
		" disconnect=false connect=true frame=true answer=false frame=false" +
		" disconnect=false connect=true answer=false"
	if got := log.all(); got != want {
		t.Fatalf("Resuming inside the handlers:\n got %s\nwant %s", got, want)
	}
	mu.Lock()
	defer mu.Unlock()
	last := answers[2]
	if pv(last.Status) != ResumeStatusPartial || pv(last.Replayed) != 12 || pv(last.WindowMs) != 60000 || pv(last.Cursor) != "r1.ep01.b" ||
		len(last.Streams) != 1 || last.Streams[0] != "scores:nba" || last.Reason != nil ||
		len(last.Reload) != 1 || pv(last.Reload[0].Stream) != "v2:kalshi:nba:*" || pv(last.Reload[0].Reason) != ResumeReasonNotReplayable {
		t.Errorf("decoded answer = %+v", last)
	}
	if pv(answers[1].Status) != ResumeStatusUnavailable || pv(answers[1].Reason) != ResumeReasonDisabled || answers[1].Cursor != nil {
		t.Errorf("decoded unavailable answer = %+v", answers[1])
	}
}

// Frames the server sent again and that are still queued when their connection
// drops before answering are given to the handlers with Resuming true, although
// the stream is not connected by then. Resuming ends at that connection's
// disconnect event.
func TestResumingStaysTrueForFramesQueuedWhenTheConnectionDropsBeforeItsAnswer(t *testing.T) {
	srv := startWSServer(t, testPingInterval, testPingTimeout)
	s := resumeStream(t, srv, WithResume())
	s.t.refusalDelays = []time.Duration{500 * time.Millisecond}
	s.t.retryWindow = 2 * time.Second
	log := watch(s)
	entered, release := gate(t, s)
	runStream(t, s)
	until(t, 5*time.Second, "the stream to connect", s.Connected)
	emit(srv, "frame", map[string]any{}) // CONTROL: a frame of a connection that handed nothing in
	emitCursor(srv, "r1.ep01.a")
	until(t, 5*time.Second, "the cursor", cursorIs(s, "r1.ep01.a"))

	dropAndReconnect(t, srv, s, 2) // connection 2 handed the cursor back
	enter(t, srv, entered)
	emit(srv, "frame", map[string]any{})
	emit(srv, "frame", map[string]any{})
	emitCursor(srv, "r1.ep01.read") // read: the two frames are queued behind the gate
	until(t, 5*time.Second, "the reader to queue the frames", cursorIs(s, "r1.ep01.read"))

	// The connection drops before its answer, and every reconnect is refused until admitted below.
	srv.control(map[string]any{"op": "refuse", "count": -1, "message": "busy", "data": map[string]any{"code": "INTERNAL", "retryable": true}})
	srv.control(map[string]any{"op": "drop"})
	until(t, 5*time.Second, "the stream to notice the drop", func() bool { return !s.Connected() })
	if !s.Resuming() {
		t.Fatal("Resuming turned false while frames sent again were still waiting for the handlers")
	}
	release()
	until(t, 5*time.Second, "the queued frames and the disconnect", func() bool { return log.n() == 7 })
	want := "connect=false frame=false disconnect=false connect=true frame=true frame=true disconnect=false"
	if got := log.all(); got != want {
		t.Fatalf("Resuming inside the handlers:\n got %s\nwant %s", got, want)
	}
	if s.Resuming() {
		t.Fatal("Resuming after the dropped connection's disconnect, with nothing connected")
	}
	srv.control(map[string]any{"op": "admit"})
	until(t, 15*time.Second, "the admitted reconnect", func() bool { return len(srv.state().Connections) == 3 && s.Connected() })
	if a := lastAuth(t, srv); a["resume"] != "r1.ep01.read" {
		t.Fatalf("admitted handshake resume = %v", a["resume"])
	}
	until(t, 5*time.Second, "the third connect event", func() bool { return log.n() == 8 })
	if !strings.HasSuffix(log.all(), " connect=true") || !s.Resuming() {
		t.Fatalf("not Resuming once connected again: %s", log.all())
	}
}

// An answer that was read but still waits behind a busy handler does not start
// the 30-second clock: the frames queued before it are still ones sent again.
func TestResumingStaysTrueWhileAnAnswerAlreadyReadWaitsBehindTheHandlers(t *testing.T) {
	srv := startWSServer(t, testPingInterval, testPingTimeout)
	s := resumeStream(t, srv, WithResume())
	log := watch(s)
	entered, release := gate(t, s)
	runStream(t, s)
	until(t, 5*time.Second, "the stream to connect", s.Connected)
	emitCursor(srv, "r1.ep01.a")
	until(t, 5*time.Second, "the cursor", cursorIs(s, "r1.ep01.a"))

	dropAndReconnect(t, srv, s, 2)
	enter(t, srv, entered)
	emit(srv, "frame", map[string]any{})
	emit(srv, EventResume, answer("resumed", "r1.ep01.b"))
	until(t, 5*time.Second, "the reader to take the answer", cursorIs(s, "r1.ep01.b"))
	s.mu.Lock()
	s.waitingSince = time.Now().Add(-resumingMax - time.Second) // the handlers have been busy for 31 seconds
	s.mu.Unlock()
	if !s.Resuming() {
		t.Fatal("Resuming gave up although the answer was read and is waiting its turn")
	}
	release()
	until(t, 5*time.Second, "the frame and the answer", func() bool { return log.n() == 5 })
	if got, want := log.all(), "connect=false disconnect=false connect=true frame=true answer=false"; got != want {
		t.Fatalf("Resuming inside the handlers:\n got %s\nwant %s", got, want)
	}
}

func TestResumingGivesUpAfterThirtySecondsWithoutAnAnswerOnAnOpenConnection(t *testing.T) {
	srv := startWSServer(t, testPingInterval, testPingTimeout)
	s := resumeStream(t, srv, WithResume())
	log := watch(s)
	runStream(t, s)
	until(t, 5*time.Second, "the stream to connect", s.Connected)
	emitCursor(srv, "r1.ep01.a")
	until(t, 5*time.Second, "the cursor", cursorIs(s, "r1.ep01.a"))
	dropAndReconnect(t, srv, s, 2)
	until(t, 5*time.Second, "the second connect event", func() bool { return log.n() == 3 })
	if !s.Resuming() {
		t.Fatal("not Resuming after the reconnect")
	}
	s.mu.Lock()
	s.waitingSince = time.Now().Add(-resumingMax + 2*time.Second)
	s.mu.Unlock()
	if !s.Resuming() {
		t.Fatal("Resuming ended before 30 seconds")
	}
	s.mu.Lock()
	s.waitingSince = time.Now().Add(-resumingMax)
	s.mu.Unlock()
	if s.Resuming() {
		t.Fatal("Resuming still true 30 seconds after the connection opened without an answer")
	}
	// Given up for good: an answer that still comes does not turn it back on for
	// the frames after it.
	s.mu.Lock()
	s.waitingSince = time.Now()
	s.mu.Unlock()
	if s.Resuming() {
		t.Fatal("Resuming came back after it gave up")
	}
	emit(srv, "frame", map[string]any{})
	emit(srv, EventResume, answer("resumed", "r1.ep01.b"))
	until(t, 5*time.Second, "the late answer", func() bool { return log.n() == 5 })
	if got, want := log.all(), "connect=false disconnect=false connect=true frame=false answer=false"; got != want {
		t.Fatalf("Resuming inside the handlers:\n got %s\nwant %s", got, want)
	}
}

// Inside one Run every event read is delivered, so a reconnect hands back the
// position READ last: the events still queued behind a slow handler arrive once,
// from the queue, and are not asked for again.
func TestResumeWithinARunHandsBackThePositionReadAndTheQueuedEventsStillArrive(t *testing.T) {
	srv := startWSServer(t, testPingInterval, testPingTimeout)
	s := resumeStream(t, srv, WithResume())
	entered, release := gate(t, s)
	var mu sync.Mutex
	var order []string
	note := func(what string) func(json.RawMessage) {
		return func(json.RawMessage) { mu.Lock(); order = append(order, what); mu.Unlock() }
	}
	s.On("marker", note("marker"))
	s.On(EventDisconnect, note("disconnect"))
	s.On(EventConnect, note("connect"))
	got := func() string { mu.Lock(); defer mu.Unlock(); return strings.Join(order, " ") }
	runStream(t, s)
	until(t, 5*time.Second, "the stream to connect", s.Connected)

	emitCursor(srv, "r1.ep01.delivered")
	until(t, 5*time.Second, "the first cursor", cursorIs(s, "r1.ep01.delivered"))
	enter(t, srv, entered)
	emit(srv, "marker", map[string]any{})
	emitCursor(srv, "r1.ep01.queued") // read by the stream, queued behind the blocked handler
	until(t, 5*time.Second, "the reader to take the queued cursor", cursorIs(s, "r1.ep01.queued"))
	if got() != "connect" {
		t.Fatalf("the marker was delivered past the blocked handler: %q", got())
	}

	srv.control(map[string]any{"op": "drop"})
	until(t, 5*time.Second, "the reconnect", func() bool { return len(srv.state().Connections) == 2 })
	if a := authOf(t, srv, 1); a["resume"] != "r1.ep01.queued" {
		t.Fatalf("handshake resume = %v, want the position read last (an older one makes the server send the queued events a second time)", a["resume"])
	}
	release()
	until(t, 5*time.Second, "the queued marker, then the reconnect", func() bool { return got() == "connect marker disconnect connect" })
}

// Ending Run's context drops the events still queued, so the position read last
// is past events the handlers never got: it is forgotten, and the next Run asks
// with true and is not Resuming.
func TestResumeEndingTheContextForgetsThePositionAndTheNextRunAsksWithTrue(t *testing.T) {
	srv := startWSServer(t, testPingInterval, testPingTimeout)
	s := resumeStream(t, srv, WithResume())
	log := watch(s)
	entered, release := gate(t, s)
	dropped := make(chan struct{}, 1)
	s.On("marker", func(json.RawMessage) { dropped <- struct{}{} })
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- s.Run(ctx) }()
	until(t, 5*time.Second, "the stream to connect", s.Connected)
	emitCursor(srv, "r1.ep01.a")
	until(t, 5*time.Second, "the cursor", cursorIs(s, "r1.ep01.a"))
	enter(t, srv, entered)
	emit(srv, "marker", map[string]any{})
	emitCursor(srv, "r1.ep01.past") // past the marker, which will be dropped
	until(t, 5*time.Second, "the reader to take both", cursorIs(s, "r1.ep01.past"))
	cancel()
	release()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("Run returned %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("Run did not return")
	}
	select {
	case <-dropped:
		t.Fatal("the queued marker was delivered after the context ended: this test no longer shows a dropped event")
	default:
	}
	if c := s.ResumeCursor(); c != "" {
		t.Fatalf("cursor after the context ended = %q, want none (it is past the dropped marker)", c)
	}

	runStream(t, s)
	until(t, 5*time.Second, "the second Run to connect", func() bool { return len(srv.state().Connections) == 2 && s.Connected() })
	if a := authOf(t, srv, 1); a["resume"] != true {
		t.Fatalf("second Run's handshake resume = %v, want true", a["resume"])
	}
	until(t, 5*time.Second, "the second Run's connect event", func() bool { return log.n() == 2 })
	if got, want := log.all(), "connect=false connect=false"; got != want || s.Resuming() {
		t.Fatalf("Resuming on the second Run: %s (now %v), want %s", got, s.Resuming(), want)
	}
}

// Resuming is about the events a Run is giving the handlers: once Run has
// returned it is false, whatever the last connection was waiting for.
func TestResumingIsFalseOnceRunHasReturned(t *testing.T) {
	srv := startWSServer(t, testPingInterval, testPingTimeout)
	s := resumeStream(t, srv, WithResume())
	log := watch(s)
	run := runStream(t, s)
	until(t, 5*time.Second, "the stream to connect", s.Connected)
	emitCursor(srv, "r1.ep01.a")
	until(t, 5*time.Second, "the cursor", cursorIs(s, "r1.ep01.a"))
	dropAndReconnect(t, srv, s, 2)
	until(t, 5*time.Second, "the second connect event", func() bool { return log.n() == 3 })
	if !s.Resuming() { // CONTROL: it was true, with no answer yet
		t.Fatal("not Resuming after the reconnect")
	}
	run.stop()
	if s.Resuming() {
		t.Fatal("Resuming after Run returned")
	}
}

// A Run that returned by itself delivered everything it read first, so the
// position is kept and the next Run hands it back.
func TestResumePositionIsKeptWhenRunReturnsByItself(t *testing.T) {
	srv := startWSServer(t, testPingInterval, testPingTimeout)
	s := resumeStream(t, srv, WithResume())
	log := watch(s)
	delivered := make(chan struct{}, 1)
	s.On("marker", func(json.RawMessage) { delivered <- struct{}{} })
	first := runStream(t, s)
	until(t, 5*time.Second, "the stream to connect", s.Connected)
	emit(srv, "marker", map[string]any{})
	emitCursor(srv, "r1.ep01.a")
	srv.control(map[string]any{"op": "disconnect"}) // the server ends the stream
	err, ok := first.wait(10 * time.Second)
	if !ok || !errors.Is(err, ErrServerDisconnect) {
		t.Fatalf("Run returned %v (returned %v), want ErrServerDisconnect", err, ok)
	}
	select {
	case <-delivered:
	default:
		t.Fatal("Run returned by itself without delivering what it had read")
	}
	if c := s.ResumeCursor(); c != "r1.ep01.a" || s.Resuming() {
		t.Fatalf("after the Run: cursor %q, resuming %v", c, s.Resuming())
	}

	runStream(t, s)
	until(t, 5*time.Second, "the second Run to connect", func() bool { return len(srv.state().Connections) == 2 && s.Connected() })
	if a := authOf(t, srv, 1); a["resume"] != "r1.ep01.a" {
		t.Fatalf("second Run's handshake resume = %v, want the kept position", a["resume"])
	}
	until(t, 5*time.Second, "the second Run's connect event", func() bool { return log.n() == 3 })
	if got, want := log.all(), "connect=false disconnect=false connect=true"; got != want || !s.Resuming() {
		t.Fatalf("Resuming across the Runs: %s (now %v), want %s", got, s.Resuming(), want)
	}
}

// The events of an older connection reach the handlers before the next
// connection's, in order, and each connection's answer ends only its own
// Resuming.
func TestResumeAnOlderConnectionsEventsComeFirstThenTheNewerConnectionTurnsResumingOn(t *testing.T) {
	srv := startWSServer(t, testPingInterval, testPingTimeout)
	s := resumeStream(t, srv, WithResume())
	log := watch(s)
	entered, release := gate(t, s)
	runStream(t, s)
	until(t, 5*time.Second, "the stream to connect", s.Connected)
	emitCursor(srv, "r1.ep01.a")
	until(t, 5*time.Second, "the cursor", cursorIs(s, "r1.ep01.a"))

	dropAndReconnect(t, srv, s, 2) // connection 2 handed the cursor back
	enter(t, srv, entered)
	// Connection 2's answer is read and queued behind the blocked handler.
	emit(srv, EventResume, answer("resumed", "r1.ep01.b"))
	until(t, 5*time.Second, "the reader to take connection 2's answer", cursorIs(s, "r1.ep01.b"))
	dropAndReconnect(t, srv, s, 3) // connection 3 handed r1.ep01.b back
	if a := authOf(t, srv, 2); a["resume"] != "r1.ep01.b" {
		t.Fatalf("third handshake resume = %v", a["resume"])
	}
	emit(srv, "frame", map[string]any{}) // connection 3 sends one again
	emitCursor(srv, "r1.ep01.c")
	until(t, 5*time.Second, "the reader to take connection 3's frame", cursorIs(s, "r1.ep01.c"))
	if !s.Resuming() {
		t.Fatal("not Resuming while connection 2's events are still waiting for the handlers")
	}
	release()
	until(t, 5*time.Second, "connection 3's frame", func() bool { return log.n() == 7 })
	emit(srv, EventResume, map[string]any{"status": "reload", "reason": "window-exceeded", "replayed": 0, "streams": []string{}, "reload": []any{}, "windowMs": 60000})
	until(t, 5*time.Second, "connection 3's answer", func() bool { return log.n() == 8 })
	want := "connect=false disconnect=false connect=true answer=false disconnect=false connect=true frame=true answer=false"
	if got := log.all(); got != want {
		t.Fatalf("Resuming inside the handlers:\n got %s\nwant %s", got, want)
	}
}

func TestResumeEventsAreKnownAndTheResultDecodesLeniently(t *testing.T) {
	known := knownEvents()
	if !known[EventResume] || !known[EventResumeCursor] {
		t.Fatal("the resume events are not in knownEvents")
	}
	r, err := Decode[ResumeResult](json.RawMessage(`{"status":"reload","reason":"server-restarted","replayed":"many","streams":null,"windowMs":60000,"brand_new":{"x":1}}`))
	if err != nil {
		t.Fatal(err)
	}
	if pv(r.Status) != ResumeStatusReload || pv(r.Reason) != ResumeReasonServerRestarted || r.Replayed != nil || r.Streams != nil || r.Reload != nil || pv(r.WindowMs) != 60000 || r.Cursor != nil {
		t.Errorf("decoded = %+v", r)
	}
	c, err := Decode[ResumeCursor](json.RawMessage(`{"cursor":"r1.ep01.a"}`))
	if err != nil || pv(c.Cursor) != "r1.ep01.a" {
		t.Errorf("cursor decode = %+v, %v", c, err)
	}
}

// backdate moves the awaited answer's clock: the open connection has waited d longer.
func backdate(s *Stream, d time.Duration) {
	s.mu.Lock()
	s.waitingSince = s.waitingSince.Add(-d)
	s.mu.Unlock()
}

// The limit is judged when the answer is read, not when somebody calls Resuming:
// nobody does here before the late answer has been read.
func TestResumingALateAnswerComesTooLateWhetherOrNotAnyoneLooked(t *testing.T) {
	srv := startWSServer(t, testPingInterval, testPingTimeout)
	s := resumeStream(t, srv, WithResume())
	log := watch(s)
	entered, release := gate(t, s)
	runStream(t, s)
	until(t, 5*time.Second, "the stream to connect", s.Connected)
	emitCursor(srv, "r1.ep01.a")
	until(t, 5*time.Second, "the cursor", cursorIs(s, "r1.ep01.a"))
	dropAndReconnect(t, srv, s, 2)
	enter(t, srv, entered) // connect(2) was delivered: the handlers are held here
	backdate(s, resumingMax+time.Second)
	emit(srv, "frame", map[string]any{})
	emit(srv, EventResume, answer("resumed", "r1.ep01.b"))
	until(t, 5*time.Second, "the answer to be read", cursorIs(s, "r1.ep01.b"))
	release()
	until(t, 5*time.Second, "the late answer", func() bool { return log.n() == 5 })
	if got, want := log.all(), "connect=false disconnect=false connect=true frame=false answer=false"; got != want {
		t.Fatalf("Resuming inside the handlers:\n got %s\nwant %s", got, want)
	}
}

// The same when the limit passes while the connection's connect event is still
// queued behind the handlers: that event no longer turns Resuming on.
func TestResumingGivenUpBeforeItsConnectEventWasDeliveredStaysOff(t *testing.T) {
	srv := startWSServer(t, testPingInterval, testPingTimeout)
	s := resumeStream(t, srv, WithResume())
	log := watch(s)
	entered, release := gate(t, s)
	runStream(t, s)
	until(t, 5*time.Second, "the stream to connect", s.Connected)
	emitCursor(srv, "r1.ep01.a")
	until(t, 5*time.Second, "the cursor", cursorIs(s, "r1.ep01.a"))
	enter(t, srv, entered) // the handlers stop here, on connection 1
	dropAndReconnect(t, srv, s, 2)
	backdate(s, resumingMax+time.Second)
	emit(srv, "frame", map[string]any{})
	emit(srv, EventResume, answer("resumed", "r1.ep01.b"))
	until(t, 5*time.Second, "the answer to be read", cursorIs(s, "r1.ep01.b"))
	release()
	until(t, 5*time.Second, "the late answer", func() bool { return log.n() == 5 })
	if got, want := log.all(), "connect=false disconnect=false connect=false frame=false answer=false"; got != want {
		t.Fatalf("Resuming inside the handlers:\n got %s\nwant %s", got, want)
	}
}

// A connection that goes after the limit passed was given up on, although nobody
// called Resuming while it was open.
func TestResumingAConnectionThatDropsAfterTheLimitWasGivenUpOn(t *testing.T) {
	srv := startWSServer(t, testPingInterval, testPingTimeout)
	s := resumeStream(t, srv, WithResume())
	log := watch(s)
	entered, release := gate(t, s)
	runStream(t, s)
	until(t, 5*time.Second, "the stream to connect", s.Connected)
	emitCursor(srv, "r1.ep01.a")
	until(t, 5*time.Second, "the cursor", cursorIs(s, "r1.ep01.a"))
	dropAndReconnect(t, srv, s, 2)
	enter(t, srv, entered)
	emit(srv, "frame", map[string]any{})
	emitCursor(srv, "r1.ep01.read")
	until(t, 5*time.Second, "the reader", cursorIs(s, "r1.ep01.read"))
	backdate(s, resumingMax+time.Second)
	srv.control(map[string]any{"op": "refuse", "count": -1, "message": "busy", "data": map[string]any{"code": "INTERNAL", "retryable": true}})
	srv.control(map[string]any{"op": "drop"})
	until(t, 5*time.Second, "the drop", func() bool { return !s.Connected() })
	release()
	until(t, 5*time.Second, "the frame and the disconnect", func() bool { return log.n() == 5 })
	if got, want := log.all(), "connect=false disconnect=false connect=true frame=false disconnect=false"; got != want {
		t.Fatalf("Resuming inside the handlers:\n got %s\nwant %s", got, want)
	}
}

// The answer was SENT in time, but Run is waiting to hand events to handlers that
// are behind (the queue is full), so it is unread when 30 seconds have passed.
// That wait is the handlers': it is not counted.
func TestResumingTheLimitDoesNotRunWhileRunWaitsForHandlersThatAreBehind(t *testing.T) {
	// Long pings: Run is held handing an event over for part of this test, and answers none meanwhile.
	srv := startWSServer(t, 5*time.Second, 10*time.Second)
	s := resumeStream(t, srv, WithResume())
	log := watch(s)
	entered, release := gate(t, s)
	runStream(t, s)
	until(t, 5*time.Second, "the stream to connect", s.Connected)
	emitCursor(srv, "r1.ep01.a")
	until(t, 5*time.Second, "the cursor", cursorIs(s, "r1.ep01.a"))
	dropAndReconnect(t, srv, s, 2)
	enter(t, srv, entered) // connect(2) was delivered; the handlers are now busy
	for i := 0; i < s.queueSize-1; i++ {
		emit(srv, "frame", map[string]any{}) // frames the server sends again
	}
	emitCursor(srv, "r1.ep01.full") // the queue is full once this is read
	until(t, 10*time.Second, "the queue to fill", cursorIs(s, "r1.ep01.full"))
	emit(srv, "frame", map[string]any{})                   // Run waits to hand this one over
	emit(srv, EventResume, answer("resumed", "r1.ep01.b")) // sent, and cannot be read yet
	until(t, 5*time.Second, "Run to wait for the handlers", func() bool {
		s.mu.Lock()
		defer s.mu.Unlock()
		return !s.handingSince.IsZero()
	})
	// The handlers have been busy 31 seconds, and Run has waited for them all that time.
	s.mu.Lock()
	s.waitingSince = s.waitingSince.Add(-resumingMax - time.Second)
	s.handingSince = s.handingSince.Add(-resumingMax - time.Second)
	s.mu.Unlock()
	if !s.Resuming() {
		t.Fatal("gave up although the server had answered: the answer sits behind frames the handlers have not taken")
	}
	release()
	until(t, 10*time.Second, "everything to be delivered", func() bool { return log.n() == 3+s.queueSize+1 })
	all := log.all()
	if n := strings.Count(all, "frame=false"); n != 0 || !strings.HasSuffix(all, " frame=true answer=false") {
		t.Fatalf("%d frames sent again were given with Resuming false; the log ends %q", n, all[len(all)-40:])
	}
	// CONTROL: the same 31 seconds with Run free to read (it is, now) are a give-up.
	dropAndReconnect(t, srv, s, 3)
	until(t, 5*time.Second, "connect 3", func() bool { return strings.HasSuffix(log.all(), " connect=true") })
	backdate(s, resumingMax+time.Second)
	if s.Resuming() {
		t.Fatal("CONTROL: 31 seconds open and unanswered, with nothing in the way, is a give-up")
	}
}

// Run returned by itself (a server disconnect), but its context ended while the
// last queued events were still waiting on a handler: they are dropped, so the
// position read after them is forgotten.
func TestResumeTheContextEndingDuringTheLastDrainForgetsThePosition(t *testing.T) {
	srv := startWSServer(t, testPingInterval, testPingTimeout)
	s := resumeStream(t, srv, WithResume())
	entered, release := gate(t, s)
	delivered := make(chan struct{}, 1)
	s.On("marker", func(json.RawMessage) { delivered <- struct{}{} })
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- s.Run(ctx) }()
	until(t, 5*time.Second, "the stream to connect", s.Connected)
	enter(t, srv, entered)
	emit(srv, "marker", map[string]any{})
	emitCursor(srv, "r1.ep01.past")
	until(t, 5*time.Second, "the reader to take both", cursorIs(s, "r1.ep01.past"))
	srv.control(map[string]any{"op": "disconnect"})
	until(t, 5*time.Second, "serve to return", func() bool { return !s.Connected() })
	// Let Run reach its last drain. Without the pause the test still holds (a context
	// that ends earlier forgets the position too); with it, it is that drain that is tested.
	time.Sleep(750 * time.Millisecond)
	cancel()
	release()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("Run did not return")
	}
	select {
	case <-delivered:
		t.Fatal("the marker was delivered: the case was not reached")
	default:
	}
	if c := s.ResumeCursor(); c != "" {
		t.Fatalf("position %q kept although the marker read before it was dropped", c)
	}
}

// An ordinary event that happens to carry a top-level "cursor" is not a position.
func TestResumeOnlyTheTwoResumeEventsCarryAPosition(t *testing.T) {
	srv := startWSServer(t, testPingInterval, testPingTimeout)
	s := resumeStream(t, srv, WithResume())
	runStream(t, s)
	until(t, 5*time.Second, "the stream to connect", s.Connected)
	emitCursor(srv, "r1.ep01.a")
	emit(srv, "frame", map[string]any{"cursor": "not-a-position"})
	got := make(chan struct{}, 1)
	s.On("last", func(json.RawMessage) { got <- struct{}{} })
	emit(srv, "last", map[string]any{})
	select {
	case <-got:
	case <-time.After(5 * time.Second):
		t.Fatal("never delivered")
	}
	if c := s.ResumeCursor(); c != "r1.ep01.a" {
		t.Fatalf("position = %q, want the one the resume-cursor event carried", c)
	}
}

// A Run after one whose context ended starts without a position, and its
// connection is not a resuming one, although the last handshake before it was.
func TestResumeARunAfterTheContextEndedIsNotResuming(t *testing.T) {
	srv := startWSServer(t, testPingInterval, testPingTimeout)
	s := resumeStream(t, srv, WithResume())
	log := watch(s)
	first := runStream(t, s)
	until(t, 5*time.Second, "the stream to connect", s.Connected)
	emitCursor(srv, "r1.ep01.a")
	until(t, 5*time.Second, "the cursor", cursorIs(s, "r1.ep01.a"))
	dropAndReconnect(t, srv, s, 2) // this handshake handed the cursor back
	until(t, 5*time.Second, "connect 2", func() bool { return log.n() == 3 })
	first.stop() // the context ends: the position is forgotten
	runStream(t, s)
	until(t, 5*time.Second, "the second Run to connect", func() bool { return len(srv.state().Connections) == 3 && s.Connected() })
	if a := authOf(t, srv, 2); a["resume"] != true {
		t.Fatalf("handshake resume = %v", a["resume"])
	}
	until(t, 5*time.Second, "connect 3", func() bool { return log.n() == 4 })
	if got, want := log.all(), "connect=false disconnect=false connect=true connect=false"; got != want || s.Resuming() {
		t.Fatalf("%s (now %v), want %s", got, s.Resuming(), want)
	}
}

// The limit belongs to the open connection that is waiting: a connection that has
// gone has none, and a newer connection's wait does not end Resuming for an older
// connection's frames that are still queued.
func TestResumingTheLimitBelongsToTheOpenConnectionThatIsWaiting(t *testing.T) {
	srv := startWSServer(t, testPingInterval, testPingTimeout)
	s := resumeStream(t, srv, WithResume())
	s.t.refusalDelays = []time.Duration{500 * time.Millisecond}
	s.t.retryWindow = 2 * time.Second
	entered, release := gate(t, s)
	defer release()
	runStream(t, s)
	until(t, 5*time.Second, "the stream to connect", s.Connected)
	emitCursor(srv, "r1.ep01.a")
	until(t, 5*time.Second, "the cursor", cursorIs(s, "r1.ep01.a"))
	dropAndReconnect(t, srv, s, 2)
	enter(t, srv, entered) // connect(2) delivered, handlers busy
	emit(srv, "frame", map[string]any{})
	emitCursor(srv, "r1.ep01.b")
	until(t, 5*time.Second, "the reader", cursorIs(s, "r1.ep01.b"))
	// Connection 2 drops before answering, in time: no limit applies to it any more.
	srv.control(map[string]any{"op": "refuse", "count": -1, "message": "busy", "data": map[string]any{"code": "INTERNAL", "retryable": true}})
	srv.control(map[string]any{"op": "drop"})
	until(t, 5*time.Second, "the drop", func() bool { return !s.Connected() })
	backdate(s, resumingMax+time.Second)
	if !s.Resuming() {
		t.Fatal("gave up on a connection that has gone, with its frames still queued")
	}
	// Connection 3 opens, hands a cursor back and waits 31 seconds: the handlers are
	// still being given connection 2's frames.
	srv.control(map[string]any{"op": "admit"})
	until(t, 15*time.Second, "connection 3", func() bool { return len(srv.state().Connections) == 3 && s.Connected() })
	backdate(s, resumingMax+time.Second)
	if !s.Resuming() {
		t.Fatal("connection 3's wait ended Resuming for connection 2's queued frames")
	}
}

// A Run that could not connect at all (its first attempt was refused) returned by
// itself too. It dropped nothing, so the position is still there for the next Run.
func TestResumePositionIsKeptAcrossARunThatNeverConnected(t *testing.T) {
	srv := startWSServer(t, testPingInterval, testPingTimeout)
	s := resumeStream(t, srv, WithResume())
	s.t.refusalDelays = []time.Duration{200 * time.Millisecond}
	first := runStream(t, s)
	until(t, 5*time.Second, "the stream to connect", s.Connected)
	emitCursor(srv, "r1.ep01.a")
	until(t, 5*time.Second, "the cursor", cursorIs(s, "r1.ep01.a"))
	srv.control(map[string]any{"op": "disconnect"})
	if err, ok := first.wait(10 * time.Second); !ok || !errors.Is(err, ErrServerDisconnect) {
		t.Fatalf("the first Run returned %v (returned %v), want ErrServerDisconnect", err, ok)
	}

	srv.control(map[string]any{"op": "refuse", "count": 1, "message": "busy", "data": map[string]any{"code": "INTERNAL", "retryable": true}})
	second := runStream(t, s)
	err, ok := second.wait(10 * time.Second)
	var refusal *RefusalError
	if !ok || !errors.As(err, &refusal) {
		t.Fatalf("the second Run returned %v (returned %v), want the refusal", err, ok)
	}
	if c := s.ResumeCursor(); c != "r1.ep01.a" || s.Resuming() {
		t.Fatalf("after a Run that never connected: cursor %q, resuming %v", c, s.Resuming())
	}

	runStream(t, s)
	until(t, 10*time.Second, "the third Run to connect", func() bool { return len(srv.state().Connections) == 2 && s.Connected() })
	if a := lastAuth(t, srv); a["resume"] != "r1.ep01.a" {
		t.Fatalf("the third Run's handshake resume = %v, want the kept position", a["resume"])
	}
}

// Giving up is remembered for each connection by itself. Connection 2 is given up
// on while its connect event is still queued, and drops; connection 3 is given up
// on too. Neither connect event turns Resuming on.
func TestResumingEveryConnectionGivenUpOnBeforeItsConnectEventStaysOff(t *testing.T) {
	srv := startWSServer(t, testPingInterval, testPingTimeout)
	s := resumeStream(t, srv, WithResume())
	log := watch(s)
	entered, release := gate(t, s)
	runStream(t, s)
	until(t, 5*time.Second, "the stream to connect", s.Connected)
	emitCursor(srv, "r1.ep01.a")
	until(t, 5*time.Second, "the cursor", cursorIs(s, "r1.ep01.a"))
	enter(t, srv, entered) // the handlers stop here, on connection 1
	givenUp := func() int {
		s.mu.Lock()
		defer s.mu.Unlock()
		return len(s.givenUp)
	}

	dropAndReconnect(t, srv, s, 2) // connection 2 handed the cursor back; its connect event is queued
	backdate(s, resumingMax+time.Second)
	if s.Resuming() { // judged here: connection 2 is given up on
		t.Fatal("Resuming with the handlers still on connection 1")
	}
	if givenUp() != 1 {
		t.Fatal("CONTROL: connection 2 was not given up on")
	}
	dropAndReconnect(t, srv, s, 3) // connection 3 hands the same cursor back
	backdate(s, resumingMax+time.Second)
	if s.Resuming() { // judged here: connection 3 is given up on as well
		t.Fatal("Resuming with the handlers still on connection 1")
	}
	if givenUp() != 2 {
		t.Fatal("CONTROL: connection 3 was not given up on")
	}

	release()
	until(t, 5*time.Second, "both queued connections", func() bool { return log.n() == 5 })
	want := "connect=false disconnect=false connect=false disconnect=false connect=false"
	if got := log.all(); got != want {
		t.Fatalf("a connection that was given up on turned Resuming on at its connect event:\n got %s\nwant %s", got, want)
	}
	if givenUp() != 0 {
		t.Fatalf("%d give-ups are still remembered after their connect events were delivered", givenUp())
	}
	// CONTROL: the next connection, answered in time, is judged on its own.
	dropAndReconnect(t, srv, s, 4)
	until(t, 5*time.Second, "connect 4", func() bool { return strings.HasSuffix(log.all(), " connect=true") })
}

// A newer connection's give-up does not reach an older one. Connection 2 dropped in
// time with a frame queued and its connect event not delivered yet; connection 3 is
// then given up on. Connection 2's queued frames are still frames sent again.
func TestResumingANewerGiveUpLeavesAnOlderConnectionsQueuedFramesAlone(t *testing.T) {
	srv := startWSServer(t, testPingInterval, testPingTimeout)
	s := resumeStream(t, srv, WithResume())
	log := watch(s)
	entered, release := gate(t, s)
	runStream(t, s)
	until(t, 5*time.Second, "the stream to connect", s.Connected)
	emitCursor(srv, "r1.ep01.a")
	until(t, 5*time.Second, "the cursor", cursorIs(s, "r1.ep01.a"))
	enter(t, srv, entered) // the handlers stop here, on connection 1

	dropAndReconnect(t, srv, s, 2) // connection 2 handed the cursor back; its connect event is queued
	emit(srv, "frame", map[string]any{})
	emitCursor(srv, "r1.ep01.read")
	until(t, 5*time.Second, "the reader", cursorIs(s, "r1.ep01.read"))
	dropAndReconnect(t, srv, s, 3) // connection 2 went in time; connection 3 hands a cursor back
	backdate(s, resumingMax+time.Second)
	if s.Resuming() { // judges connection 3; the handlers are still on connection 1
		t.Fatal("Resuming with the handlers still on connection 1")
	}

	release()
	until(t, 5*time.Second, "the queued events", func() bool { return log.n() == 6 })
	want := "connect=false disconnect=false connect=true frame=true disconnect=false connect=false"
	if got := log.all(); got != want {
		t.Fatalf("connection 3's give-up reached connection 2's queued frames:\n got %s\nwant %s", got, want)
	}
}
