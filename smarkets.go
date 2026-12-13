package owls

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math/big"
	"strconv"
	"strings"
)

// SmarketsGame is one entry of a Smarkets board (book "smarkets"),
// Data["game-<eventId>"]: a soccer game and its main markets, verbatim.
//
// Smarkets is a UK betting exchange. GetV2(ctx, "smarkets", "soccer", league)
// serves soccer only, a curated set of major competitions keyed by our own league
// keys ("epl", "laliga", "champions-league", ...; GetV2Leagues lists them); an
// empty league merges every competition. Each game carries its main markets
// (match result, totals, both teams to score, double chance, draw no bet, correct
// score, half markets, combos, goalscorers), each market its contracts (one per
// outcome), and each contract its order book, Bids and Offers.
// [SmarketsBackPrice] and [SmarketsLayPrice] read the book.
//
// Order books are re-read about every 30 s for games in play, about every 90 s for
// games starting within 24 h, and about every 3 minutes otherwise; Meta.AgeSeconds
// is the age of the oldest book on the board. Smarkets delays quotes to readers
// without an account, so books can lag Smarkets' own site. smarkets-v2-update
// sends only games whose books changed, each game whole, plus RemovedIds.
//
// The Go names drop the V2 of the TypeScript SDK's SmarketsV2Game and its
// siblings on purpose, as the SX Bet types do: they are written by hand, and the
// generated models may one day take the SmarketsV2 names from the spec.
type SmarketsGame struct {
	// EventID is Smarkets' event id; the entry is keyed "game-<EventID>".
	EventID string `json:"event_id"`
	// EventName is "Crystal Palace vs Man Utd".
	EventName string `json:"event_name"`
	// Start is the start time (ISO 8601), nil when Smarkets gives none.
	Start *string `json:"start"`
	// State is Smarkets' event state ("upcoming", "live", ...), nil when none.
	State *string `json:"state"`
	Sport string  `json:"sport"`
	// League is our league key ("epl").
	League      string           `json:"league"`
	MarketCount int              `json:"market_count"`
	Markets     []SmarketsMarket `json:"markets"`
}

// SmarketsMarket is one Smarkets market of a game (the fields the SDK names;
// Smarkets sends more).
type SmarketsMarket struct {
	ID      string `json:"id"`
	EventID string `json:"event_id"`
	// Name is "Full-time result", "Over/under 2.5".
	Name string `json:"name,omitempty"`
	Slug string `json:"slug,omitempty"`
	// State is "open" while the market trades.
	State string `json:"state,omitempty"`
	// MarketType.Name is the market type (WINNER_3_WAY, OVER_UNDER, BTTS,
	// CORRECT_SCORE, ANYTIME_GOALSCORER, ...; Smarkets may add more), and
	// MarketType.Param its line where it has one (OVER_UNDER "2.5").
	MarketType    SmarketsType `json:"market_type"`
	Category      string       `json:"category,omitempty"`
	Categories    []string     `json:"categories,omitempty"`
	WinnerCount   int          `json:"winner_count,omitempty"`
	DisplayOrder  int          `json:"display_order,omitempty"`
	Hidden        *bool        `json:"hidden,omitempty"`
	Complete      *bool        `json:"complete,omitempty"`
	InplayEnabled *bool        `json:"inplay_enabled,omitempty"`
	// Contracts are the market's outcomes with their order books (empty while
	// Smarkets has not loaded them).
	Contracts []SmarketsContract `json:"contracts"`
}

// SmarketsContract is one outcome of a market with its order book (the fields
// the SDK names; Smarkets sends more).
type SmarketsContract struct {
	ID       string `json:"id"`
	MarketID string `json:"market_id"`
	// Name is "Crystal Palace", "Draw", "Over 2.5 goals", "1 - 0" or a player.
	Name string `json:"name,omitempty"`
	// ContractType.Name is HOME, DRAW, AWAY, OVER, UNDER, SCORE,
	// NAMED_COMPETITOR, ...; ContractType.Param the score ("1-0") or a player id.
	ContractType SmarketsType `json:"contract_type"`
	Slug         string       `json:"slug,omitempty"`
	// StateOrOutcome is "open" while the contract trades, else Smarkets' outcome.
	StateOrOutcome string `json:"state_or_outcome,omitempty"`
	CompetitorID   *int64 `json:"competitor_id,omitempty"`
	DisplayOrder   int    `json:"display_order,omitempty"`
	Hidden         *bool  `json:"hidden,omitempty"`
	// Bids are the LAY side: the best (highest) bid is the price you can lay at.
	// Empty when nobody bids, which is common: then there is no lay price.
	Bids []SmarketsLevel `json:"bids"`
	// Offers are the BACK side: the best (lowest) offer is the price you can back
	// at. Empty when nothing is offered: then there is no back price.
	Offers []SmarketsLevel `json:"offers"`
}

// SmarketsType is a Smarkets market_type or contract_type: a Name, and a Param
// where it has one.
type SmarketsType struct {
	Name  string `json:"name"`
	Param string `json:"param,omitempty"`
}

