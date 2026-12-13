package owls

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"
)

// The 0.16.0 additions: the pick'em v2 books (Sleeper, Splash, ParlayPlay, PrizePicks,
// Dabble) and Smarkets, live player stats, and SGP per-state pricing, per-book plans
// and MMA fight legs.

var newV2Books016 = []string{"sleeper", "parlayplay", "splash", "prizepicks", "dabble", "smarkets"}

func TestNewV2BooksEvents016(t *testing.T) {
	known := knownEvents()
	for _, b := range newV2Books016 {
		if got := V2EventName(b); got != b+"-v2-update" {
			t.Errorf("V2EventName(%q) = %q", b, got)
		}
		if !known[b+"-v2-update"] {
			t.Errorf("knownEvents lacks %s-v2-update", b)
		}
	}
	// CONTROL: a book the event layer was never told of is not known.
	if known["underdog-v2-update"] || known["smarkets-v3-update"] {
		t.Error("control: knownEvents accepts a name it was never given")
	}
	// The subscription shapes: the generated V2Subscription names each book as the
	// API does, and the stream's map form sends the same JSON.
	gen, _ := json.Marshal(V2Subscription{
		Sleeper: &SleeperV2BookSubscription{Nba: rawJSON(`"*"`)}, Parlayplay: &ParlayPlayV2BookSubscription{Nfl: rawJSON(`"*"`)},
		Splash: &SplashV2BookSubscription{Mlb: rawJSON(`"*"`)}, Prizepicks: &PrizePicksV2BookSubscription{Soccer: rawJSON(`["epl"]`)},
		Dabble: &DabbleV2BookSubscription{Tennis: rawJSON(`"*"`)}, Smarkets: &SmarketsV2BookSubscription{Soccer: rawJSON(`["epl","champions-league"]`)},
	})
	sub, _ := json.Marshal(Subscription{V2: map[string]map[string]any{
		"sleeper": {"nba": "*"}, "parlayplay": {"nfl": "*"}, "splash": {"mlb": "*"}, "prizepicks": {"soccer": []string{"epl"}},
		"dabble": {"tennis": "*"}, "smarkets": {"soccer": []string{"epl", "champions-league"}},
	}})
	want := `{"dabble":{"tennis":"*"},"parlayplay":{"nfl":"*"},"prizepicks":{"soccer":["epl"]},"sleeper":{"nba":"*"},` +
		`"smarkets":{"soccer":["epl","champions-league"]},"splash":{"mlb":"*"}}`
	if string(gen) != want || string(sub) != `{"v2":`+want+`}` {
		t.Errorf("subscription\n  generated %s\n  stream    %s\n  want      %s", gen, sub, want)
	}
}

func rawJSON(s string) *json.RawMessage { m := json.RawMessage(s); return &m }

func TestNewV2BooksRequests016(t *testing.T) {
	api := newFakeAPI(t, ok(`{}`))
	c := testClient(t, api.URL)
	ctx := context.Background()
	for i, tc := range []struct {
		call func() error
		want string
	}{
		{func() error { _, err := c.GetV2(ctx, "sleeper", "nba", ""); return err }, "/api/v2/sleeper/nba"},
		{func() error { _, err := c.GetV2(ctx, "splash", "soccer", "epl"); return err }, "/api/v2/splash/soccer?league=epl"},
		{func() error { _, err := c.GetV2Markets(ctx, "parlayplay", "nba", "", "game-2682650"); return err },
			"/api/v2/parlayplay/nba?marketIds=game-2682650"},
		{func() error { _, err := c.GetV2Markets(ctx, "prizepicks", "nba", "", "league-*"); return err }, "/api/v2/prizepicks/nba?marketIds=league-%2A"},
		{func() error { _, err := c.GetV2(ctx, "dabble", "soccer", ""); return err }, "/api/v2/dabble/soccer"},
		{func() error { _, err := c.GetV2Leagues(ctx, "dabble", "soccer"); return err }, "/api/v2/dabble/soccer/leagues"},
		{func() error { _, err := c.GetV2(ctx, "smarkets", "soccer", "champions-league"); return err },
			"/api/v2/smarkets/soccer?league=champions-league"},
	} {
		if err := tc.call(); err != nil {
			t.Fatalf("call %d: %v", i, err)
		}
		r := api.req(i)
		if got := strings.TrimSuffix(r.Path+"?"+r.Query, "?"); got != tc.want || r.Method != http.MethodGet {
			t.Errorf("call %d requested %s %s, want GET %s", i, r.Method, got, tc.want)
		}
	}
}

