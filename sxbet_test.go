package owls

import (
	"context"
	"encoding/json"
	"math"
	"math/big"
	"strings"
	"testing"
)

func sxLevel(p, size string) *SxBetLevel { return &SxBetLevel{PercentageOdds: p, Size: size} }

func near(a, b float64) bool { return math.Abs(a-b) <= 1e-12*math.Max(1, math.Abs(b)) }

// TestSxBetBackPrices checks the conversion from the maker frame on the brief's worked
// example and the exact-half controls, where a float round would be off by one.
func TestSxBetBackPrices(t *testing.T) {
	row := SxBetBestOdds{
		MarketHash: "0xabc",
		OutcomeOne: sxLevel("39875000000000000000", "190640000"),
		OutcomeTwo: sxLevel("59000000000000000000", "5698520000"),
	}
	one, two, err := SxBetBackPrices(row)
	if err != nil || one == nil || two == nil {
		t.Fatalf("SxBetBackPrices: %+v %+v %v", one, two, err)
	}
	// Outcome one is backed against the maker on outcome TWO (0.59): 0.41.
	if one.Probability != 0.41 || !near(one.Decimal, 1/0.41) || one.American != 144 ||
		one.MaxStake.String() != "3959988474" || one.MaxStakeUSDC != 3959.988474 {
		t.Errorf("outcome one: %+v", *one)
	}
	// Outcome two against the maker on outcome one (0.39875): 0.60125, -151.
	if two.Probability != 0.60125 || !near(two.Decimal, 1/0.60125) || two.American != -151 ||
		two.MaxStake.String() != "287454043" || two.MaxStakeUSDC != 287.454043 {
		t.Errorf("outcome two: %+v", *two)
	}

	for _, tc := range []struct {
		maker    string
		american int
	}{
		{"68000000000000000000", 213},         // back 0.32: 212.5 exactly, half up
		{"93600000000000000000", 1463},        // back 0.064: 1462.5 exactly
		{"32000000000000000000", -213},        // back 0.68: -212.5 exactly
		{"50000000000000000000", -100},        // back 0.5
		{"59000000000000000000", 144},         // 143.90...
		{"39875000000000000000", -151},        // -150.83...
		{"99999999999999999999", math.MaxInt}, // saturates
	} {
		p, err := SxBetBackPrice(sxLevel(tc.maker, "1000000"))
		if err != nil || p == nil || p.American != tc.american {
			t.Errorf("maker %s: %+v %v, want American %d", tc.maker, p, err, tc.american)
		}
	}

	// No price: no level, or a probability not strictly between 0 and 1e20.
	for _, l := range []*SxBetLevel{nil, sxLevel("0", "5"), sxLevel("100000000000000000000", "5"), sxLevel("200000000000000000000", "5")} {
		if p, err := SxBetBackPrice(l); p != nil || err != nil {
			t.Errorf("%+v: %+v %v, want nil, nil", l, p, err)
		}
	}
	// A side with no order on the other side is nil, the other still priced.
	one, two, err = SxBetBackPrices(SxBetBestOdds{OutcomeTwo: sxLevel("59000000000000000000", "1")})
	if err != nil || one == nil || two != nil {
		t.Errorf("one-sided row: %+v %+v %v", one, two, err)
	}
	// Malformed strings are errors, on either field and either side.
	for _, bad := range []string{"", "-1", "+5", " 5", "5.0", "1e20", "0x10", "١٢"} {
		if _, err := SxBetBackPrice(sxLevel(bad, "1")); err == nil {
			t.Errorf("percentageOdds %q: no error", bad)
		}
		if _, err := SxBetBackPrice(sxLevel("59000000000000000000", bad)); err == nil {
			t.Errorf("size %q: no error", bad)
		}
		if _, _, err := SxBetBackPrices(SxBetBestOdds{OutcomeOne: sxLevel(bad, "1")}); err == nil {
			t.Errorf("row outcomeOne %q: no error", bad)
		}
		if _, err := SxBetProbability(bad); err == nil {
			t.Errorf("SxBetProbability(%q): no error", bad)
		}
		if _, err := SxBetUSDC(bad); err == nil {
			t.Errorf("SxBetUSDC(%q): no error", bad)
		}
	}
}

func TestSxBetProbabilityAndUSDC(t *testing.T) {
	if !IsSxBetOddsKey("odds-l19767209") || IsSxBetOddsKey("l19767209") || IsSxBetOddsKey("") {
		t.Error("IsSxBetOddsKey")
	}
	if p, err := SxBetProbability("59000000000000000000"); err != nil || p != 0.59 {
		t.Errorf("probability: %v %v", p, err)
	}
	if p, err := SxBetProbability("100000000000000000000"); err != nil || p != 1 {
		t.Errorf("probability 1e20: %v %v", p, err)
	}
	if _, err := SxBetProbability("100000000000000000001"); err == nil {
		t.Error("probability above 1e20: no error")
	}
	if v, err := SxBetUSDC("5698520000"); err != nil || v != 5698.52 {
		t.Errorf("usdc: %v %v", v, err)
	}
	if v, err := SxBetUSDC("0"); err != nil || v != 0 {
		t.Errorf("usdc 0: %v %v", v, err)
	}
}