// SmarketsLevel is one price level of a Smarkets order book, as Smarkets sends it
// (its quotes, passed through). Both fields are JSON integers, kept as
// json.Number. Decoding a level never fails (see UnmarshalJSON): a field that is
// not a bare JSON number (missing, null, a quoted "3077", true, an object) is
// left empty, and a level that is not an object decodes to an empty level, so
// one bad level never fails the decode of the whole game. SmarketsBackPrice and
// SmarketsLayPrice skip such a level, as they skip a fractional or out-of-range
// one, and SmarketsLevelPrice reports it as an error. In every body measured
// (2026-12-13 UTC) bids run highest first and offers lowest first; the helpers do
// not rely on it.
type SmarketsLevel struct {
	// Price is the implied probability times 10000, an integer from 1 to 9999
	// (3077 is 30.77%, decimal odds 10000 / 3077 = 3.25).
	Price json.Number `json:"price"`
	// Quantity is the total pot at this price if matched (the backer's stake plus
	// the layer's stake), in 1/10000 GBP (500 is 0.05 GBP). It is not a stake:
	// taking an offer you stake up to Quantity x Price / 1e8 GBP, hitting a bid you
	// risk up to Quantity x (10000 - Price) / 1e8 GBP.
	Quantity json.Number `json:"quantity"`
}

// UnmarshalJSON decodes a level without ever failing: it keeps "price" and
// "quantity" only when the value is a bare JSON number, and leaves them empty
// otherwise (a JSON string such as "3077" included, which the TypeScript, Python
// and Kotlin SDKs do not read as a number either). A value that is not an object
// decodes to an empty level.
func (l *SmarketsLevel) UnmarshalJSON(b []byte) error {
	*l = SmarketsLevel{}
	var raw struct {
		Price    json.RawMessage `json:"price"`
		Quantity json.RawMessage `json:"quantity"`
	}
	if json.Unmarshal(b, &raw) != nil {
		return nil
	}
	l.Price = smarketsBareNumber(raw.Price)
	l.Quantity = smarketsBareNumber(raw.Quantity)
	return nil
}

// smarketsBareNumber is raw as a json.Number when it is a bare JSON number, else "".
func smarketsBareNumber(raw json.RawMessage) json.Number {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 || (raw[0] != '-' && (raw[0] < '0' || raw[0] > '9')) {
		return ""
	}
	return json.Number(raw)
}

// SmarketsPrice is one order-book level read as a price: the probability,
// decimal and American odds, and the level's pot split into the backer's stake
// and the layer's liability (BackStakeGBP + LayLiabilityGBP = PotGBP).
type SmarketsPrice struct {
	// Price is the level's Price, unchanged (implied probability x 10000).
	Price int64
	// Probability is Price / 10000 (0.3077 for 3077).
	Probability float64
	// Decimal is 10000 / Price (3.2499... for 3077).
	Decimal float64
	// American is the American price: its magnitude rounded half up on the exact
	// ratio, then the sign restored, so halves round away from zero (+225 for 3077,
	// -150 for 6000, +213 for 3200 and -213 for 6800, where the exact values are
	// +212.5 and -212.5); -100 at exactly 5000.
	American int
	// Quantity is the level's Quantity, unchanged: the matched pot in 1/10000 GBP.
	Quantity int64
	// PotGBP is the pot in GBP, Quantity / 10000 (593.9082 for 5939082).
	PotGBP float64
	// BackStakeGBP is the backer's side of the pot in GBP, Quantity x Price / 1e8.
	// On a back price (an offer) it is the most you can stake; on a lay price (a
	// bid) the most you can win.
	BackStakeGBP float64
	// LayLiabilityGBP is the layer's side of the pot in GBP,
	// Quantity x (10000 - Price) / 1e8. On a lay price (a bid) it is the most you
	// can risk; on a back price (an offer) the most you can win.
	LayLiabilityGBP float64
}

const smarketsScale = 10_000

var smarketsGBP = big.NewInt(100_000_000) // 1/10000 GBP per quantity unit, times the price scale

// smarketsInt reads a Smarkets integer: a JSON integer literal ("3077", "-1",
// "0"), nothing else ("30.77", "3077.0", "1e3", "+3077", "03077", "" are errors).
func smarketsInt(raw json.Number, what string) (int64, error) {
	s := string(raw)
	digits := strings.TrimPrefix(s, "-")
	ok := digits != "" && (digits[0] != '0' || len(digits) == 1)
	for i := 0; ok && i < len(digits); i++ {
		ok = digits[i] >= '0' && digits[i] <= '9'
	}
	if ok {
		if v, err := strconv.ParseInt(s, 10, 64); err == nil {
			return v, nil
		}
	}
	return 0, fmt.Errorf("owls: Smarkets %s must be an integer, got %q", what, s)
}

