package owls

import (
	"encoding/json"
	"fmt"
	"math"
	"math/big"
	"strings"
)

// SxBetEvent is a catalog entry of SX Bet (book "sxbet"), Data["<eventId
// lower-cased>"]: one SX event, without prices.
//
// SX Bet is a peer-to-peer sports exchange whose binary markets are priced as
// implied probabilities. GetV2(ctx, "sxbet", sport, league) serves two entries per
// SX event in Data, keyed by SX's event id lower-cased: the catalog "<eventId>"
// (SxBetEvent) and the prices "odds-<eventId>" (SxBetOdds). Decode each entry into
// the type its key names ([IsSxBetOddsKey] tells them apart).
//
// Prices are in SX's own MAKER frame: a level resting on outcome one is someone
// who wants outcome one, at its PercentageOdds / 1e20. To BACK outcome one you take
// the level resting on outcome two, at 1 - outcomeTwo.PercentageOdds / 1e20, and
// the reverse. [SxBetBackPrices] does that conversion on integers.
//
// The Go names drop the V2 of the TypeScript SDK's SxBetV2Event and its siblings
// on purpose: these types are written by hand, and the generated models may one
// day take the SxBetV2 names from the spec.
type SxBetEvent struct {
	// EventID is SX's event id unchanged ("L19767209"); the entry key is it
	// lower-cased.
	EventID string `json:"eventId"`
	Sport   string `json:"sport"`
	// League.Key is the league to pass back to GetV2; SxLeagueID is SX's own id.
	League struct {
		Key        string `json:"key"`
		Name       string `json:"name"`
		SxLeagueID int64  `json:"sxLeagueId"`
	} `json:"league"`
	// Fixture is SX's fixture row, nil until SX lists one.
	Fixture *SxBetFixture `json:"fixture"`
	// Markets are the event's active markets, in SX's order.
	Markets []SxBetMarket `json:"markets"`
	// LiveScore is SX's live-score row, verbatim: nil when absent, the JSON null
	// when SX has none.
	LiveScore json.RawMessage `json:"liveScore,omitempty"`
}

// SxBetFixture is SX's fixture row (the fields the SDK names; SX sends more).
type SxBetFixture struct {
	EventID  string `json:"eventId"`
	LeagueID int64  `json:"leagueId"`
	SportID  int64  `json:"sportId"`
	// Status: 1 not started, 2 in progress, 3 finished, 4 cancelled, 5 postponed,
	// 6 interrupted, 7 abandoned, 8 coverage lost, 9 about to start.
	Status             int    `json:"status"`
	StartDate          string `json:"startDate"`
	ParticipantOneName string `json:"participantOneName,omitempty"`
	ParticipantTwoName string `json:"participantTwoName,omitempty"`
}

// SxBetMarket is one SX market row, binary: outcome one against outcome two (the
// fields the SDK names; SX sends more).
type SxBetMarket struct {
	Status string `json:"status"`
	// MarketHash is SX's market id, the key of its row in SxBetOdds.BestOdds.
	MarketHash      string `json:"marketHash"`
	OutcomeOneName  string `json:"outcomeOneName,omitempty"`
	OutcomeTwoName  string `json:"outcomeTwoName,omitempty"`
	OutcomeVoidName string `json:"outcomeVoidName,omitempty"`
	TeamOneName     string `json:"teamOneName,omitempty"`
	TeamTwoName     string `json:"teamTwoName,omitempty"`
	// Type is SX's market type id (moneyline, spread, total, ...).
	Type int `json:"type"`
	// GameTime is the start time in unix seconds.
	GameTime *int64 `json:"gameTime,omitempty"`
	// Line is the handicap or total on spread and total markets.
	Line *float64 `json:"line,omitempty"`
	// MainLine marks the main line of a spread or total.
	MainLine      *bool  `json:"mainLine,omitempty"`
	SportXEventID string `json:"sportXeventId"`
	LiveEnabled   *bool  `json:"liveEnabled,omitempty"`
	SportID       int64  `json:"sportId"`
	SportLabel    string `json:"sportLabel,omitempty"`
	LeagueID      int64  `json:"leagueId"`
	LeagueLabel   string `json:"leagueLabel,omitempty"`
	HasVolume     *bool  `json:"hasVolume,omitempty"`
}

