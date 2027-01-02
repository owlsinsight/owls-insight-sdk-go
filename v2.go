package owls

import (
	"context"
	"encoding/json"
	"net/url"
	"strings"
)

// GetV2 returns a v2 book's raw markets for a sport: GET /api/v2/{book}/{sport}.
// Data holds each market exactly as the book published it, keyed by market id.
// Multi-league sports need a league key (see GetV2Leagues); leave league empty
// for the others. Every v2 book goes through this one method.
func (c *Client) GetV2(ctx context.Context, book, sport, league string) (*V2BookResponse, error) {
	return getInto[V2BookResponse](ctx, c, "/api/v2/"+esc(book)+"/"+esc(sport), leagueQuery(league))
}

// GetV2Markets is GetV2 with a marketIds filter: a comma-separated list of market
// ids and prefixes ending in *, for example "props-*", "main,props-*" or "*" for
// every entry. Only those entries are returned (and dated and hashed into the
// ETag); Meta.MarketIds echoes the filter and Meta.MarketsFilteredOut counts what
// it left out. It is also how the entries a book leaves out by default are asked
// for (on a default request Meta.DefaultExcluded says how many were left out and
// the marketIds value that includes them):
//   - DraftKings stores its US-sport player props one entry per subcategory,
//     "props-<subcategoryId>": GetV2Markets(ctx, "draftkings", "nfl", "", "props-*").
//     Further market tabs ("tab-*"), futures ("futures-*") and the rest of the
//     game page ("more-*") are left out too.
//   - FanDuel leaves out "extra-*", "futures-*" and, on nba and nfl, "yourway-*",
//     Fanatics nba and nhl "extra-*", Bovada its player props ("props-*"), and
//     theScore Bet and Courtside their whole game pages ("ev-*").
//   - Fanatics Markets keeps its live order books as "books-<eventId>-<group>"
//     entries: GetV2Markets(ctx, "fanaticsmarkets", "nfl", "", "books-*").
//   - Polymarket US ("polymarketus") serves an event's full market catalog as
//     "full-<eventSlug>": GetV2Markets(ctx, "polymarketus", "nfl", "nfl", "full-*").
//   - OnyxOdds ("onyxodds") serves each game's whole catalog as "full-<ojId>":
//     GetV2Markets(ctx, "onyxodds", "nba", "", "full-*"). Cloudbet ("cloudbet") does the
//     same for a few games in play or about to start, as "full-<eventId>".
//
// Prop Builder ("propbuilder") keys its entries family first, so
// GetV2Markets(ctx, "propbuilder", "nfl", "", "ou-*,ss-*") returns every Over/Under
// and N+ board of the sport. An empty marketIds behaves like GetV2.
// bet365 and bet365us leave their soccer Bet Builder entries ("betbuilder-*") and
// futures boards ("futures-*") out by default, and on bet365 nba "us-*" selects
// bet365 US's player over/unders alone (see Bet365V2MarketSource). Books with their
// own routes (hardrock, mybookie, stake, thunderpick, underdog, underdogpredict)
// ignore it and return their whole board (MyBookie's games in play alone:
// GetMyBookieV2Live).
func (c *Client) GetV2Markets(ctx context.Context, book, sport, league, marketIds string) (*V2BookResponse, error) {
	q := leagueQuery(league)
	setStr(q, "marketIds", marketIds)
	return getInto[V2BookResponse](ctx, c, "/api/v2/"+esc(book)+"/"+esc(sport), q)
}

// GetMyBookieV2Live returns only MyBookie's games in play, each with only its
// in-play markets: GET /api/v2/mybookie/{sport}?live=true. Each game carries
// livePricesAt, the newest push among those markets that still hold a price (null
// when none does). A game can be missing at times during play, so a missing game is
// not proof that it ended. Closed markets are included as MyBookie sends them: check
// gma, os and odd before using a price.
func (c *Client) GetMyBookieV2Live(ctx context.Context, sport string) (*V2BookResponse, error) {
	return getInto[V2BookResponse](ctx, c, "/api/v2/mybookie/"+esc(sport), url.Values{"live": {"true"}})
}