// smarketsPriceInt reads a Smarkets price: an integer from 1 to 9999.
func smarketsPriceInt(raw json.Number) (int64, error) {
	p, err := smarketsInt(raw, "price")
	if err != nil {
		return 0, err
	}
	if p < 1 || p >= smarketsScale {
		return 0, fmt.Errorf("owls: Smarkets price must be from 1 to 9999, got %d", p)
	}
	return p, nil
}

// SmarketsProbability reads a Smarkets price as a probability (3077 is 0.3077).
// It is an error for a price that is not an integer from 1 to 9999.
func SmarketsProbability(price json.Number) (float64, error) {
	p, err := smarketsPriceInt(price)
	if err != nil {
		return 0, err
	}
	return float64(p) / smarketsScale, nil
}

// smarketsAmerican is the American price at probability p / 10000: the magnitude
// rounded half up on the exact ratio, round(100 * num / den) as
// (200 * num + den) / (2 * den) on integers, then the sign restored (half away
// from zero: 6800 is -213, 3200 is +213). -100 at exactly 5000. p is from 1 to
// 9999.
func smarketsAmerican(p int64) int {
	num, den, sign := smarketsScale-p, p, 1
	if 2*p >= smarketsScale {
		num, den, sign = p, smarketsScale-p, -1
	}
	return sign * int((200*num+den)/(2*den))
}

func smarketsPriceOf(p, q int64) *SmarketsPrice {
	bq := big.NewInt(q)
	back := new(big.Int).Mul(bq, big.NewInt(p))
	lay := new(big.Int).Mul(bq, big.NewInt(smarketsScale-p))
	return &SmarketsPrice{
		Price:           p,
		Probability:     float64(p) / smarketsScale,
		Decimal:         smarketsScale / float64(p),
		American:        smarketsAmerican(p),
		Quantity:        q,
		PotGBP:          ratFloat(bq, big.NewInt(smarketsScale)),
		BackStakeGBP:    ratFloat(back, smarketsGBP),
		LayLiabilityGBP: ratFloat(lay, smarketsGBP),
	}
}

// SmarketsLevelPrice reads one order-book level as a price. It returns nil and no
// error for a nil level, and an error when Price is not an integer from 1 to 9999
// or Quantity is not a non-negative integer. (SmarketsBackPrice and
// SmarketsLayPrice skip such levels instead, and levels with a zero quantity too.)
func SmarketsLevelPrice(level *SmarketsLevel) (*SmarketsPrice, error) {
	if level == nil {
		return nil, nil
	}
	p, err := smarketsPriceInt(level.Price)
	if err != nil {
		return nil, err
	}
	q, err := smarketsInt(level.Quantity, "quantity")
	if err != nil {
		return nil, err
	}
	if q < 0 {
		return nil, fmt.Errorf("owls: Smarkets quantity must not be negative, got %d", q)
	}
	return smarketsPriceOf(p, q), nil
}

// smarketsBest is the best valid level by price (the lowest when lowest, else the
// highest; the first of equals), nil when there is none. A level is valid when its
// price is an integer from 1 to 9999 and its quantity a positive integer; every
// other level is skipped.
func smarketsBest(levels []SmarketsLevel, lowest bool) *SmarketsPrice {
	var bestP, bestQ int64
	for _, l := range levels {
		p, err := smarketsPriceInt(l.Price)
		if err != nil {
			continue
		}
		q, err := smarketsInt(l.Quantity, "quantity")
		if err != nil || q <= 0 {
			continue
		}
		if bestP == 0 || (lowest && p < bestP) || (!lowest && p > bestP) {
			bestP, bestQ = p, q
		}
	}
	if bestP == 0 {
		return nil
	}
	return smarketsPriceOf(bestP, bestQ)
}

// SmarketsBackPrice is the price to BACK a contract: its best (lowest) offer, or
// nil when nothing valid is offered. BackStakeGBP is the most you can stake at
// that price (the rest of the book is at worse prices). The best level is picked
// by price, not by position, among the levels whose price is an integer from 1 to
// 9999 and whose quantity is a positive integer; any other level is skipped, so
// one bad level never breaks a loop over a board.
//
//	// c.Offers = [{Price: 3077, Quantity: 5939082}, {Price: 3125, Quantity: 87493253}]
//	back := owls.SmarketsBackPrice(c)
//	// back: Probability 0.3077, Decimal 3.2499..., American +225, PotGBP 593.9082,
//	//       BackStakeGBP 182.74555314, LayLiabilityGBP 411.16264686
func SmarketsBackPrice(c SmarketsContract) *SmarketsPrice { return smarketsBest(c.Offers, true) }

// SmarketsLayPrice is the price to LAY a contract: its best (highest) bid, or nil
// when nobody bids (common on Smarkets). LayLiabilityGBP is the most you can risk
// at that price, BackStakeGBP what you can win. Levels are picked and skipped as
// in SmarketsBackPrice.
func SmarketsLayPrice(c SmarketsContract) *SmarketsPrice { return smarketsBest(c.Bids, false) }
