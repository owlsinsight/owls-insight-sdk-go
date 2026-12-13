package owls

import (
	"context"
	"encoding/json"
	"math"
	"net/http"
	"os"
	"strings"
	"testing"
)

func smLevel(price, quantity string) SmarketsLevel {
	return SmarketsLevel{Price: json.Number(price), Quantity: json.Number(quantity)}
}

// smarketsBoard decodes a v2 body's Data into Smarkets games by key.
func smarketsBoard(t *testing.T, res *V2BookResponse) map[string]*SmarketsGame {
	t.Helper()
	if res.Data == nil {
		t.Fatal("no data")
	}
	var data map[string]json.RawMessage
	if err := json.Unmarshal(*res.Data, &data); err != nil {
		t.Fatal(err)
	}
	out := map[string]*SmarketsGame{}
	for key, raw := range data {
		g, err := Decode[SmarketsGame](raw)
		if err != nil {
			t.Fatalf("%s: %v", key, err)
		}
		if key != "game-"+g.EventID {
			t.Errorf("entry %s holds event %s", key, g.EventID)
		}
		out[key] = g
	}
	return out
}

// TestSmarketsBoardPrices reads real Smarkets bodies (fixtures/smarkets-v2.json: the
// EPL board, the soccer leagues index and a merged soccer body asked with one marketIds
// id, read from the API on 2026-12-13 UTC and trimmed to a few markets; copied from the
// Python SDK's tests). Each contract's back and lay prices are checked against values
// worked out by hand from its book (the stakes as quantity x price / 1e8 GBP).
func TestSmarketsBoardPrices(t *testing.T) {
	var fx struct {
		Board         json.RawMessage `json:"board"`
		SoccerLeagues json.RawMessage `json:"soccerLeagues"`
		SoccerMerged  json.RawMessage `json:"soccerMerged"`
	}
	if err := json.Unmarshal([]byte(fixture(t, "smarkets-v2.json")), &fx); err != nil {
		t.Fatal(err)
	}
	api := newFakeAPI(t, func(r *http.Request, n int) (int, http.Header, string) {
		switch n {
		case 1:
			return 200, nil, string(fx.Board)
		case 2:
			return 200, nil, string(fx.SoccerLeagues)
		default:
			return 200, nil, string(fx.SoccerMerged)
		}
	})
	c := testClient(t, api.URL)
	ctx := context.Background()
	board, err := c.GetV2(ctx, "smarkets", "soccer", "epl")
	if err != nil {
		t.Fatal(err)
	}
	leagues, err := c.GetV2Leagues(ctx, "smarkets", "soccer")
	if err != nil {
		t.Fatal(err)
	}
	merged, err := c.GetV2Markets(ctx, "smarkets", "soccer", "", "game-45472948")
	if err != nil {
		t.Fatal(err)
	}
	for i, want := range []string{"/api/v2/smarkets/soccer?league=epl", "/api/v2/smarkets/soccer/leagues",
		"/api/v2/smarkets/soccer?marketIds=game-45472948"} {
		r := api.req(i)
		if got := strings.TrimSuffix(r.Path+"?"+r.Query, "?"); got != want {
			t.Errorf("request %d: %s, want %s", i, got, want)
		}
	}
	if *board.Meta.Source != "smarkets-v2" || *board.Meta.Status != "ok" || *board.League != "epl" {
		t.Errorf("board meta %+v", board.Meta)
	}
	if *leagues.LeagueCount < 1 || *leagues.Leagues[0].LeagueKey == "" || *leagues.Meta.Source != "smarkets-v2" {
		t.Errorf("leagues %+v", leagues)
	}
	if merged.League != nil || !*merged.Meta.Merged || len(merged.Leagues) != 1 || *merged.Leagues[0].LeagueKey != "epl" ||
		merged.Leagues[0].MarketIds[0] != "game-45472948" || *merged.Meta.MarketsFilteredOut != 210 {
		t.Errorf("merged %+v / %+v", merged, merged.Meta)
	}

	games := smarketsBoard(t, board)
	for k, g := range smarketsBoard(t, merged) {
		games[k] = g
	}
	g := games["game-45472936"]
	if g == nil || g.EventName != "Crystal Palace vs Man Utd" || *g.State != "upcoming" || g.League != "epl" || len(g.Markets) != 3 {
		t.Fatalf("game %+v", g)
	}
	m := g.Markets[1]
	if m.MarketType.Name != "OVER_UNDER" || m.MarketType.Param != "0.5" || m.State != "open" || len(m.Contracts) != 2 ||
		m.Contracts[0].ContractType.Name != "UNDER" || m.Contracts[0].MarketID != m.ID {
		t.Errorf("market %+v", m)
	}
	if amad := g.Markets[2].Contracts[1]; amad.ContractType.Name != "NAMED_COMPETITOR" || amad.ContractType.Param != "1148142" ||
		amad.CompetitorID != nil || amad.Bids == nil || len(amad.Bids) != 0 {
		t.Errorf("contract %+v", amad)
	}

	type side struct {
		price, quantity int64
		american        int
		stake, liab     float64 // BackStakeGBP, LayLiabilityGBP
	}
	want := map[string][2]*side{ // contract name -> back, lay; nil: no price
		"Crystal Palace":  {{3077, 5939082, 225, 182.74555314, 411.16264686}, {3030, 80210174, 230, 2430.3682722, 5590.6491278}},
		"Man Utd":         {{4425, 150076873, 126, 6640.90163025, 8366.78566975}, {4348, 53486817, 130, 2325.60680316, 3023.07489684}},
		"Under 0.5 goals": {{455, 60272167, 2098, 274.23835985, 5752.97834015}, {417, 5753863, 2298, 23.99360871, 551.39269129}},
		"Over 0.5 goals":  {{9615, 1272673, -2497, 122.36750895, 4.89979105}, {9434, 21548335, -1667, 2032.8699239, 121.9635761}},
		"Adam Wharton":    {{556, 4640807, 1699, 25.80288692, 438.27781308}, {526, 1721273, 1801, 9.05389598, 163.07340402}},
		"Amad Diallo":     {{2381, 885943, 320, 21.09430283, 67.49999717}, nil},
		"Carlos Baleba":   {nil, nil},
		"Hull City":       {{2083, 866236, 380, 18.04369588, 68.57990412}, {2041, 33862627, 390, 691.13621707, 2695.12648293}},
		"Tottenham":       {{5348, 373971, -115, 19.99996908, 17.39713092}, {5319, 28834997, -114, 1533.73349043, 1349.76620957}},
	}
	seen := 0
	for _, g := range games {
		for _, m := range g.Markets {
			for _, ct := range m.Contracts {
				w, ok := want[ct.Name]
				if !ok {
					continue
				}
				seen++
				back, lay := SmarketsBackPrice(ct), SmarketsLayPrice(ct)
				for i, got := range []*SmarketsPrice{back, lay} {
					exp := w[i]
					if (got == nil) != (exp == nil) {
						t.Errorf("%s side %d: got %+v, want %+v", ct.Name, i, got, exp)
						continue
					}
					if got == nil {
						continue
					}
					if got.Price != exp.price || got.Quantity != exp.quantity || got.American != exp.american ||
						got.BackStakeGBP != exp.stake || got.LayLiabilityGBP != exp.liab ||
						got.Probability != float64(exp.price)/10000 || got.Decimal != 10000/float64(exp.price) ||
						got.PotGBP != float64(exp.quantity)/10000 {
						t.Errorf("%s side %d: %+v, want %+v", ct.Name, i, *got, *exp)
					}
					// The pot splits into the two stakes.
					if math.Abs(got.BackStakeGBP+got.LayLiabilityGBP-got.PotGBP) > 1e-9*got.PotGBP {
						t.Errorf("%s side %d: %v + %v != %v", ct.Name, i, got.BackStakeGBP, got.LayLiabilityGBP, got.PotGBP)
					}
				}
			}
		}
	}
	if seen != len(want) {
		t.Errorf("checked %d contracts, want %d", seen, len(want))
	}
	// The brief's example: offer 3077 with quantity 5939082 backs up to 182.75 GBP at decimal 3.25.
	back := SmarketsBackPrice(g.Markets[0].Contracts[0])
	if math.Round(back.BackStakeGBP*100)/100 != 182.75 || math.Round(back.Decimal*100)/100 != 3.25 || back.PotGBP != 593.9082 {
		t.Errorf("worked example %+v", *back)
	}
}

