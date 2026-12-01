package owls

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"
)

// The 0.15.0 additions: the book catalog, promotions, the cross-game parlay compare,
// SX Bet's event and MyBookie's changed-markets stream.

func TestBooksAndPromosRequests(t *testing.T) {
	api := newFakeAPI(t, ok(`{}`))
	c := testClient(t, api.URL)
	ctx := context.Background()
	for i, tc := range []struct {
		call func() error
		want string
	}{
		{func() error { _, err := c.GetBooks(ctx, nil); return err }, "/api/v1/books"},
		{func() error { _, err := c.GetBooks(ctx, &BooksParams{}); return err }, "/api/v1/books"},
		{func() error { _, err := c.GetBooks(ctx, &BooksParams{State: "nj", Kind: "sportsbook"}); return err }, "/api/v1/books?kind=sportsbook&state=nj"},
		{func() error { _, err := c.GetPromos(ctx, nil); return err }, "/api/v1/promos"},
		{func() error {
			_, err := c.GetPromos(ctx, &PromosParams{Books: []string{"draftkings", "ballybet"}, State: "NJ", Sport: "nfl", Type: "odds_boost", Active: "all"})
			return err
		}, "/api/v1/promos?active=all&book=draftkings%2Cballybet&sport=nfl&state=NJ&type=odds_boost"},
		{func() error { _, err := c.GetPromoBooks(ctx); return err }, "/api/v1/promos/books"},
		{func() error { _, err := c.GetV2(ctx, "sxbet", "nba", ""); return err }, "/api/v2/sxbet/nba"},
		{func() error { _, err := c.GetV2Markets(ctx, "sxbet", "nfl", "", "odds-*"); return err }, "/api/v2/sxbet/nfl?marketIds=odds-%2A"},
		{func() error { _, err := c.GetV2Leagues(ctx, "sxbet", "soccer"); return err }, "/api/v2/sxbet/soccer/leagues"},
	} {
		if err := tc.call(); err != nil {
			t.Fatalf("call %d: %v", i, err)
		}
		r := api.req(i)
		got := r.Path
		if r.Query != "" {
			got += "?" + r.Query
		}
		if got != tc.want || r.Method != http.MethodGet {
			t.Errorf("call %d requested %s %s, want GET %s", i, r.Method, got, tc.want)
		}
	}

	// Every field reaches the wire.
	var books BooksParams
	var promos PromosParams
	fillParams(t, &books)
	fillParams(t, &promos)
	for _, tc := range []struct {
		call func() error
		want int
	}{
		{func() error { _, err := c.GetBooks(ctx, &books); return err }, 2},
		{func() error { _, err := c.GetPromos(ctx, &promos); return err }, 5},
	} {
		n := api.count()
		if err := tc.call(); err != nil {
			t.Fatal(err)
		}
		q, _ := url.ParseQuery(api.req(n).Query)
		if len(q) != tc.want {
			t.Errorf("sent %s, want %d keys", api.req(n).Query, tc.want)
		}
	}
}