// TestPickemBoardsDecode reads real pick'em boards (fixtures/pickem-v2.json: each book's
// NBA board and soccer leagues index, and Dabble's merged soccer board, read from the
// API on 2026-12-13 UTC and trimmed to one game and a couple of records each; copied
// from the Python SDK's tests) through GetV2 and GetV2Leagues: one entry per game,
// keyed game-<id> by the id field of each book, with the records that carry its price.
func TestPickemBoardsDecode(t *testing.T) {
	var fx map[string]map[string]json.RawMessage
	if err := json.Unmarshal([]byte(fixture(t, "pickem-v2.json")), &fx); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	for book, tc := range map[string]struct {
		idField, records, price string // the entry's id field, its record list, a price field in the first record
	}{
		"sleeper":    {"game_id", "lines", "payout_multiplier"},
		"splash":     {"game_id", "props", "over_probability"},
		"parlayplay": {"match_id", "offerings", "decimalPriceOver"},
		"prizepicks": {"game_id", "projections", "odds_type"},
		"dabble":     {"fixture_id", "props", "selectionOptions"},
	} {
		t.Run(book, func(t *testing.T) {
			api := newFakeAPI(t, func(_ *http.Request, n int) (int, http.Header, string) {
				if n == 1 {
					return 200, nil, string(fx[book]["board"])
				}
				return 200, nil, string(fx[book]["soccerLeagues"])
			})
			c := testClient(t, api.URL)
			res, err := c.GetV2(ctx, book, "nba", "")
			if err != nil {
				t.Fatal(err)
			}
			if *res.Meta.Source != book+"-v2" || *res.Meta.Status != "ok" || *res.Sport != "nba" || *res.MarketCount != 1 || res.Data == nil {
				t.Fatalf("board %+v / %+v", res, res.Meta)
			}
			var data map[string]map[string]json.RawMessage
			if err := json.Unmarshal(*res.Data, &data); err != nil || len(data) != 1 {
				t.Fatalf("data: %d entries, %v", len(data), err)
			}
			for key, entry := range data {
				var id any
				_ = json.Unmarshal(entry[tc.idField], &id)
				if s, _ := id.(string); key != "game-"+s || s == "" {
					t.Errorf("entry %s has %s %v", key, tc.idField, id)
				}
				var records []json.RawMessage
				if err := json.Unmarshal(entry[tc.records], &records); err != nil || len(records) == 0 {
					t.Fatalf("%s: %v", tc.records, err)
				}
				if !strings.Contains(string(records[0]), `"`+tc.price+`"`) {
					t.Errorf("first %s record has no %s: %.200s", tc.records, tc.price, records[0])
				}
			}
			leagues, err := c.GetV2Leagues(ctx, book, "soccer")
			if err != nil || leagues.LeagueCount == nil || int(*leagues.LeagueCount) != len(leagues.Leagues) || *leagues.Meta.Source != book+"-v2" {
				t.Fatalf("leagues %+v %v", leagues, err)
			}
		})
	}

	// Dabble soccer without a league merges every competition: Leagues says which
	// entries each one contributed, and they are exactly Data's keys.
	api := newFakeAPI(t, ok(string(fx["dabble"]["soccerMerged"])))
	res, err := testClient(t, api.URL).GetV2(ctx, "dabble", "soccer", "")
	if err != nil {
		t.Fatal(err)
	}
	var data map[string]json.RawMessage
	_ = json.Unmarshal(*res.Data, &data)
	ids := 0
	for _, l := range res.Leagues {
		for _, id := range l.MarketIds {
			if _, ok := data[id]; !ok {
				t.Errorf("league %s names %s, not in Data", *l.LeagueKey, id)
			}
			ids++
		}
	}
	if !*res.Meta.Merged || res.League != nil || len(res.Leagues) != 3 || ids != len(data) || len(data) != 3 {
		t.Errorf("merged: %d leagues, %d ids, %d entries, meta %+v", len(res.Leagues), ids, len(data), res.Meta)
	}
}