// Bet365V2MissingMarket is one entry of V2Meta.MissingMarkets: why a bet365 darts
// market is not in Data. Reason "closed" means bet365 itself answers that the market
// is closed, with Since (our first check that saw it closed) and CheckedAt (the
// latest). "unconfirmed" means our last checks got no answer, so its absence does not
// mean bet365 closed it.
type Bet365V2MissingMarket struct {
	Reason    *string `json:"reason,omitempty"`
	Since     *string `json:"since,omitempty"`
	CheckedAt *string `json:"checkedAt,omitempty"`
}

// Bet365V2MarketSource is one entry of V2Meta.MarketSources: where an entry in a
// bet365 board's Data comes from. GetV2(ctx, "bet365", "nba", "") carries bet365
// US's NBA player over/unders, which bet365's international site does not list:
// "us-player-ou" and "us-points-ou", each the bet365us entry exactly as stored,
// listed here with Source "bet365us-v2" and MarketID its own id there
// ("player-ou", "points-ou"). They ship only while fresh (captured within 750 s)
// and, unless marketIds names only them ("us-*"), only beside bet365's own
// entries; Meta.Status and Meta.AgeSeconds keep dating bet365's own entries. REST
// only: bet365-v2-update does not carry them.
type Bet365V2MarketSource struct {
	// Source is the source that stores the entry, for example "bet365us-v2". Other
	// values may appear.
	Source string `json:"source"`
	// MarketID is the entry's own id at that source ("player-ou"); its key in Data
	// carries a prefix ("us-player-ou").
	MarketID string `json:"marketId"`
	// CacheTimestamp is when the entry was last captured (ISO 8601).
	CacheTimestamp string `json:"cacheTimestamp"`
	// AgeSeconds is the seconds since the entry was last captured.
	AgeSeconds float64 `json:"ageSeconds"`
}

// GetV2Leagues returns the league index of a v2 book and sport:
// GET /api/v2/{book}/{sport}/leagues.
func (c *Client) GetV2Leagues(ctx context.Context, book, sport string) (*V2LeaguesResponse, error) {
	return getInto[V2LeaguesResponse](ctx, c, "/api/v2/"+esc(book)+"/"+esc(sport)+"/leagues", url.Values(nil))
}

// V2OrderBookParams selects what GetKalshiV2OrderBook and GetPolymarketUsV2OrderBook
// return: a whole group in pages, or the exact markets you name.
type V2OrderBookParams struct {
	// League is a Kalshi series ticker from GetV2Leagues, such as "kxnbagame".
	// Kalshi only.
	League string
	// Event is an event slug, a key of GetV2(ctx, "polymarketus", sport, league)'s
	// Data. Polymarket US only.
	Event string
	// MarketIDs are exact market tickers or slugs, no "*": at most 100 on Kalshi, 25
	// on Polymarket US. Send it instead of League or Event, not beside them.
	MarketIDs []string
	// Limit is the markets per page: 1 to 250 on Kalshi (default 250), 1 to 25 on
	// Polymarket US (default 25). Not with MarketIDs.
	Limit int
	// After is the previous page's NextCursor, unchanged. Not with MarketIDs.
	After string
}

func (p V2OrderBookParams) query() url.Values {
	q := url.Values{}
	setStr(q, "league", p.League)
	setStr(q, "event", p.Event)
	setStr(q, "marketIds", strings.Join(p.MarketIDs, ","))
	setInt(q, "limit", p.Limit)
	setStr(q, "after", p.After)
	return q
}

// GetKalshiV2OrderBook returns Kalshi order books: GET /api/v2/kalshi/{sport}/orderbook.
// Set exactly one of League and MarketIDs. A league comes in pages: pass NextCursor
// back as After until it is nil.
//
// Both sides of a book are BIDS, lowest first, so the best is the LAST level, and the
// price to buy yes is 1 minus the best no bid. Prices and contract counts are strings.
// Missing lists the markets with no book and why, and Incomplete is true when there is
// one. A league with no markets, or an unknown one, is an empty answer (Total 0), not
// an error. REST only.
func (c *Client) GetKalshiV2OrderBook(ctx context.Context, sport string, p V2OrderBookParams) (*KalshiV2OrderBookResponse, error) {
	return getInto[KalshiV2OrderBookResponse](ctx, c, "/api/v2/kalshi/"+esc(sport)+"/orderbook", p.query())
}

