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

// The 0.17.0 additions: CompareSgp's first answer (First, Pending, the meta that
// describes it and the not-open-yet and pending statuses), BuildSgp's not-open-yet
// 503, and bet365's meta.marketSources.

func TestCompareSgpFirst017(t *testing.T) {
	const compared = `{"success":true,"eventId":"nba:BOS@NYK-20261221","books":[
		{"book":"hardrock","status":"priced","result":{"success":true,"sgp":{"american":450,"decimal":5.5}}},
		{"book":"draftkings","status":"pending","reason":"still pricing"},
		{"book":"betmgm","status":"not-open-yet","result":{"success":false,"reasonCode":"not-open-yet","code":"not-open-yet"}},
		{"book":"fanduel","status":"skipped"}],
		"best":{"book":"hardrock","decimal":5.5,"american":450},
		"meta":{"deadlineMs":8000,"booksPriced":1,"booksPending":1,"first":true,"firstBook":"hardrock","firstMs":812}}`
	const guarded = `{"success":true,"eventId":"e","books":[],"best":null,
		"meta":{"first":false,"firstReason":"another-pending","firstBook":null,"firstMs":null,"booksPending":0}}`
	api := newFakeAPI(t, func(_ *http.Request, n int) (int, http.Header, string) {
		if n == 2 {
			return 200, nil, guarded
		}
		return 200, nil, compared
	})
	c := testClient(t, api.URL)
	ctx := context.Background()
	legs := []SgpLeg{{Type: "moneyline", Selection: "Boston Celtics"}}
	res, err := c.CompareSgp(ctx, "nba", SgpCompareParams{EventID: "nba:BOS@NYK-20261221", Legs: legs, DeadlineMs: 8000,
		First: true, Pending: "keep"})
	if err != nil {
		t.Fatal(err)
	}
	if got := api.req(0).Body; got != `{"eventId":"nba:BOS@NYK-20261221","legs":[{"type":"moneyline","selection":"Boston Celtics"}],`+
		`"deadlineMs":8000,"first":true,"pending":"keep"}` {
		t.Errorf("compare body %s", got)
	}
	m := res.Meta
	if m == nil || m.First == nil || !*m.First || m.FirstBook == nil || *m.FirstBook != "hardrock" || m.FirstMs == nil || *m.FirstMs != 812 ||
		m.BooksPending == nil || *m.BooksPending != 1 || m.FirstReason != nil {
		t.Fatalf("meta %+v", m)
	}
	want := []string{"priced", "pending", "not-open-yet", "skipped"}
	for i, b := range res.Books {
		if b.Status == nil || *b.Status != want[i] {
			t.Errorf("book %d status %v, want %s", i, b.Status, want[i])
		}
	}
	if len(res.Books) != len(want) {
		t.Errorf("%d books", len(res.Books))
	}

	// A guard answered it as without first: First false, FirstReason set, the nulls nil.
	res, err = c.CompareSgp(ctx, "nba", SgpCompareParams{EventID: "e", Legs: legs, First: true, Pending: "keep"})
	if err != nil {
		t.Fatal(err)
	}
	if m := res.Meta; m == nil || m.First == nil || *m.First || m.FirstReason == nil || *m.FirstReason != "another-pending" ||
		m.FirstBook != nil || m.FirstMs != nil || m.BooksPending == nil || *m.BooksPending != 0 {
		t.Fatalf("guarded meta %+v", res.Meta)
	}

	// CONTROL: without First and Pending neither key is sent, and a response without
	// them leaves the meta fields nil.
	if _, err := c.CompareSgp(ctx, "nba", SgpCompareParams{EventID: "e", Legs: legs}); err != nil {
		t.Fatal(err)
	}
	if got := api.req(2).Body; strings.Contains(got, "first") || strings.Contains(got, "pending") {
		t.Errorf("control body %s", got)
	}
	api2 := newFakeAPI(t, ok(`{"success":true,"eventId":"e","books":[],"best":null,"meta":{"deadlineMs":6000}}`))
	plain, err := testClient(t, api2.URL).CompareSgp(ctx, "nba", SgpCompareParams{EventID: "e", Legs: legs})
	if err != nil || plain.Meta == nil || plain.Meta.First != nil || plain.Meta.FirstBook != nil || plain.Meta.BooksPending != nil {
		t.Fatalf("control meta %+v %v", plain, err)
	}
}