// TestPickemV2UpdateDecodes reads a pick'em push the way the README shows: whole games
// in Markets (kind "event"), RemovedIds. The message follows the API's grouped v2
// publisher; its game is the Dabble record of the fixture.
func TestPickemV2UpdateDecodes(t *testing.T) {
	var fx map[string]map[string]json.RawMessage
	if err := json.Unmarshal([]byte(fixture(t, "pickem-v2.json")), &fx); err != nil {
		t.Fatal(err)
	}
	var board struct {
		Data map[string]json.RawMessage `json:"data"`
	}
	_ = json.Unmarshal(fx["dabble"]["board"], &board)
	var key string
	for k := range board.Data {
		key = k
	}
	raw := json.RawMessage(`{"sport":"nba","league":"nba","leagueName":"NBA","timestamp":1797127200000,"removedIds":["game-x"],` +
		`"markets":[{"marketId":"` + key + `","hash":"h","kind":"event","data":` + string(board.Data[key]) + `}]}`)
	u, err := Decode[V2Update](raw)
	if err != nil || u.Markets == nil || u.RemovedIds == nil {
		t.Fatalf("%+v %v", u, err)
	}
	var entries []struct {
		MarketID string `json:"marketId"`
		Kind     string `json:"kind"`
		Data     struct {
			FixtureID string            `json:"fixture_id"`
			Props     []json.RawMessage `json:"props"`
		} `json:"data"`
	}
	var removed []string
	if err := json.Unmarshal(*u.Markets, &entries); err != nil || len(entries) != 1 || json.Unmarshal(*u.RemovedIds, &removed) != nil {
		t.Fatalf("%+v %v", entries, err)
	}
	if e := entries[0]; e.Kind != "event" || e.MarketID != "game-"+e.Data.FixtureID || len(e.Data.Props) != 2 || removed[0] != "game-x" {
		t.Errorf("entry %+v removed %v", e, removed)
	}
}