// TestSmarketsPriceControls: the best level is picked by price in any order, an empty
// side is no price, invalid levels (a price that is not an integer from 1 to 9999, a
// quantity that is not a positive integer) are skipped by the pickers and refused by
// the single-price conversions, and American odds round half away from zero on the
// exact ratio.
func TestSmarketsPriceControls(t *testing.T) {
	levels := []SmarketsLevel{smLevel("3125", "1"), smLevel("3077", "2"), smLevel("3279", "3"), smLevel("3175", "4")}
	// CONTROL: every order of the same book gives the same best levels.
	var perm func([]SmarketsLevel, int)
	n := 0
	perm = func(a []SmarketsLevel, k int) {
		if k == len(a) {
			n++
			c := SmarketsContract{Offers: append([]SmarketsLevel(nil), a...), Bids: append([]SmarketsLevel(nil), a...)}
			if back := SmarketsBackPrice(c); back == nil || back.Price != 3077 || back.Quantity != 2 {
				t.Fatalf("order %v: back %+v", a, back)
			}
			if lay := SmarketsLayPrice(c); lay == nil || lay.Price != 3279 || lay.Quantity != 3 {
				t.Fatalf("order %v: lay %+v", a, lay)
			}
			return
		}
		for i := k; i < len(a); i++ {
			a[k], a[i] = a[i], a[k]
			perm(a, k+1)
			a[k], a[i] = a[i], a[k]
		}
	}
	perm(append([]SmarketsLevel(nil), levels...), 0)
	if n != 24 {
		t.Fatalf("checked %d orders", n)
	}
	// The first of two levels at the same price is kept.
	if back := SmarketsBackPrice(SmarketsContract{Offers: []SmarketsLevel{smLevel("3000", "7"), smLevel("3000", "8")}}); back.Quantity != 7 {
		t.Errorf("tie: %+v", back)
	}

	// Empty sides: nil and [] are no price.
	for _, c := range []SmarketsContract{{}, {Bids: []SmarketsLevel{}, Offers: []SmarketsLevel{}}} {
		if back, lay := SmarketsBackPrice(c), SmarketsLayPrice(c); back != nil || lay != nil {
			t.Errorf("empty %+v: %+v %+v", c, back, lay)
		}
	}
	// Offers only (common: nobody bids): a back price and no lay price.
	if back, lay := SmarketsBackPrice(SmarketsContract{Offers: levels}), SmarketsLayPrice(SmarketsContract{Offers: levels}); back.Price != 3077 || lay != nil {
		t.Errorf("offers only: %+v %+v", back, lay)
	}

	// Invalid levels are skipped, never an error: a price that is not an integer from
	// 1 to 9999, or a quantity that is not a positive integer. Each would otherwise be
	// the best level on both sides (lowest offer 1, highest bid 9999).
	invalid := []SmarketsLevel{
		smLevel("0", "5"), smLevel("10000", "5"), smLevel("-5", "5"), smLevel("12000", "5"),
		smLevel("", "5"), smLevel("30.77", "5"), smLevel("3077.0", "5"), smLevel("1e3", "5"), smLevel("abc", "5"),
		smLevel("99999999999999999999", "5"),
		smLevel("1", "0"), smLevel("9999", "0"), smLevel("1", "-1"), smLevel("9999", "-1"), smLevel("1", "1.5"),
		smLevel("9999", ""), smLevel("1", "x"),
	}
	if back, lay := SmarketsBackPrice(SmarketsContract{Offers: invalid}), SmarketsLayPrice(SmarketsContract{Bids: invalid}); back != nil || lay != nil {
		t.Errorf("invalid only: %+v %+v", back, lay)
	}
	mixed := append(append([]SmarketsLevel(nil), invalid...), smLevel("4000", "5"), smLevel("2000", "6"), smLevel("6000", "7"))
	back, lay := SmarketsBackPrice(SmarketsContract{Offers: mixed}), SmarketsLayPrice(SmarketsContract{Bids: mixed})
	if back == nil || lay == nil || back.Price != 2000 || back.Quantity != 6 || lay.Price != 6000 || lay.Quantity != 7 {
		t.Errorf("mixed: %+v %+v", back, lay)
	}
	// The edges of the valid range are kept.
	edges := []SmarketsLevel{smLevel("1", "1"), smLevel("9999", "1")}
	if back, lay := SmarketsBackPrice(SmarketsContract{Offers: edges}), SmarketsLayPrice(SmarketsContract{Bids: edges}); back.Price != 1 ||
		back.American != 999900 || lay.Price != 9999 || lay.American != -999900 {
		t.Errorf("edges: %+v %+v", back, lay)
	}
	// Decoded from JSON: a missing, null or fractional value is skipped instead of
	// failing the decode.
	var c SmarketsContract
	if err := json.Unmarshal([]byte(`{"bids":[{"price":3030},{"price":2941,"quantity":3275044}],
		"offers":[{"price":30.77,"quantity":5},{"price":3125,"quantity":null},{"price":3175,"quantity":14080050}]}`), &c); err != nil {
		t.Fatal(err)
	}
	if back, lay := SmarketsBackPrice(c), SmarketsLayPrice(c); back == nil || back.Price != 3175 || lay == nil || lay.Price != 2941 {
		t.Errorf("decoded: %+v %+v", back, lay)
	}

	// The single-price conversions refuse what the pickers skip.
	if p, err := SmarketsLevelPrice(nil); p != nil || err != nil {
		t.Errorf("nil level: %+v %v", p, err)
	}
	for _, bad := range []string{"0", "10000", "-5", "12000", "", "30.77", "3077.0", "1e3", "abc", "99999999999999999999"} {
		if p, err := SmarketsLevelPrice(&SmarketsLevel{Price: json.Number(bad), Quantity: "1"}); p != nil || err == nil {
			t.Errorf("SmarketsLevelPrice price %q: %+v, no error", bad, p)
		}
		if _, err := SmarketsProbability(json.Number(bad)); err == nil {
			t.Errorf("SmarketsProbability(%q): no error", bad)
		}
	}
	for _, bad := range []string{"-1", "1.5", "", "x"} {
		if p, err := SmarketsLevelPrice(&SmarketsLevel{Price: "3077", Quantity: json.Number(bad)}); p != nil || err == nil {
			t.Errorf("SmarketsLevelPrice quantity %q: %+v, no error", bad, p)
		}
	}
	// A zero quantity converts (an empty pot); only the pickers skip it.
	if p, err := SmarketsLevelPrice(&SmarketsLevel{Price: "3077", Quantity: "0"}); err != nil || p.PotGBP != 0 || p.BackStakeGBP != 0 || p.LayLiabilityGBP != 0 {
		t.Errorf("quantity 0: %+v %v", p, err)
	}

	// American odds: the magnitude rounded half up on the exact ratio, then the sign
	// (integers, so a float round cannot land one off on an exact half).
	for _, tc := range []struct {
		price    string
		american int
	}{
		{"3200", 213},  // +212.5 exactly
		{"6800", -213}, // -212.5 exactly
		{"640", 1463},  // +1462.5 exactly
		{"9360", -1463},
		{"5000", -100}, // even money
		{"6000", -150}, // exactly -150
		{"4000", 150},  // exactly +150
		{"3077", 225},  // 224.99...
		{"5348", -115}, // -114.95...
		{"9999", -999900},
		{"1", 999900},
	} {
		p, err := SmarketsLevelPrice(&SmarketsLevel{Price: json.Number(tc.price), Quantity: "1"})
		if err != nil || p == nil || p.American != tc.american {
			t.Errorf("price %s: %+v %v, want American %d", tc.price, p, err, tc.american)
		}
	}

	for _, tc := range []struct {
		in   string
		want float64
	}{{"3077", 0.3077}, {"1", 0.0001}, {"9999", 0.9999}} {
		if p, err := SmarketsProbability(json.Number(tc.in)); err != nil || p != tc.want {
			t.Errorf("SmarketsProbability(%s) = %v %v", tc.in, p, err)
		}
	}
}

