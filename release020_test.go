package owls

import (
	"context"
	"encoding/json"
	"testing"
)

// The 0.20.0 additions.
func TestNovigPriceBeforeAndAfterTheFee(t *testing.T) {
	var p SgpPrice
	if err := json.Unmarshal([]byte(`{"american":250,"decimal":3.5,"isSGM":true,"legs":2,"feeIncluded":true,"beforeFee":{"american":262,"decimal":3.62}}`), &p); err != nil {
		t.Fatal(err)
	}
	if p.FeeIncluded == nil || !*p.FeeIncluded || p.BeforeFee == nil || *p.BeforeFee.Decimal != 3.62 || *p.Decimal != 3.5 {
		t.Errorf("%+v", p)
	}
	// Control: another book's price has neither field.
	var other SgpPrice
	if err := json.Unmarshal([]byte(`{"american":205,"decimal":3.05,"isSGM":true,"legs":2}`), &other); err != nil {
		t.Fatal(err)
	}
	if other.FeeIncluded != nil || other.BeforeFee != nil {
		t.Errorf("%+v", other)
	}
}

func TestV2Requests020(t *testing.T) {
	api := newFakeAPI(t, ok(`{"success":true,"data":{},"meta":{"status":"ok","missingMarkets":{
		"most-180s":{"reason":"closed","since":"2026-12-29T18:00:00Z","checkedAt":"2026-12-29T19:00:00Z"},
		"match-double":{"reason":"unconfirmed"}}}}`))
	c, ctx := testClient(t, api.URL), context.Background()
	darts, err := c.GetV2(ctx, "bet365", "darts", "pdc-world-championship")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.GetMyBookieV2Live(ctx, "nba"); err != nil {
		t.Fatal(err)
	}
	if _, err := c.GetV2(ctx, "betmgm", "soccer", "premier-league"); err != nil {
		t.Fatal(err)
	}
	for i, want := range []string{
		"/api/v2/bet365/darts?league=pdc-world-championship",
		"/api/v2/mybookie/nba?live=true",
		"/api/v2/betmgm/soccer?league=premier-league",
	} {
		if r := api.req(i); r.Path+"?"+r.Query != want {
			t.Errorf("request %d: %s?%s, want %s", i, r.Path, r.Query, want)
		}
	}
	mm := darts.Meta.MissingMarkets
	if len(mm) != 2 || *mm["most-180s"].Reason != "closed" || mm["most-180s"].Since == nil || mm["match-double"].Since != nil {
		t.Errorf("%+v", mm)
	}
}

func TestChangesOnlyProps(t *testing.T) {
	for want, f := range map[string]PropsFilter{
		`{"sports":["nba"],"changesOnly":true}`: {Sports: []string{"nba"}, ChangesOnly: true},
		`{"sports":["nba"]}`:                    {Sports: []string{"nba"}},
	} {
		if b, _ := json.Marshal(f); string(b) != want {
			t.Errorf("%s, want %s", b, want)
		}
	}
	known := knownEvents()
	if !known[EventFanDuelPropsChanges] || !known[EventCaesarsPropsChanges] || known["betmgm-props-changes"] {
		t.Error("props-changes events")
	}
	m, err := Decode[PropsChangesPayload]([]byte(`{"book":"fanduel","seq":2,"full":false,"timestamp":"2026-12-29T19:00:00.000Z",
		"games":[{"sport":"nba","gameId":"g","removedPropIds":["1"],"props":[{"propId":"2","playerName":"P","category":"points","line":20.5,"changedAt":null}]}],
		"removedGames":[{"sport":"nba","gameId":"old"}]}`))
	if err != nil {
		t.Fatal(err)
	}
	if *m.Full || m.Games[0].RemovedPropIds[0] != "1" || *m.Games[0].Props[0].PropID != "2" || m.Games[0].Props[0].ChangedAt != nil || *m.RemovedGames[0].GameID != "old" {
		t.Errorf("%+v", m)
	}
}