// TestGetLivePlayerStats checks the request and the decode of both shapes on real
// bodies (fixtures/live-player-stats-nba.json: GET /api/v1/nba/stats/players and the
// Pistons at Pacers box score, read from the API on 2026-12-13 at 22:16 UTC; the box
// score trimmed to three of its players, so count still says 35).
func TestGetLivePlayerStats(t *testing.T) {
	var fx struct {
		List json.RawMessage `json:"list"`
		Box  json.RawMessage `json:"box"`
	}
	if err := json.Unmarshal([]byte(fixture(t, "live-player-stats-nba.json")), &fx); err != nil {
		t.Fatal(err)
	}
	api := newFakeAPI(t, func(_ *http.Request, n int) (int, http.Header, string) {
		if n == 1 {
			return 200, nil, string(fx.Box)
		}
		return 200, nil, string(fx.List)
	})
	c := testClient(t, api.URL)
	ctx := context.Background()
	const id = "nba:Detroit Pistons@Indiana Pacers-20261213"
	res, err := c.GetLivePlayerStats(ctx, "nba", id)
	if err != nil {
		t.Fatal(err)
	}
	games, err := c.GetLivePlayerStats(ctx, "nba", "")
	if err != nil {
		t.Fatal(err)
	}
	if r := api.req(0); r.Path != "/api/v1/nba/stats/players" || r.Query != "eventId=nba%3ADetroit+Pistons%40Indiana+Pacers-20261213" {
		t.Errorf("requested %s?%s", r.Path, r.Query)
	}
	// CONTROL: no event id sends no query (the games list).
	if r := api.req(1); r.Path != "/api/v1/nba/stats/players" || r.Query != "" {
		t.Errorf("requested %s?%s", r.Path, r.Query)
	}
	if *res.EventID != id || *res.FeedEventID != id || *res.Status != "ok" || *res.Game.Period != 1 || *res.Game.Clock != "7:46" ||
		*res.Game.Score.Home != 9 || *res.Game.Score.Away != 12 || *res.Teams.Away.Abbreviation != "DET" || *res.Teams.Home.Score != 9 ||
		*res.Meta.Source != "box-score" || *res.Meta.StaleAfterSeconds != 60 || *res.Meta.ChangedAt != "2026-12-13T22:16:40.816Z" ||
		res.Meta.SourceAgeSeconds != nil || *res.Count != 35 || len(res.Players) != 3 || res.Games != nil {
		t.Errorf("box %+v / meta %+v", res, res.Meta)
	}
	p0, p1 := res.Players[0], res.Players[1]
	// A stat the source reports as 0 is 0, not null; a player who has not played has null stats.
	if *p0.Name != "Aaron Nesmith" || *p0.Team != "home" || !*p0.Starter || !*p0.OnCourt || !*p0.Played || p0.Role != nil ||
		p0.Stats["minutes"] != 4.23 || p0.Stats["points"] != float64(3) || p0.Stats["rebounds"] != float64(0) {
		t.Errorf("player %+v", p0)
	}
	if *p1.Name != "Tyrese Haliburton" || *p1.Played || p1.Stats != nil || *p1.NotPlayingReason != "DND_INJURY" || p1.Position != nil {
		t.Errorf("player %+v", p1)
	}
	g := games.Games
	if *games.Count != 3 || len(g) != 3 || *g[2].EventID != id || *g[2].PlayerCount != 35 || *g[0].AsOf != "2026-12-13T22:16:40.816Z" ||
		*g[0].State != "in" || games.Players != nil {
		t.Errorf("games %+v", games)
	}
}