// TestSxBetBoardDecodes reads a real SX Bet board (an EPL game captured from the API on
// 2026-12-01, two of its markets): GetV2 sends it, the entries decode by key into
// SxBetEvent and SxBetOdds, and each priced row converts.
func TestSxBetBoardDecodes(t *testing.T) {
	body := fixture(t, "sxbet-v2-board.json")
	api := newFakeAPI(t, ok(body))
	c := testClient(t, api.URL)
	res, err := c.GetV2(context.Background(), "sxbet", "soccer", "english-premier-league-29")
	if err != nil {
		t.Fatal(err)
	}
	if got := api.req(0).Path + "?" + api.req(0).Query; got != "/api/v2/sxbet/soccer?league=english-premier-league-29" {
		t.Errorf("requested %s", got)
	}
	if res.Meta == nil || res.Meta.Source == nil || *res.Meta.Source != "sxbet-v2" || res.Data == nil {
		t.Fatalf("meta: %+v", res.Meta)
	}
	var data map[string]json.RawMessage
	if err := json.Unmarshal(*res.Data, &data); err != nil {
		t.Fatal(err)
	}
	var events []*SxBetEvent
	var odds []*SxBetOdds
	for key, raw := range data {
		if IsSxBetOddsKey(key) {
			o, err := Decode[SxBetOdds](raw)
			if err != nil {
				t.Fatal(err)
			}
			if "odds-"+strings.ToLower(o.EventID) != key {
				t.Errorf("odds key %s, eventId %s", key, o.EventID)
			}
			odds = append(odds, o)
		} else {
			e, err := Decode[SxBetEvent](raw)
			if err != nil {
				t.Fatal(err)
			}
			if strings.ToLower(e.EventID) != key {
				t.Errorf("event key %s, eventId %s", key, e.EventID)
			}
			events = append(events, e)
		}
	}
	if len(events) != 1 || len(odds) != 1 {
		t.Fatalf("%d events, %d odds entries", len(events), len(odds))
	}
	e, o := events[0], odds[0]
	if e.League.Key != "english-premier-league-29" || e.League.SxLeagueID != 29 || e.Fixture == nil ||
		e.Fixture.ParticipantOneName != "Chelsea" || e.Fixture.Status != 1 || len(e.Markets) != 2 || string(e.LiveScore) != "null" {
		t.Errorf("event: %+v", e)
	}
	m := e.Markets[0]
	if m.OutcomeOneName != "Chelsea -0.25" || m.Type != 3 || m.Line == nil || *m.Line != -0.25 ||
		m.MainLine == nil || *m.MainLine || m.SportXEventID != "L20985438" || m.LeagueID != 29 {
		t.Errorf("market: %+v", m)
	}
	if o.OddsAt == nil || *o.OddsAt != 1796164224183 || len(o.BestOdds) != 2 {
		t.Fatalf("odds: %+v", o)
	}
	row, ok := o.BestOdds[m.MarketHash]
	if !ok {
		t.Fatalf("no row for %s", m.MarketHash)
	}
	one, two, err := SxBetBackPrices(row)
	if err != nil || one == nil || two == nil {
		t.Fatalf("%+v %+v %v", one, two, err)
	}
	// Chelsea -0.25 against the maker on Crystal Palace +0.25 at 0.29: 0.71, -245
	// (244.83), 25 USDC * 0.71 / 0.29.
	if one.Probability != 0.71 || one.American != -245 || one.MaxStake.Cmp(big.NewInt(61206896)) != 0 {
		t.Errorf("Chelsea -0.25: %+v", *one)
	}
	// Crystal Palace +0.25 against the maker on Chelsea at 0.66375: 0.33625, +197.
	if two.Probability != 0.33625 || two.American != 197 || two.MaxStake.Cmp(big.NewInt(12664783)) != 0 {
		t.Errorf("Crystal Palace +0.25: %+v", *two)
	}
}

// TestSxBetV2UpdateDecodes reads an sxbet-v2-update the way the README shows: whole
// entries in Markets, odds-* entries decoded into SxBetOdds, RemovedIds.
func TestSxBetV2UpdateDecodes(t *testing.T) {
	raw := json.RawMessage(`{"sport":"nba","league":"nba","leagueName":"NBA","timestamp":1796164224183,
		"removedIds":["l19000000","odds-l19000000"],
		"markets":[{"marketId":"odds-l21010928","hash":"h1","kind":"event","data":{"eventId":"L21010928","oddsAt":1796164204826,
			"bestOdds":{"0x39033a":{"marketHash":"0x39033a","outcomeOne":null,"outcomeTwo":null},
				"0xf80aa2":{"marketHash":"0xf80aa2","outcomeOne":{"percentageOdds":"40250000000000000000","size":"2125000000"},
					"outcomeTwo":{"percentageOdds":"58625000000000000000","size":"12410000"}}}}}]}`)
	u, err := Decode[V2Update](raw)
	if err != nil || u.Markets == nil || u.RemovedIds == nil {
		t.Fatalf("%+v %v", u, err)
	}
	var entries []struct {
		MarketID string          `json:"marketId"`
		Kind     string          `json:"kind"`
		Data     json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(*u.Markets, &entries); err != nil || len(entries) != 1 || entries[0].Kind != "event" {
		t.Fatalf("%+v %v", entries, err)
	}
	o, err := Decode[SxBetOdds](entries[0].Data)
	if err != nil {
		t.Fatal(err)
	}
	if one, two, err := SxBetBackPrices(o.BestOdds["0x39033a"]); one != nil || two != nil || err != nil {
		t.Errorf("unpriced row: %+v %+v %v", one, two, err)
	}
	one, two, err := SxBetBackPrices(o.BestOdds["0xf80aa2"])
	// Outcome one against the maker at 0.58625: 0.41375, +142 (141.69); outcome two
	// against 0.4025: 0.5975, -148 (148.45).
	if err != nil || one == nil || two == nil || one.Probability != 0.41375 || one.American != 142 || two.American != -148 {
		t.Errorf("prices %+v %+v %v", one, two, err)
	}
}