// GetPolymarketUsV2OrderBook returns Polymarket US order books:
// GET /api/v2/polymarketus/{sport}/orderbook. Set exactly one of Event and MarketIDs.
// An event comes in pages: pass NextCursor back as After until it is nil.
//
// Bids and Offers carry the price as Px.Value and the size as Qty, both strings.
// Missing lists the markets with no book and why. REST only.
func (c *Client) GetPolymarketUsV2OrderBook(ctx context.Context, sport string, p V2OrderBookParams) (*PolymarketUsV2OrderBookResponse, error) {
	return getInto[PolymarketUsV2OrderBookResponse](ctx, c, "/api/v2/polymarketus/"+esc(sport)+"/orderbook", p.query())
}

// V2EventName returns the WebSocket event a v2 book's deltas arrive on:
// "<book>-v2-update", except BetOnline, whose event predates the convention and
// is "betonline-realtime". Subscribe with Subscription.V2. Every one of them
// decodes into V2Update. Fanatics Markets also has a second event for its live
// order books, EventFanaticsMarketsBooksV2Update.
func V2EventName(book string) string {
	if book == "betonline" {
		return "betonline-realtime"
	}
	return book + "-v2-update"
}

// MyBookieV2MarketsUpdate is one EventMyBookieMarketsV2Update message: for one
// sport, each game that changed, with only its new or changed markets.
//
// To sync: subscribe, hold the messages, load GetV2(ctx, "mybookie", sport, ""),
// then apply the held messages whose StreamID equals the board's Meta.StreamID
// and whose Timestamp is later than its Meta.Timestamp (both ISO 8601 UTC). Seq
// goes up by 1 per message for a sport within one StreamID: a gap, a message
// from another StreamID, or a reconnect means you may have missed a change, so
// load the board again (two streams run side by side for a minute while the
// API restarts). Hash and Timestamp are the board's after this message, as
// Meta.Hash and Meta.Timestamp report it.
type MyBookieV2MarketsUpdate struct {
	Sport      string `json:"sport"`
	StreamID   string `json:"streamId"`
	Seq        int64  `json:"seq"`
	Timestamp  string `json:"timestamp"`
	Hash       string `json:"hash"`
	TotalCount int    `json:"totalCount"`
	Count      int    `json:"count"`
	// Games are the games that changed.
	Games []MyBookieV2ChangedGame `json:"games"`
	// RemovedGhids are the games that left the board: delete them.
	RemovedGhids []int64 `json:"removedGhids"`
}

// MyBookieV2ChangedGame is one game of a MyBookieV2MarketsUpdate.
type MyBookieV2ChangedGame struct {
	Ghid         int64   `json:"ghid"`
	Sport        string  `json:"sport"`
	LeagueID     *int64  `json:"leagueId,omitempty"`
	AwayTeam     *string `json:"awayTeam,omitempty"`
	HomeTeam     *string `json:"homeTeam,omitempty"`
	CommenceTime *string `json:"commenceTime,omitempty"`
	LastUpdateMs *int64  `json:"lastUpdateMs,omitempty"`
	// Markets are the new or changed markets, the same objects GetV2 serves for
	// the game, each WHOLE: replace yours by its gmid.
	Markets []json.RawMessage `json:"markets"`
	// RemovedGmids are the market ids (gmid, a number or a string) the game no
	// longer has.
	RemovedGmids []json.RawMessage `json:"removedGmids,omitempty"`
	// Full is true when the stream sends this game for the first time: Markets
	// then lists every market it has.
	Full bool `json:"full,omitempty"`
	// DstGameID, DstPlayerProps and DstHeadToHeadProps are set only when they
	// changed: nil when absent, the JSON null when no longer attached.
	DstGameID          json.RawMessage `json:"dstGameId,omitempty"`
	DstPlayerProps     json.RawMessage `json:"dstPlayerProps,omitempty"`
	DstHeadToHeadProps json.RawMessage `json:"dstHeadToHeadProps,omitempty"`
}