// TestSgpStateAndBookTiers016: the state and the MMA fight leg reach the wire, the
// notices and the tier-required status decode, and the new SGP refusals keep their codes.
func TestSgpStateAndBookTiers016(t *testing.T) {
	const built = `{"success":true,"sgp":{"american":450,"decimal":5.5,"isSGM":true},"pricing":"draftkings-slip",
		"meta":{"book":"draftkings","state":"ny","pricedAt":"2026-12-13T20:00:00Z"},
		"notices":[{"code":"SGP_BOOK_TIER_CHANGE","book":"draftkings","requiredTier":"hall_of_fame",
			"effectiveAt":"2026-12-16T08:00:00Z","message":"From 2026-12-16 DraftKings needs Hall of Fame.","upgradeUrl":"https://owlsinsight.com/pricing"}]}`
	const compared = `{"success":true,"eventId":"e","books":[{"book":"fanduel","status":"tier-required","reason":"Hall of Fame"},
		{"book":"draftkings","status":"unsupported","reason":"state"}],"best":null}`
	api := newFakeAPI(t, func(_ *http.Request, n int) (int, http.Header, string) {
		if n == 2 {
			return 200, nil, compared
		}
		return 200, nil, built
	})
	c := testClient(t, api.URL)
	ctx := context.Background()
	res, err := c.BuildSgp(ctx, "nba", SgpBuildParams{EventID: "e", Book: "draftkings", State: "NY",
		Legs: []SgpLeg{{Type: "moneyline", Selection: "Indiana Pacers"}, {Type: "total", Selection: "over", Point: Ptr(221.5)}}})
	if err != nil {
		t.Fatal(err)
	}
	if got := api.req(0).Body; got != `{"eventId":"e","book":"draftkings","legs":[{"type":"moneyline","selection":"Indiana Pacers"},`+
		`{"type":"total","selection":"over","point":221.5}],"state":"NY"}` {
		t.Errorf("build body %s", got)
	}
	if *res.Meta.State != "ny" || len(res.Notices) != 1 || *res.Notices[0].Code != "SGP_BOOK_TIER_CHANGE" ||
		*res.Notices[0].EffectiveAt != "2026-12-16T08:00:00Z" || *res.Notices[0].RequiredTier != "hall_of_fame" {
		t.Errorf("build %+v", res)
	}
	cmp, err := c.CompareSgp(ctx, "mma", SgpCompareParams{EventID: "mma:A@B-20261213", State: "nj", Books: []string{"fanduel", "draftkings"},
		Legs: []SgpLeg{{Type: "fight", Market: "moneyline", Selection: "Charles Oliveira"},
			{Type: "fight", Market: "total_rounds", Selection: "Over", Point: Ptr(2.5)}}})
	if err != nil {
		t.Fatal(err)
	}
	if got := api.req(1).Body; got != `{"eventId":"mma:A@B-20261213","legs":[{"type":"fight","market":"moneyline","selection":"Charles Oliveira"},`+
		`{"type":"fight","market":"total_rounds","selection":"Over","point":2.5}],"books":["fanduel","draftkings"],"state":"nj"}` {
		t.Errorf("compare body %s", got)
	}
	if *cmp.Books[0].Status != "tier-required" || *cmp.Books[1].Status != "unsupported" || cmp.Best != nil {
		t.Errorf("compare %+v", cmp)
	}
	// CONTROL: an empty state and market send nothing.
	_, _ = c.BatchSgp(ctx, "nba", SgpBatchParams{Mode: "book", Book: "hardrock", Parlays: []SgpBatchParlay{{EventID: "e", Legs: []SgpLeg{{Type: "moneyline", Selection: "x"}}}}})
	if got := api.req(2).Body; strings.Contains(got, "state") || strings.Contains(got, "market") {
		t.Errorf("batch body %s", got)
	}

	for _, tc := range []struct {
		name     string
		status   int
		body     string
		sentinel error
		code     string
	}{
		{"403 SGP_BOOK_TIER_REQUIRED", 403, `{"error":"Upgrade required","code":"SGP_BOOK_TIER_REQUIRED","message":"FanDuel needs Hall of Fame",` +
			`"book":"fanduel","requiredTier":"hall_of_fame","currentTier":"mvp","availableBooks":["hardrock","betrivers"]}`, ErrForbidden, "SGP_BOOK_TIER_REQUIRED"},
		{"400 SGP_STATE_INVALID", 400, `{"error":"Bad state","code":"SGP_STATE_INVALID","message":"state must be two letters","supportedStates":["nj","ny"]}`,
			nil, "SGP_STATE_INVALID"},
		{"400 SGP_STATE_UNSUPPORTED", 400, `{"error":"Bad state","code":"SGP_STATE_UNSUPPORTED","message":"x","supportedStates":["nj","ny"]}`,
			nil, "SGP_STATE_UNSUPPORTED"},
		// CONTROL: a 403 with a code that is not an SGP code is FORBIDDEN.
		{"403 other", 403, `{"error":"no","code":"SOMETHING_ELSE","message":"x"}`, ErrForbidden, "FORBIDDEN"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			api := newFakeAPI(t, func(*http.Request, int) (int, http.Header, string) { return tc.status, nil, tc.body })
			c := testClient(t, api.URL, WithRetry(RetryPolicy{MaxRetries: 3, BaseDelay: time.Millisecond}))
			out, err := c.BuildSgp(context.Background(), "nba", SgpBuildParams{EventID: "e", Book: "fanduel", State: "zz",
				Legs: []SgpLeg{{Type: "moneyline", Selection: "x"}, {Type: "moneyline", Selection: "y"}}})
			var ae *APIError
			if out != nil || !errors.As(err, &ae) || ae.Code != tc.code || ae.Status != tc.status || (tc.sentinel != nil && !errors.Is(err, tc.sentinel)) {
				t.Fatalf("out %+v err %#v", out, err)
			}
			if api.count() != 1 {
				t.Fatalf("%d requests, want 1 (never retried)", api.count())
			}
			if tc.code == "SGP_BOOK_TIER_REQUIRED" && !strings.Contains(string(ae.Details), `"availableBooks":["hardrock","betrivers"]`) {
				t.Errorf("details %s", ae.Details)
			}
		})
	}
	// The events list's notices decode too.
	api = newFakeAPI(t, ok(`{"success":true,"sport":"nba","book":"draftkings","events":[],"notices":[{"code":"SGP_BOOK_TIER_CHANGE","book":"draftkings"}]}`))
	ev, err := testClient(t, api.URL).GetSgpEvents(ctx, "nba", "")
	if err != nil || len(ev.Notices) != 1 || *ev.Notices[0].Book != "draftkings" || api.req(0).Query != "" {
		t.Errorf("events %+v %v", ev, err)
	}
}