func TestBooksAndPromosDecode(t *testing.T) {
	const booksBody = `{"success":true,"count":2,"data":[
		{"key":"draftkings","name":"DraftKings","kind":"sportsbook","licensing":"us_state",
			"availability":{"model":"states","states":["NJ","NY"],"other":["ON"]},
			"surfaces":{"odds":true,"v2":true},"verifiedAt":"2026-11-19"},
		{"key":"kalshi","name":"Kalshi","kind":"prediction_market","licensing":"us_federal",
			"availability":{"model":"exclusions","states":["NV"]},"surfaces":{"odds":true,"v2":true,"endpoint":"/api/v1/kalshi"}}],
		"meta":{"state":"NJ","kind":null,"reviewedAt":"2026-11-19","timestamp":"2026-12-01T00:00:00Z"}}`
	api := newFakeAPI(t, ok(booksBody))
	b, err := testClient(t, api.URL).GetBooks(context.Background(), &BooksParams{State: "NJ"})
	if err != nil {
		t.Fatal(err)
	}
	if len(b.Data) != 2 || *b.Data[0].Key != "draftkings" || *b.Data[1].Availability.Model != "exclusions" ||
		b.Data[1].Availability.States[0] != "NV" || *b.Data[1].Surfaces.Endpoint != "/api/v1/kalshi" || *b.Meta.State != "NJ" {
		t.Errorf("books %+v", b)
	}

	const promosBody = `{"success":true,"count":1,"data":[{"id":"ballybet:1","book":"ballybet","type":"odds_boost",
		"title":"Boost","states":[],"boost":{"price":250,"wasPrice":180,"market":"Moneyline","closesAt":"2026-12-02T00:00:00Z"}}],
		"meta":{"timestamp":"2026-12-01T00:00:00Z","staleAfterSeconds":900,"type":"odds_boost",
			"books":[{"book":"ballybet","name":"Bally Bet","count":4,"matched":1,"status":"ok","ageSeconds":30}]}}`
	api = newFakeAPI(t, ok(promosBody))
	p, err := testClient(t, api.URL).GetPromos(context.Background(), &PromosParams{Type: "odds_boost"})
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Data) != 1 || *p.Data[0].Boost.Price != 250 || *p.Data[0].Boost.WasPrice != 180 || p.Data[0].States == nil ||
		len(p.Data[0].States) != 0 || *p.Meta.Books[0].Status != "ok" || *p.Meta.Type != "odds_boost" {
		t.Errorf("promos %+v", p)
	}
}