func TestBuildSgpNotOpenYet017(t *testing.T) {
	for _, tc := range []struct {
		name   string
		header http.Header
		body   string
		code   string
		retry  time.Duration
	}{
		{"not-open-yet", http.Header{"Retry-After": {"900"}},
			`{"success":false,"error":"BetMGM has not opened its same game parlay builder for this game yet","code":"not-open-yet","reasonCode":"not-open-yet"}`,
			"not-open-yet", 900 * time.Second},
		// CONTROL: no-price without the header gets the SDK's 2 s; not-open-yet is
		// not given that default.
		{"no-price", nil, `{"success":false,"error":"no price","code":"no-price","reasonCode":"no-price"}`, SgpNoPriceCode, 2 * time.Second},
		{"not-open-yet without header", nil, `{"success":false,"error":"x","code":"not-open-yet","reasonCode":"not-open-yet"}`, "not-open-yet", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			api := newFakeAPI(t, func(*http.Request, int) (int, http.Header, string) { return 503, tc.header, tc.body })
			c := testClient(t, api.URL, WithRetry(RetryPolicy{MaxRetries: 3, BaseDelay: time.Millisecond}))
			out, err := c.BuildSgp(context.Background(), "nhl", SgpBuildParams{EventID: "e", Book: "betmgm",
				Legs: []SgpLeg{{Type: "moneyline", Selection: "x"}, {Type: "moneyline", Selection: "y"}}})
			var ae *APIError
			if out != nil || !errors.As(err, &ae) || ae.Status != 503 || ae.Code != tc.code || ae.RetryAfter != tc.retry {
				t.Fatalf("out %+v err %#v", out, err)
			}
			if api.count() != 1 {
				t.Fatalf("%d requests, want 1 (never retried)", api.count())
			}
		})
	}
}

func TestBet365V2MarketSources017(t *testing.T) {
	// The shape GET /api/v2/bet365/nba sends: bet365's own entries, then bet365 US's
	// under us- keys, and a meta whose defaultExcluded is a count (it does not fit the
	// shared V2Meta.DefaultExcluded, so the decode takes its lenient pass).
	const board = `{"success":true,"sport":"nba","marketCount":3,"totalFixtures":9,"totalOutcomes":120,"etag":"abc",
		"data":{"mainlines":{"marketId":"mainlines","fixtures":[]},
			"us-player-ou":{"marketId":"player-ou","fixtures":[]},"us-points-ou":{"marketId":"points-ou","fixtures":[]}},
		"meta":{"source":"bet365-v2","cached":true,"status":"ok","cacheTimestamp":"2026-12-21T20:00:00.000Z","ageSeconds":12,
			"timestamp":"2026-12-21T20:00:12.000Z","defaultExcluded":4,
			"marketSources":{"us-player-ou":{"source":"bet365us-v2","marketId":"player-ou","cacheTimestamp":"2026-12-21T19:59:30.000Z","ageSeconds":42},
				"us-points-ou":{"source":"bet365us-v2","marketId":"points-ou","cacheTimestamp":"2026-12-21T19:58:00.000Z","ageSeconds":132}}}}`
	api := newFakeAPI(t, func(_ *http.Request, n int) (int, http.Header, string) {
		if n == 3 {
			// CONTROL: a board without borrowed entries.
			return 200, nil, `{"success":true,"sport":"nhl","data":{},"meta":{"source":"bet365-v2","status":"ok","ageSeconds":3}}`
		}
		return 200, nil, board
	})
	c := testClient(t, api.URL)
	ctx := context.Background()
	res, err := c.GetV2Markets(ctx, "bet365", "nba", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if api.req(0).Path != "/api/v2/bet365/nba" || api.req(0).Query != "" {
		t.Errorf("request %s?%s", api.req(0).Path, api.req(0).Query)
	}
	ms := res.Meta.MarketSources
	if len(ms) != 2 {
		t.Fatalf("marketSources %+v", ms)
	}
	if got := ms["us-player-ou"]; got != (Bet365V2MarketSource{Source: "bet365us-v2", MarketID: "player-ou",
		CacheTimestamp: "2026-12-21T19:59:30.000Z", AgeSeconds: 42}) {
		t.Errorf("us-player-ou %+v", got)
	}
	if got := ms["us-points-ou"]; got.MarketID != "points-ou" || got.AgeSeconds != 132 {
		t.Errorf("us-points-ou %+v", got)
	}
	// The meta around it still decodes: bet365's own age, not the borrowed entries'.
	if *res.Meta.Source != "bet365-v2" || *res.Meta.AgeSeconds != 12 || *res.Meta.Status != "ok" || res.Meta.DefaultExcluded != nil {
		t.Errorf("meta %+v", res.Meta)
	}
	if _, ok := ms["mainlines"]; ok {
		t.Error("bet365's own entry listed as borrowed")
	}
	// marketIds us-* is sent as the filter.
	if _, err := c.GetV2Markets(ctx, "bet365", "nba", "", "us-*"); err != nil || api.req(1).Query != "marketIds=us-%2A" {
		t.Errorf("filter %q %v", api.req(1).Query, err)
	}
	ctl, err := c.GetV2(ctx, "bet365", "nhl", "")
	if err != nil || ctl.Meta == nil || ctl.Meta.MarketSources != nil || *ctl.Meta.AgeSeconds != 3 {
		t.Fatalf("control %+v %v", ctl, err)
	}
	// Without the count, the first (strict) decode keeps them too.
	strict := strings.Replace(board, `"defaultExcluded":4,`, "", 1)
	if strict == board {
		t.Fatal("the board has no defaultExcluded to remove")
	}
	got, err := Decode[V2BookResponse](json.RawMessage(strict))
	if err != nil || got.Meta == nil || got.Meta.MarketSources["us-points-ou"] != (Bet365V2MarketSource{Source: "bet365us-v2",
		MarketID: "points-ou", CacheTimestamp: "2026-12-21T19:58:00.000Z", AgeSeconds: 132}) {
		t.Fatalf("strict %+v %v", got, err)
	}
}
