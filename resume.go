package owls

import (
	"encoding/json"
	"time"
)

// WithResume asks the server to continue the stream after a reconnect instead of
// starting over. The stream keeps the newest position the server sends
// (EventResumeCursor) and hands it back on every reconnect; the server then sends
// the frames the stream missed, as ordinary events, before live delivery goes on,
// and says what it did in one EventResume per connection (see [ResumeResult] and
// [Stream.OnResume]).
//
// Only ResumeStatusResumed means nothing was missed. On ResumeStatusPartial load
// the streams in ResumeResult.Reload again; on ResumeStatusFresh,
// ResumeStatusReload and ResumeStatusUnavailable load your state as on any
// connect.
//
// What is continued: pinnacle-realtime, scores-update, plays-update and most v2
// events, for up to 60 seconds; the busiest v2 books (FanDuel among them) for a
// shorter time. A stream whose missed frames no longer fit is listed in
// ResumeResult.Reload with the reason. ps3838-realtime, Kalshi, Polymarket, Hard
// Rock and the DraftKings live and board rooms are never continued: a partial or
// reload answer lists them in Reload. Outside resume altogether: odds-update, the
// props events and esports-update send a snapshot when you subscribe on a new
// connection, and prophetx-update, 1xbet-update and the esports realtime events
// are never sent again, so after any reconnect load those as on any connect.
//
// Replay is at least once, and in order within a stream: frames you received
// shortly before the drop can arrive again (usually the last second or two, at
// times more), then everything after them. A frame is either
// the whole state of what it names or a change you merge by id, so applying them
// in the order received ends in the right state. A frame that arrives before the
// EventResume of its connection can be up to ResumeResult.WindowMs old: act on
// prices after it ([Stream.Resuming] is true until then).
//
// The position lives as long as the context you give Run. Reconnects inside one
// Run hand it back. So does a Run started after one that returned by itself (an
// ErrServerDisconnect or a refusal): its events were all given to your handlers
// first, so keep the state you built from them, or use a new Stream to start
// over. Ending Run's context drops the events still queued, so it also forgets the
// position: the next Run is answered ResumeStatusFresh and you load your state.
//
// Resume continues a subscription the stream sent: give it one with
// WithSubscription, or call Subscribe right after it connects. A stream left on the
// server's default subscription is answered 5 seconds in and can be told to load
// everything again (ResumeStatusReload, ResumeReasonNoSubscription).
//
// While resume is switched off on our side the answer is
// ResumeStatusUnavailable, and everything else works as without it.
func WithResume() StreamOption {
	return func(s *Stream) { s.resume = true }
}

// ResumeResult.Status values. The server can add more.
const (
	// ResumeStatusFresh: the stream handed no position in, so there was nothing to
	// continue: a first connect, or a reconnect made before any position arrived
	// (for example after a connection answered ResumeStatusUnavailable). Load your
	// state as on any connect.
	ResumeStatusFresh = "fresh"
	// ResumeStatusResumed: every stream of the subscription that resume covers was
	// continued. The frames you missed arrived, as ordinary events, before this one.
	ResumeStatusResumed = "resumed"
	// ResumeStatusPartial: the streams in Streams were continued; load only the ones
	// in Reload again.
	ResumeStatusPartial = "partial"
	// ResumeStatusReload: nothing was continued (Reason says why). Load your state
	// as on any connect.
	ResumeStatusReload = "reload"
	// ResumeStatusUnavailable: no resume on this connection (it is switched off, the
	// server is shutting down, or it was not hearing the feed in time). Load your
	// state as on any connect. No cursor arrives on this connection; the stream
	// keeps the one it had, if any, for the next reconnect.
	ResumeStatusUnavailable = "unavailable"
)

// Why a stream, or a whole resume, was not continued: ResumeResult.Reason and the
// Reason of each ResumeResult.Reload entry. The server can add more.
const (
	ResumeReasonNotReplayable   = "not-replayable"
	ResumeReasonNotCovered      = "not-covered"
	ResumeReasonWindowExceeded  = "window-exceeded"
	ResumeReasonTooLarge        = "too-large"
	ResumeReasonServerRestarted = "server-restarted"
	ResumeReasonUnknownCursor   = "unknown-cursor"
	ResumeReasonNoSubscription  = "no-subscription"
	ResumeReasonBusy            = "busy"
	ResumeReasonSlowConsumer    = "slow-consumer"
	ResumeReasonDisabled        = "disabled"
	ResumeReasonError           = "error"
)

const (
	// resumeCursorMax is the longest cursor kept. Anything else is not a cursor.
	resumeCursorMax = 64
	// resumingMax is how long Resuming waits for the answer of an open connection.
	// The server answers within about 21 seconds of the subscription reaching it,
	// and a connection that sends none is answered 5 seconds after it connected.
	resumingMax = 30 * time.Second
)

// OnResume calls fn with every EventResume, decoded with [Decode]. The fields of
// [ResumeResult] are optional, as in every generated model: a missing one is nil.
//
//	s.OnResume(func(r *owls.ResumeResult, err error) {
//		if err != nil || r.Status == nil {
//			return
//		}
//		switch *r.Status {
//		case owls.ResumeStatusResumed:
//			// nothing was missed
//		case owls.ResumeStatusPartial:
//			for _, item := range r.Reload {
//				// load *item.Stream again over REST
//			}
//		default:
//			// fresh, reload, unavailable: load your state as on any connect
//		}
//	})
func (s *Stream) OnResume(fn func(*ResumeResult, error)) (off func()) {
	return s.On(EventResume, func(raw json.RawMessage) {
		fn(Decode[ResumeResult](raw))
	})
}