func TestCompareParlay(t *testing.T) {
	legs := []ParlayLeg{
		{Sport: "nfl", EventID: "nfl:Chicago Bears@Pittsburgh Steelers-20261123", Type: "player_prop",
			Player: "DJ Moore", Category: "touchdowns", Side: "over", Line: Ptr(0.5)},
		{Sport: "nba", EventID: "nba:Boston Celtics@Miami Heat-20261123", Type: "spread", Selection: "Boston Celtics", Point: Ptr(-3.5)},
		{Sport: "nhl", EventID: "nhl:Boston Bruins@Toronto Maple Leafs-20261123", Type: "total", Selection: "under", Point: Ptr(0.0)},
	}
	const body = `{"success":true,
		"legs":[{"index":0,"sport":"nfl","eventId":"e0","type":"player_prop","player":"DJ Moore","category":"touchdowns","side":"over","line":0.5,
			"event":{"home":"Pittsburgh Steelers","away":"Chicago Bears","commenceTime":"2026-11-23T18:00:00Z","status":"scheduled"}},
			{"index":1,"sport":"nba","eventId":"e1","type":"spread","selection":"Boston Celtics","point":-3.5,
			"event":{"home":"Miami Heat","away":"Boston Celtics","commenceTime":"2026-11-24T00:30:00Z","status":null}}],
		"best":{"book":"draftkings","american":412,"decimal":5.12},
		"books":[{"book":"draftkings","status":"priced","parlay":{"american":412,"decimal":5.12,"impliedProbability":0.1953},
				"legs":[{"american":150,"decimal":2.5,"lastUpdate":null,"matched":"DJ Moore touchdowns over 0.5"},
					{"american":-110,"decimal":1.9091,"lastUpdate":"2026-11-23T17:00:00Z","matched":"Boston Celtics -3.5"},
					{"american":-110,"decimal":1.9091,"lastUpdate":null,"matched":"Under 0"}]},
			{"book":"fanduel","status":"missing-leg","legs":[null,{"american":-112,"decimal":1.8929,"lastUpdate":null,"matched":"Boston Celtics -3.5"},null],
				"missingLegs":[0,2]}],
		"meta":{"timestamp":"2026-11-23T17:00:01Z","legs":3,"booksAsked":null,"booksPriced":1,
			"board":{"odds":{"nba":{"timestamp":"2026-11-23T17:00:00Z","stale":false,"full":true}},
				"props":{"nfl":{"mergedAt":"2026-11-23T16:59:00Z","books":{"draftkings":{"lastUpdate":null,"ageSeconds":null,"status":"no-data"}}}}},
			"pricing":"product of each leg's price"}}`
	api := newFakeAPI(t, ok(body))
	res, err := testClient(t, api.URL).CompareParlay(context.Background(), ParlayCompareParams{Legs: legs, Books: []string{"draftkings", "fanduel"}})
	if err != nil {
		t.Fatal(err)
	}
	r := api.req(0)
	want := `{"legs":[{"sport":"nfl","eventId":"nfl:Chicago Bears@Pittsburgh Steelers-20261123","type":"player_prop","player":"DJ Moore",` +
		`"category":"touchdowns","side":"over","line":0.5},{"sport":"nba","eventId":"nba:Boston Celtics@Miami Heat-20261123","type":"spread",` +
		`"selection":"Boston Celtics","point":-3.5},{"sport":"nhl","eventId":"nhl:Boston Bruins@Toronto Maple Leafs-20261123","type":"total",` +
		`"selection":"under","point":0}],"books":["draftkings","fanduel"]}`
	if r.Method != http.MethodPost || r.Path != "/api/v1/parlay/compare" || r.Body != want {
		t.Errorf("request %s %s body %s", r.Method, r.Path, r.Body)
	}
	dk, fd := res.Books[0], res.Books[1]
	if *res.Best.Book != "draftkings" || *dk.Status != "priced" || *dk.Parlay.American != 412 || len(dk.Legs) != 3 ||
		*dk.Legs[0].Matched != "DJ Moore touchdowns over 0.5" || dk.Legs[0].LastUpdate != nil ||
		*fd.Status != "missing-leg" || fd.Legs[0] != nil || fd.Legs[2] != nil || len(fd.MissingLegs) != 2 || fd.MissingLegs[1] != 2 {
		t.Errorf("books %+v / %+v", dk, fd)
	}
	if res.Legs[1].Event.Status != nil || *res.Legs[0].Event.Status != "scheduled" || *res.Meta.BooksPriced != 1 ||
		res.Meta.BooksAsked != nil || !*res.Meta.Board.Odds["nba"].Full || res.Meta.Board.Props["nfl"].Books["draftkings"].Status == nil {
		t.Errorf("legs %+v meta %+v", res.Legs, res.Meta)
	}
	// CONTROL: no books sends the legs alone.
	_, _ = testClient(t, api.URL).CompareParlay(context.Background(), ParlayCompareParams{Legs: legs[1:2]})
	if got := api.req(1).Body; got != `{"legs":[{"sport":"nba","eventId":"nba:Boston Celtics@Miami Heat-20261123","type":"spread","selection":"Boston Celtics","point":-3.5}]}` {
		t.Errorf("control: body %s", got)
	}

	for _, tc := range []struct {
		name     string
		status   int
		header   http.Header
		body     string
		sentinel error
		code     string
		detail   string
	}{
		{"400 PARLAY_INVALID", 400, nil, `{"error":"Invalid parlay","code":"PARLAY_INVALID","message":"legs[0].sport: unknown sport"}`,
			nil, "PARLAY_INVALID", `"legs[0].sport: unknown sport"`},
		{"422 PARLAY_SAME_GAME", 422, nil,
			`{"error":"Same game","code":"PARLAY_SAME_GAME","message":"legs 0 and 1 share a game","games":[{"eventId":"e0","legs":[0,1]}]}`,
			nil, "PARLAY_SAME_GAME", `"legs":[0,1]`},
		{"422 PARLAY_PLAYER_AMBIGUOUS", 422, nil,
			`{"error":"Ambiguous","code":"PARLAY_PLAYER_AMBIGUOUS","message":"x","legs":[{"index":0,"player":"Smith","players":["A Smith","B Smith"]}]}`,
			nil, "PARLAY_PLAYER_AMBIGUOUS", `"B Smith"`},
		{"403 SGP_TIER_REQUIRED", 403, nil, `{"error":"Upgrade required","code":"SGP_TIER_REQUIRED","message":"MVP"}`,
			ErrForbidden, "SGP_TIER_REQUIRED", `"SGP_TIER_REQUIRED"`},
		{"503 SGP_FEATURE_DISABLED", 503, http.Header{"Retry-After": {"60"}},
			`{"error":"off","code":"SGP_FEATURE_DISABLED","message":"x","feature":"parlay"}`, ErrServiceBusy, "SGP_FEATURE_DISABLED", `"feature":"parlay"`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			api := newFakeAPI(t, func(*http.Request, int) (int, http.Header, string) { return tc.status, tc.header, tc.body })
			c := testClient(t, api.URL, WithRetry(RetryPolicy{MaxRetries: 3, BaseDelay: time.Millisecond}))
			out, err := c.CompareParlay(context.Background(), ParlayCompareParams{Legs: legs})
			var ae *APIError
			if out != nil || !errors.As(err, &ae) || ae.Code != tc.code || ae.Status != tc.status || !strings.Contains(string(ae.Details), tc.detail) ||
				(tc.sentinel != nil && !errors.Is(err, tc.sentinel)) {
				t.Fatalf("out %+v err %#v", out, err)
			}
			if api.count() != 1 {
				t.Fatalf("%d requests, want 1 (never retried)", api.count())
			}
		})
	}
}

