package owls

import (
	"context"
	"encoding/json"
	"net/http"
	"reflect"
	"strings"
	"testing"
)

// The 0.19.0 additions. The order books are the API's answers of 2026-12-25, cut to one market.
func TestOrderBooks019(t *testing.T) {
	const kalshi = `{"success":true,"book":"kalshi","sport":"nba","count":1,"total":62,"incomplete":true,
		"missing":[{"id":"kxnbagame-x","reason":"not_loaded"}],"nextCursor":"kxnbagame-26dec25dengsw-den",
		"data":{"kxnbagame-26dec25dengsw-den":{"ticker":"KXNBAGAME-26DEC25DENGSW-DEN","league":"kxnbagame",
		"orderbook_fp":{"yes_dollars":[["0.0100","5000.00"],["0.5500","120.00"]],"no_dollars":[["0.4400","75.00"]]},
		"updatedAt":"2026-12-25T16:00:00.000Z","snapshotAt":"2026-12-25T15:00:00.000Z","resyncing":false}},
		"meta":{"source":"kalshi-orderbook","timestamp":"2026-12-25T16:00:01.000Z"}}`
	const poly = `{"success":true,"book":"polymarketus","sport":"nfl","count":1,"total":1,"incomplete":false,"missing":[],"nextCursor":null,
		"data":{"m-1":{"fetchedAt":"2026-12-25T16:00:00.000Z","marketData":{"marketSlug":"m-1","state":"OPEN",
		"bids":[{"px":{"value":"0.41","currency":"USD"},"qty":"10"}],"offers":[]}}},"meta":{"source":"polymarketus-orderbook","maxAgeSeconds":5}}`
	api := newFakeAPI(t, func(r *http.Request, _ int) (int, http.Header, string) {
		if strings.Contains(r.URL.Path, "polymarketus") {
			return 200, nil, poly
		}
		return 200, nil, kalshi
	})
	c, ctx := testClient(t, api.URL), context.Background()
	k, err := c.GetKalshiV2OrderBook(ctx, "nba", V2OrderBookParams{League: "kxnbagame", Limit: 1, After: "a b"})
	if err != nil {
		t.Fatal(err)
	}
	if r := api.req(0); r.Path != "/api/v2/kalshi/nba/orderbook" || r.Query != "after=a+b&league=kxnbagame&limit=1" {
		t.Errorf("%s?%s", r.Path, r.Query)
	}
	b := k.Data["kxnbagame-26dec25dengsw-den"]
	if b.OrderbookFp == nil || !reflect.DeepEqual(b.OrderbookFp.YesDollars[1], []interface{}{"0.5500", "120.00"}) ||
		k.NextCursor == nil || *k.Total != 62 || *k.Missing[0].Reason != "not_loaded" {
		t.Errorf("%+v", k)
	}
	p, err := c.GetPolymarketUsV2OrderBook(ctx, "nfl", V2OrderBookParams{MarketIDs: []string{"m-1", "m-2"}})
	if err != nil {
		t.Fatal(err)
	}
	if r := api.req(1); r.Path != "/api/v2/polymarketus/nfl/orderbook" || r.Query != "marketIds=m-1%2Cm-2" {
		t.Errorf("%s?%s", r.Path, r.Query)
	}
	if md := p.Data["m-1"].MarketData; md == nil || *md.Bids[0].Px.Value != "0.41" || *md.Bids[0].Qty != "10" || p.NextCursor != nil {
		t.Errorf("%+v", p)
	}
}

func TestRelease019(t *testing.T) {
	if !knownEvents()[V2EventName("betparx")] {
		t.Error("betparx-v2-update is not a known event")
	}
	all := V2LeagueFilter(`"*"`)
	got, err := json.Marshal(V2Subscription{
		Betparx:    &BetparxV2BookSubscription{Nba: &all},
		Draftkings: &DraftKingsV2BookSubscription{Nfl: &all, Board: Ptr(true)},
	})
	if err != nil || string(got) != `{"betparx":{"nba":"*"},"draftkings":{"board":true,"nfl":"*"}}` {
		t.Errorf("%s %v", got, err)
	}
	u, err := decodeInto[V2Update]([]byte(`{"sport":"nfl","league":"nfl","marketId":"props-1000","removed":true}`))
	if v, _ := u.(*V2Update); err != nil || v.Removed == nil || !*v.Removed || *v.MarketID != "props-1000" || v.Data != nil {
		t.Errorf("%+v %v", u, err)
	}
	u, _ = decodeInto[V2Update]([]byte(`{"marketId":"main","data":{"a":1}}`)) // CONTROL
	if u.(*V2Update).Removed != nil {
		t.Error("a changed entry reads as removed")
	}
	if body, _ := json.Marshal(SgpBuildParams{EventID: "1", Book: "betparx", Fresh: true}); !strings.Contains(string(body), `"fresh":true`) {
		t.Errorf("%s", body)
	}
	if body, _ := json.Marshal(SgpBuildParams{EventID: "1"}); strings.Contains(string(body), "fresh") { // CONTROL
		t.Errorf("%s", body)
	}
}