// SxBetOdds is a price entry, Data["odds-<eventId lower-cased>"]: SX's best price
// level per market and side. It appears once a price for the event was read, so
// an event can have none.
type SxBetOdds struct {
	EventID string `json:"eventId"`
	// BestOdds is keyed by MarketHash. A market not priced yet has no row.
	BestOdds map[string]SxBetBestOdds `json:"bestOdds"`
	// OddsAt is when the API last applied a price change for the event (epoch
	// ms), nil when none. A quiet event keeps an old OddsAt while its prices are
	// current: read freshness from Meta.AgeSeconds and Meta.Status.
	OddsAt *int64 `json:"oddsAt"`
}

// SxBetBestOdds is SX's top of book for one market. A side is nil when no order
// rests there.
type SxBetBestOdds struct {
	MarketHash string      `json:"marketHash"`
	OutcomeOne *SxBetLevel `json:"outcomeOne"`
	OutcomeTwo *SxBetLevel `json:"outcomeTwo"`
}

// SxBetLevel is one best level in the resting MAKER's frame. Both fields are
// decimal integer strings.
type SxBetLevel struct {
	// PercentageOdds is the maker's implied probability of the outcome it rests on,
	// times 1e20 ("59000000000000000000" is 0.59). Not your price.
	PercentageOdds string `json:"percentageOdds"`
	// Size is the makers' total stake at this price in USDC base units (6
	// decimals): "111890000" is 111.89 USDC.
	Size string `json:"size"`
}

// SxBetPrice is the price to BACK one outcome against the maker level resting on
// the other outcome. SX itself sends neither decimal nor American odds.
type SxBetPrice struct {
	// Probability is your implied probability, 1 - p / 1e20 for the other side's
	// PercentageOdds p (0.41 against a maker at 0.59).
	Probability float64
	// Decimal is 1 / Probability (2.4390... for 0.41).
	Decimal float64
	// American is the American price, rounded half up on the exact ratio (+144 for
	// 0.41, -151 for 0.60125, +213 for 0.32 where the exact value is 212.5); -100
	// at exactly 0.5. It saturates at the int range (math.MaxInt or
	// -math.MaxInt) for a probability within about 1e-17 of 0 or 1 (about 5e-8
	// where int is 32 bits).
	American int
	// MaxStake is the most you can stake against that level, in USDC base units:
	// Size * (1e20 - p) / p, rounded down.
	MaxStake *big.Int
	// MaxStakeUSDC is MaxStake in USDC.
	MaxStakeUSDC float64
}

var (
	sxScale = new(big.Int).Exp(big.NewInt(10), big.NewInt(20), nil)
	sxUSDC  = big.NewInt(1_000_000)
)

// IsSxBetOddsKey reports whether a key of an SX Bet board's Data (or an
// sxbet-v2-update entry's marketId) names a price entry, "odds-<eventId>"
// (SxBetOdds), rather than a catalog entry (SxBetEvent).
func IsSxBetOddsKey(key string) bool { return strings.HasPrefix(key, "odds-") }

// sxInt reads an SX decimal integer string: digits only, no sign.
func sxInt(raw, what string) (*big.Int, error) {
	if raw == "" {
		return nil, fmt.Errorf("owls: SX Bet %s must be a decimal integer string, got %q", what, raw)
	}
	for i := 0; i < len(raw); i++ {
		if raw[i] < '0' || raw[i] > '9' {
			return nil, fmt.Errorf("owls: SX Bet %s must be a decimal integer string, got %q", what, raw)
		}
	}
	v, _ := new(big.Int).SetString(raw, 10)
	return v, nil
}

func ratFloat(num, den *big.Int) float64 {
	f, _ := new(big.Rat).SetFrac(num, den).Float64()
	return f
}