// ResumeCursor returns the newest position the stream holds, or "" (always ""
// without WithResume, and again once a Run whose context ended has returned). It
// is the one read off the connection last, which can be ahead of the event your
// handlers are being given. Only useful for logging: the stream hands it back on
// every reconnect by itself, and it stops being valid about a minute after it was
// issued.
func (s *Stream) ResumeCursor() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.cursor
}

// Resuming reports whether the events your handlers are being given come from a
// connection that handed a position back and whose EventResume they have not been
// given yet. While it is true, a frame a handler receives can be one the server
// is sending again: up to ResumeResult.WindowMs old, and for a moment older than
// one already applied. Apply them in order as usual, and act on prices once it is
// false.
//
// It follows the handlers, not the network: it turns true when the EventConnect of
// such a connection reaches them, and false when its EventResume does (it already
// is false inside an EventResume handler) or, for a connection that dropped
// before answering, its EventDisconnect. It is false on a connection that handed
// no position in (the first one, among others), without WithResume, and outside
// Run. A connection that stays open 30 seconds without the answer is not going to
// get one: Resuming is false for that connection's events from then on, also when
// an answer still comes later. (Time the stream spends waiting for your handlers
// to catch up is not counted; a connection whose handlers are so far behind that
// it stops answering the server's pings is dropped, which ends the wait.)
func (s *Stream) Resuming() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.expireWaitLocked()
	return s.resumingGen != 0
}

// expireWaitLocked gives up, for good, on the open connection that handed a cursor
// back once it has waited resumingMax for its answer. It runs wherever that wait
// can end (the answer is read, the connection goes) and wherever it is read, so
// the outcome does not depend on whether anyone called Resuming in between. The
// caller holds mu.
func (s *Stream) expireWaitLocked() {
	g := s.waitingGen
	if g == 0 {
		return
	}
	waited := time.Since(s.waitingSince)
	if !s.handingSince.IsZero() {
		waited -= time.Since(s.handingSince) // Run is waiting for the handlers right now
	}
	if waited < resumingMax {
		return
	}
	s.waitingGen = 0
	if s.resumingGen == g {
		s.resumingGen = 0
		return
	}
	// Its connect event is still queued behind what the handlers are being given. It is
	// remembered for this connection alone, until that event is delivered: an older
	// connection's queued events, and a later connection, are judged on their own.
	if s.givenUp == nil {
		s.givenUp = make(map[uint64]struct{})
	}
	s.givenUp[g] = struct{}{}
}

// handingOver brackets the time Run waits for room in the handlers' queue for an
// event of connection gen. While that connection's answer is awaited, the wait is
// taken off its clock: the server may have answered long ago, behind frames the
// handlers have not taken yet.
func (s *Stream) handingOver(gen uint64, begin bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if begin {
		if gen != 0 && s.waitingGen == gen {
			s.handingSince = time.Now()
		}
		return
	}
	if s.handingSince.IsZero() {
		return
	}
	if s.waitingGen == gen {
		s.waitingSince = s.waitingSince.Add(time.Since(s.handingSince))
	}
	s.handingSince = time.Time{}
}

// readResume runs on Run's goroutine as an EventResume or EventResumeCursor is
// read off connection gen. The cursor is kept here, not when the event reaches
// the handlers: inside one Run every event read is delivered, in order, so the
// position handed back on a reconnect is the last one read, and what is still
// queued is not sent twice. (A Run whose context ends drops its queue, and endRun
// forgets the cursor.)
func (s *Stream) readResume(gen uint64, name string, data json.RawMessage) {
	var c struct {
		Cursor *string `json:"cursor"`
	}
	_ = json.Unmarshal(data, &c) // anything but a string leaves it nil
	s.mu.Lock()
	defer s.mu.Unlock()
	if name == EventResume {
		s.expireWaitLocked() // an answer read past the limit comes too late, whoever asked when
		if gen == s.waitingGen {
			s.waitingGen = 0 // answered: from here Resuming ends when the handlers get it
		}
	}
	if s.resume && c.Cursor != nil && len(*c.Cursor) > 0 && len(*c.Cursor) <= resumeCursorMax {
		s.cursor = *c.Cursor
	}
}

// noteDelivery runs on the delivery goroutine before the handlers of every event,
// and moves Resuming in the order the handlers see: on at the connect event of a
// connection that handed a cursor back, off at that connection's answer or
// disconnect.
func (s *Stream) noteDelivery(ev event) {
	if !ev.local && ev.name != EventResume {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	switch {
	case ev.local && ev.name == EventConnect:
		s.resumingGen = 0
		if _, gone := s.givenUp[ev.gen]; gone {
			delete(s.givenUp, ev.gen) // given up on before the handlers reached it: final
		} else if ev.asked {
			s.resumingGen = ev.gen
		}
	case ev.gen == s.resumingGen: // its answer, or its disconnect
		s.resumingGen = 0
	}
}

// endRun runs as Run returns, after its queue was delivered or dropped.
func (s *Stream) endRun(ctxEnded bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.resumingGen, s.waitingGen = 0, 0
	s.handingSince = time.Time{}
	s.givenUp = nil // the queue was delivered or dropped: no connect event is left to judge
	if ctxEnded {
		s.cursor = "" // events were dropped: the cursor read last is past them
	}
}