// TestSmarketsLevelDecode: a level decodes without ever failing, keeping a field only
// when it is a bare JSON number, so a quoted number, true or a non-object level is
// skipped by the pickers (as the TypeScript, Python and Kotlin SDKs skip it) and never
// fails the decode of the whole game. Each bad level sits next to a good one, which
// must win; it would be the best level if it were read as a number.
func TestSmarketsLevelDecode(t *testing.T) {
	for _, tc := range []struct {
		name, offers, bids string
		back, lay          int64 // 0: no price
	}{
		{"quoted price", `[{"price":"2900","quantity":100},{"price":3100,"quantity":100}]`,
			`[{"price":"3500","quantity":5},{"price":3400,"quantity":7}]`, 3100, 3400},
		{"quoted quantity", `[{"price":2900,"quantity":"100"},{"price":3100,"quantity":100}]`,
			`[{"price":3500,"quantity":"100"},{"price":3400,"quantity":7}]`, 3100, 3400},
		{"true fields", `[{"price":true,"quantity":100},{"price":2900,"quantity":true},{"price":3100,"quantity":100}]`,
			`[{"price":3500,"quantity":false},{"price":3400,"quantity":7}]`, 3100, 3400},
		{"true level", `[true,{"price":3100,"quantity":100}]`, `[{"price":3400,"quantity":7},false]`, 3100, 3400},
		{"non-object levels", `["2900",2900,[2900,100],null,{"price":3100,"quantity":100}]`,
			`[{"price":3400,"quantity":7},"abc",{"price":{"v":3500},"quantity":5}]`, 3100, 3400},
		// CONTROL: bare numbers still parse, and win when they are the best.
		{"bare numbers", `[{"price":2900,"quantity":100},{"price":3100,"quantity":100}]`,
			`[{"price":3500,"quantity":5},{"price":3400,"quantity":7}]`, 2900, 3500},
		{"only bad levels", `[{"price":"2900","quantity":100},true]`, `["x",{"price":3400,"quantity":"7"}]`, 0, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			raw := `{"event_id":"1","event_name":"A vs B","start":null,"state":"live","sport":"soccer","league":"epl","market_count":1,
				"markets":[{"id":"m","event_id":"1","market_type":{"name":"WINNER_3_WAY"},"contracts":[
					{"id":"c","market_id":"m","name":"A","contract_type":{"name":"HOME"},"offers":` + tc.offers + `,"bids":` + tc.bids + `}]}]}`
			g, err := Decode[SmarketsGame]([]byte(raw))
			if err != nil {
				t.Fatalf("the game did not decode: %v", err)
			}
			ct := g.Markets[0].Contracts[0]
			for i, got := range []*SmarketsPrice{SmarketsBackPrice(ct), SmarketsLayPrice(ct)} {
				want := []int64{tc.back, tc.lay}[i]
				if (want == 0) != (got == nil) || (got != nil && got.Price != want) {
					t.Errorf("side %d: %+v, want price %d", i, got, want)
				}
			}
		})
	}
	// What a bad field decodes to: empty, which SmarketsLevelPrice refuses.
	var l SmarketsLevel
	if err := json.Unmarshal([]byte(`{"price":"3077","quantity":5939082}`), &l); err != nil || l.Price != "" || l.Quantity != "5939082" {
		t.Errorf("quoted price: %+v %v", l, err)
	}
	if p, err := SmarketsLevelPrice(&l); p != nil || err == nil {
		t.Errorf("SmarketsLevelPrice of a quoted price: %+v %v", p, err)
	}
	if err := json.Unmarshal([]byte(`[1,2]`), &l); err != nil || l != (SmarketsLevel{}) {
		t.Errorf("non-object: %+v %v", l, err)
	}
	// CONTROL: a bare number decodes unchanged, a negative one too (the pickers skip it).
	if err := json.Unmarshal([]byte(`{"price": 3077 ,"quantity":-5}`), &l); err != nil || l.Price != "3077" || l.Quantity != "-5" {
		t.Errorf("bare numbers: %+v %v", l, err)
	}

	// The integer parse takes JSON integer literals only.
	for _, bad := range []string{"+3077", "03077", "00", "-03", "-", "- 1", "3077 "} {
		if _, err := SmarketsLevelPrice(&SmarketsLevel{Price: json.Number(bad), Quantity: "1"}); err == nil {
			t.Errorf("price %q: no error", bad)
		}
		if _, err := SmarketsLevelPrice(&SmarketsLevel{Price: "3077", Quantity: json.Number(bad)}); err == nil {
			t.Errorf("quantity %q: no error", bad)
		}
		if back := SmarketsBackPrice(SmarketsContract{Offers: []SmarketsLevel{{Price: json.Number(bad), Quantity: "1"}}}); back != nil {
			t.Errorf("picker took price %q", bad)
		}
	}
	for in, want := range map[string]int64{"0": 0, "-1": -1, "3077": 3077, "5939082": 5939082} {
		if v, err := smarketsInt(json.Number(in), "x"); err != nil || v != want {
			t.Errorf("smarketsInt(%q) = %d %v", in, v, err)
		}
	}
}