// SxBetProbability reads a PercentageOdds string as a probability from 0 to 1
// ("59000000000000000000" is 0.59): the MAKER's probability, not your price. It
// is an error for a string that is not a decimal integer, or above 1e20.
func SxBetProbability(percentageOdds string) (float64, error) {
	p, err := sxInt(percentageOdds, "percentageOdds")
	if err != nil {
		return 0, err
	}
	if p.Cmp(sxScale) > 0 {
		return 0, fmt.Errorf("owls: SX Bet percentageOdds above 1e20: %s", percentageOdds)
	}
	return ratFloat(p, sxScale), nil
}

// SxBetUSDC reads a Size string (USDC base units) in USDC ("5698520000" is
// 5698.52). It is an error for a string that is not a decimal integer.
func SxBetUSDC(size string) (float64, error) {
	v, err := sxInt(size, "size")
	if err != nil {
		return 0, err
	}
	return ratFloat(v, sxUSDC), nil
}

// sxAmerican is the American price for backing at probability taker / 1e20,
// rounded half up on the exact ratio: round(100 * num / den) as
// (2 * 100 * num + den) / (2 * den) on integers. -100 at exactly 0.5.
func sxAmerican(taker *big.Int) int {
	maker := new(big.Int).Sub(sxScale, taker)
	num, den, sign := maker, taker, 1
	if new(big.Int).Lsh(taker, 1).Cmp(sxScale) >= 0 {
		num, den, sign = taker, maker, -1
	}
	n := new(big.Int).Mul(num, big.NewInt(200))
	n.Add(n, den)
	n.Quo(n, new(big.Int).Lsh(den, 1))
	if !n.IsInt64() || n.Int64() > math.MaxInt {
		// A probability within about 1e-17 of 0 or 1 (5e-8 where int is 32 bits).
		return sign * math.MaxInt
	}
	return sign * int(n.Int64())
}

// SxBetBackPrice is the price to back an outcome against otherSide, the maker
// level resting on the OTHER outcome. It returns nil and no error when otherSide
// is nil or its PercentageOdds is not strictly between 0 and 1e20, and an error
// when PercentageOdds or Size is not a decimal integer string.
func SxBetBackPrice(otherSide *SxBetLevel) (*SxBetPrice, error) {
	if otherSide == nil {
		return nil, nil
	}
	p, err := sxInt(otherSide.PercentageOdds, "percentageOdds")
	if err != nil {
		return nil, err
	}
	size, err := sxInt(otherSide.Size, "size")
	if err != nil {
		return nil, err
	}
	if p.Sign() <= 0 || p.Cmp(sxScale) >= 0 {
		return nil, nil
	}
	taker := new(big.Int).Sub(sxScale, p)
	stake := new(big.Int).Mul(size, taker)
	stake.Quo(stake, p)
	return &SxBetPrice{
		Probability:  ratFloat(taker, sxScale),
		Decimal:      ratFloat(sxScale, taker),
		American:     sxAmerican(taker),
		MaxStake:     stake,
		MaxStakeUSDC: ratFloat(stake, sxUSDC),
	}, nil
}

// SxBetBackPrices is the price to back each outcome of one market (a BestOdds
// row): outcome one is read from the maker resting on outcome TWO, and the
// reverse. A side is nil when nobody rests on the other side. The error is the
// first malformed string found.
//
//	// row.OutcomeTwo = {PercentageOdds: "59000000000000000000", Size: "5698520000"}
//	one, _, err := owls.SxBetBackPrices(row)
//	// one: Probability 0.41, Decimal 2.439..., American +144, MaxStake 3959988474 (3959.988474 USDC)
func SxBetBackPrices(row SxBetBestOdds) (outcomeOne, outcomeTwo *SxBetPrice, err error) {
	if outcomeOne, err = SxBetBackPrice(row.OutcomeTwo); err != nil {
		return nil, nil, err
	}
	if outcomeTwo, err = SxBetBackPrice(row.OutcomeOne); err != nil {
		return nil, nil, err
	}
	return outcomeOne, outcomeTwo, nil
}