// Caller types for TestDecodeRecoversAroundUnmarshalers: owls.Decode is exported and
// documented as recovering from a mistyped value, including in a caller's own types.
type decTimeEvt struct {
	At  time.Time       `json:"at"`
	N   int             `json:"n"`
	Raw json.RawMessage `json:"raw"`
}

// decAlias decodes itself with the common alias pattern: its error is the inner one.
type decAlias struct {
	Name string `json:"name"`
	Qty  int    `json:"qty"`
}

func (z *decAlias) UnmarshalJSON(b []byte) error {
	type plain decAlias
	return json.Unmarshal(b, (*plain)(z))
}

type decOuter struct {
	Inner decAlias `json:"inner"`
	N     int      `json:"n"`
}

type decNumEvt struct {
	X json.Number `json:"x"`
	N int         `json:"n"`
}

// TestDecodeRecoversAroundUnmarshalers: a type with its own UnmarshalJSON is kept
// whole on the lenient re-decode only when its UnmarshalJSON takes the value; when it
// refuses, the value is walked (or dropped) as 0.15.0 did, so Decode still recovers.
func TestDecodeRecoversAroundUnmarshalers(t *testing.T) {
	at := time.Date(2026, 12, 13, 10, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		name string
		body string
		ok   func(any) bool
		into func([]byte) (any, error)
	}{
		{"valid time kept, n mistyped", `{"at":"2026-12-13T10:00:00Z","n":"x","raw":[1]}`,
			func(v any) bool { e := v.(*decTimeEvt); return e.At.Equal(at) && e.N == 0 && string(e.Raw) == "[1]" }, decodeInto[decTimeEvt]},
		{"time garbage, n mistyped", `{"n":"x","at":"garbage"}`,
			func(v any) bool { e := v.(*decTimeEvt); return e.At.IsZero() && e.N == 0 }, decodeInto[decTimeEvt]},
		{"time a number", `{"at":5,"n":1}`,
			func(v any) bool { e := v.(*decTimeEvt); return e.At.IsZero() && e.N == 1 }, decodeInto[decTimeEvt]},
		{"alias, inner qty mistyped", `{"inner":{"name":"a","qty":"x"},"n":1}`,
			func(v any) bool { e := v.(*decOuter); return e.Inner == decAlias{Name: "a"} && e.N == 1 }, decodeInto[decOuter]},
		{"alias valid, outer n mistyped", `{"inner":{"name":"a","qty":2},"n":"x"}`,
			func(v any) bool { e := v.(*decOuter); return e.Inner == decAlias{Name: "a", Qty: 2} && e.N == 0 }, decodeInto[decOuter]},
		{"alias given a string", `{"inner":"str","n":1}`,
			func(v any) bool { e := v.(*decOuter); return e.Inner == decAlias{} && e.N == 1 }, decodeInto[decOuter]},
		{"json.Number quoted, n mistyped", `{"x":"12","n":"x"}`,
			func(v any) bool { e := v.(*decNumEvt); return e.X == "12" && e.N == 0 }, decodeInto[decNumEvt]},
		{"json.Number bare, n mistyped", `{"x":12,"n":"x"}`,
			func(v any) bool { e := v.(*decNumEvt); return e.X == "12" && e.N == 0 }, decodeInto[decNumEvt]},
	} {
		v, err := tc.into([]byte(tc.body))
		if err != nil || !tc.ok(v) {
			t.Errorf("%s: %+v %v", tc.name, v, err)
		}
	}
}

func decodeInto[T any](b []byte) (any, error) {
	v, err := Decode[T](b)
	return v, err
}