// TestSmarketsReadmeMatchesExample keeps the README's Smarkets loop identical to
// ExampleSmarketsBackPrice, whose output go test checks: every line after the GetV2
// call and its error check must appear, in order, in the example.
func TestSmarketsReadmeMatchesExample(t *testing.T) {
	norm := func(b []byte) []string {
		var out []string
		for _, l := range strings.Split(string(b), "\n") {
			if l = strings.TrimSpace(l); l != "" {
				out = append(out, l)
			}
		}
		return out
	}
	readme, err := os.ReadFile("README.md")
	if err != nil {
		t.Fatal(err)
	}
	example, err := os.ReadFile("example_test.go")
	if err != nil {
		t.Fatal(err)
	}
	const start = `board, err := c.GetV2(ctx, "smarkets", "soccer", "epl")`
	i := strings.Index(string(readme), "```go\n"+start)
	if i < 0 {
		t.Fatal("the README has no Smarkets block")
	}
	block := string(readme[i+len("```go\n"):])
	block = block[:strings.Index(block, "```")]
	lines := norm([]byte(block))
	if len(lines) < 10 || lines[1] != "if err != nil {" || lines[3] != "}" {
		t.Fatalf("unexpected README block: %q", lines)
	}
	lines = lines[4:]
	ex := norm(example)
	find := func(want []string) bool {
		for j := range ex {
			if j+len(want) <= len(ex) && strings.Join(ex[j:j+len(want)], "\n") == strings.Join(want, "\n") {
				return true
			}
		}
		return false
	}
	if !find(lines) {
		t.Errorf("README Smarkets block differs from ExampleSmarketsBackPrice:\n%s", strings.Join(lines, "\n"))
	}
	// CONTROL: a changed line is caught.
	changed := append([]string(nil), lines...)
	changed[len(changed)-3] += " "
	if find(changed) {
		t.Error("control: a changed line was not caught")
	}
}