func TestMyBookieMarketsUpdate(t *testing.T) {
	raw := json.RawMessage(`{"sport":"nba","streamId":"b55d0e64e95f","seq":42,"timestamp":"2026-12-01T22:30:46.239Z",
		"hash":"abc","totalCount":12,"count":2,"removedGhids":[901],
		"games":[{"ghid":101,"sport":"nba","leagueId":3,"awayTeam":"A","homeTeam":"H","commenceTime":"2026-12-02T00:00:00Z",
			"lastUpdateMs":1796164246239,"markets":[{"gmid":5,"x":1}],"removedGmids":[6,"7"],"full":true,"dstGameId":null},
			{"ghid":102,"sport":"nba","markets":[],"dstPlayerProps":{"id":9}}]}`)
	u, err := Decode[MyBookieV2MarketsUpdate](raw)
	if err != nil {
		t.Fatal(err)
	}
	g0, g1 := u.Games[0], u.Games[1]
	if u.StreamID != "b55d0e64e95f" || u.Seq != 42 || u.Count != 2 || u.RemovedGhids[0] != 901 || len(u.Games) != 2 ||
		g0.Ghid != 101 || *g0.LeagueID != 3 || !g0.Full || len(g0.Markets) != 1 || string(g0.RemovedGmids[1]) != `"7"` {
		t.Errorf("update %+v", u)
	}
	// null (detached) is told apart from absent (unchanged).
	if string(g0.DstGameID) != "null" || g0.DstPlayerProps != nil || g1.DstGameID != nil || string(g1.DstPlayerProps) != `{"id":9}` || g1.Full {
		t.Errorf("dst fields %q %q / %q %q", g0.DstGameID, g0.DstPlayerProps, g1.DstGameID, g1.DstPlayerProps)
	}

	// The board's meta carries the stream id and hash the sync compares with.
	api := newFakeAPI(t, ok(`{"success":true,"sport":"nba","count":0,"data":[],"meta":{"source":"mybookie-v2","status":"ok",
		"timestamp":"2026-12-01T22:30:46.239Z","hash":"abc","streamId":"b55d0e64e95f"}}`))
	b, err := testClient(t, api.URL).GetV2(context.Background(), "mybookie", "nba", "")
	if err != nil || b.Meta.StreamID == nil || *b.Meta.StreamID != u.StreamID || *b.Meta.Hash != "abc" {
		t.Fatalf("meta %+v %v", b, err)
	}

	// The opt-in rides on the mybookie v2 subscription.
	sub, _ := json.Marshal(Subscription{V2: map[string]map[string]any{"mybookie": {"nba": "*", "changedMarketsOnly": true}}})
	if !strings.Contains(string(sub), `"v2":{"mybookie":{"changedMarketsOnly":true,"nba":"*"}}`) {
		t.Errorf("subscription %s", sub)
	}
	known := knownEvents()
	if !known[EventMyBookieMarketsV2Update] || !known["sxbet-v2-update"] || V2EventName("sxbet") != "sxbet-v2-update" {
		t.Error("knownEvents lacks the 0.15.0 events")
	}
}