// TestSmarketsDecodeLenientPath: a type error elsewhere in a game (competitor_id as a
// string) sends owls.Decode down its lenient re-decode, which must keep every level's
// price and quantity. Controls: the same game with a numeric or null competitor_id
// (the plain decode path).
func TestSmarketsDecodeLenientPath(t *testing.T) {
	const game = `{"event_id":"1","event_name":"A vs B","markets":[{"id":"m","event_id":"1","name":"Full-time result",
		"market_type":{"name":"WINNER_3_WAY"},"contracts":[{"id":"c","market_id":"m","name":"A","competitor_id":%s,
		"bids":[{"price":3030,"quantity":80210174}],"offers":[{"price":"2900","quantity":100},{"price":3077,"quantity":5939082}]}]}]}`
	for _, tc := range []struct {
		cid        string
		lenient    bool
		competitor *int64
	}{
		{`"123"`, true, nil},
		{`123`, false, Ptr(int64(123))},
		{`null`, false, nil},
	} {
		raw := []byte(strings.Replace(game, "%s", tc.cid, 1))
		var plain SmarketsGame
		if err := json.Unmarshal(raw, &plain); (err != nil) != tc.lenient {
			t.Fatalf("competitor_id %s: plain decode error %v, want an error: %v", tc.cid, err, tc.lenient)
		}
		g, err := Decode[SmarketsGame](raw)
		if err != nil {
			t.Fatalf("competitor_id %s: %v", tc.cid, err)
		}
		ct := g.Markets[0].Contracts[0]
		if (ct.CompetitorID == nil) != (tc.competitor == nil) || (ct.CompetitorID != nil && *ct.CompetitorID != *tc.competitor) {
			t.Errorf("competitor_id %s: CompetitorID %v", tc.cid, ct.CompetitorID)
		}
		back, lay := SmarketsBackPrice(ct), SmarketsLayPrice(ct)
		if back == nil || lay == nil || back.Price != 3077 || math.Round(back.Decimal*100)/100 != 3.25 ||
			math.Round(back.BackStakeGBP*100)/100 != 182.75 || math.Round(lay.LayLiabilityGBP*100)/100 != 5590.65 || len(ct.Offers) != 2 || ct.Offers[0].Price != "" {
			t.Errorf("competitor_id %s: back %+v lay %+v offers %+v", tc.cid, back, lay, ct.Offers)
		}
	}
}
