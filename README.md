# owls-insight-sdk-go

The Go client for the [Owls Insight](https://owlsinsight.com) sports odds API: REST
endpoints, history pagers, and a WebSocket stream that keeps your subscription across
reconnects.

```
go get github.com/owlsinsight/owls-insight-sdk-go@latest
```

Requires Go 1.23 or later. One dependency: `github.com/coder/websocket`.

Use it from server-side programs only. An API key is a credential: do not ship it in
code that runs on your users' machines.

## REST

```go
package main

import (
	"context"
	"fmt"
	"log"
	"os"

	owls "github.com/owlsinsight/owls-insight-sdk-go"
)

func main() {
	c, err := owls.NewClient(os.Getenv("OWLS_INSIGHT_API_KEY"))
	if err != nil {
		log.Fatal(err)
	}
	ctx := context.Background()

	odds, err := c.GetOdds(ctx, "nba", &owls.OddsParams{Books: []string{"pinnacle", "fanduel"}})
	if err != nil {
		log.Fatal(err)
	}
	for book, events := range odds.Data {
		fmt.Println(book, len(events), "events")
	}
}
```

Every method takes a `context.Context` first. The method names are the TypeScript SDK's
names with the first letter upper-cased (`getOdds` is `GetOdds`); the table at the end
lists them all. Calls with many filters take a params struct; a nil pointer sends none.

The esports keys (`cs2`, `lol`, `valorant`, `dota2`) have their own real-time method,
`GetEsportsRealtime(ctx, game, league)`: the league is required, and each item of `Data`
is a Pinnacle matchup exactly as Pinnacle sent it (`json.RawMessage`). `GetRealtime`
refuses those keys.

`GetDaySchedule` returns every game of a calendar day across sports (NFL, college
football, MLB, NBA, WNBA, NHL, tennis, soccer and UFC): start time, status, score and
clock, both sides and Kalshi win prices. The zero `DayScheduleParams` asks for today in
America/New_York; set `Date` (YYYY-MM-DD), `TZ` (an IANA zone), `Days` (1 to 10) and
`Sports` to change that. `EventID` on a game is its `eventId` on `GetOdds`, or nil when
the game was not found there, and `Meta.Status` (`ok`, `partial`, `stale` or `no-data`)
says whether the answer is complete and fresh. `GetSchedule(ctx, sport)` is the older
per-sport list of upcoming games, unchanged.

FanDuel issues a different marketId in every state while the selectionId is the same
everywhere, so a bet-slip link built with New Jersey's marketId fails in another state.
Set `State` (a two-letter code such as `"co"`) on `OddsParams` (`GetOdds` and the
per-market routes) or `PropsParams` (`GetProps`, `GetBookProps` for `fanduel`) to get
that state's marketIds on the FanDuel prices. An outcome with no id for the state has its
marketId omitted, and the odds routes leave the FanDuel `deepLink` out.
`Meta.FanduelMarketIds` reports what was mapped (on the odds routes, `Available` false
means no ids for that sport and state). The WebSocket events carry the New Jersey ids.

`GetBooks(ctx, &owls.BooksParams{State: "NJ", Kind: "sportsbook"})` lists the venues the API
serves (sportsbooks, exchanges, prediction markets, pick'em boards, sweepstakes books) with
the US states each one is available in; `State` keeps the venues a customer there can use.
Read `Availability.States` through `Availability.Model`: `states` lists where a venue is live,
`exclusions` where it is NOT available, `none` means no US state. `Key` is the book key the
rest of the API uses. `GetPromos(ctx, &owls.PromosParams{Type: "odds_boost", State: "NJ"})`
returns the current promotions and odds boosts of the books the feed carries (DraftKings
promotions, Bally Bet odds boosts), as the book published them: an odds boost carries
`Boost.Price` (the boosted American price) and `Boost.WasPrice`, and an empty `States` means
the book did not limit it. `GetPromoBooks` gives each promotions book's count, age and
status. All paying plans.

### Fair line and EV

MVP and Hall of Fame plans read the fair line, anchored on Pinnacle's de-vigged price, and
the prices that beat it:

```go
fair, err := c.GetFair(ctx, "nfl") // every upcoming game's fair moneyline, spread and total
for _, g := range fair.Data {
	if g.Spread != nil && g.Spread.Home != nil { // nil when there is no current fair
		fmt.Println(*g.AwayTeam, "@", *g.HomeTeam, *g.Spread.Home.Point, *g.Spread.Home.American)
	}
}

ml, err := c.GetEV(ctx, "nfl", &owls.EVParams{MinEV: 2})                                   // moneyline
lines, err := c.GetEVLines(ctx, "nfl", &owls.EVLinesParams{Markets: []string{"spreads"}}) // spreads, totals or both
props, err := c.GetPropsEV(ctx, "nba", &owls.PropsEVParams{MinEV: 2, Player: "Tatum"})    // player props
```

`GetEVLines` scores spreads and totals at Pinnacle's main number, against books that hang
exactly that number, and each opportunity carries its own `Point`. Its `Markets` takes
`spreads` and `totals` only (nil means both); anything else is refused before a request,
because the route would answer with the moneyline board. `GetPropsEV` compares
a price only at the same player, category and line; `All: true` also lists the props with
no positive-EV price, each with its fair line. Spreads, totals and props are supported for
nba, ncaab, nfl, ncaaf, nhl, mlb, wnba and soccer.

### Play-by-play

`GetPlays(ctx, sport, eventID, params)` returns every play of an NBA, NHL, NFL, NCAAF or
soccer game in play (or ended within the last 6 hours), oldest first, by the event id
`GetScores` gives the game (for soccer, the match incidents: goals, own goals, penalties,
cards and substitutions); with an empty event id it lists the games that have play-by-play
(`res.Games`), and a `Since` or `Limit` is refused. Before tip-off, and for any other id,
it is a 404.

```go
p := &owls.PlaysParams{}
res, err := c.GetPlays(ctx, "nfl", eventID, p)
for _, play := range res.Game.Plays {
	plays[*play.ID] = play // merge by id: a play can be amended after it is first published
}
p.Since = res.Game.LastSeq // next call: the new plays, plus any amended in the last 2 minutes
```

`Play.Detail` is the sport's own fields as raw JSON: decode it with
`owls.Decode[owls.FootballPlayDetail]`, `HockeyPlayDetail`, `BasketballPlayDetail` or
`SoccerPlayDetail`. The
same plays are pushed on `plays-update` (see WebSocket).

`GetLivePlayerStats(ctx, sport, eventID)` returns the live box score of an NBA or NHL game
in play (or ended within the last 6 hours), by the same event id: one row per player in
`Players` with `Stats` by name (a stat the source does not report is null, never 0; a player
who has not played has `Played` false and nil `Stats`), and the period, clock and score of
the same read in `Game`. With an empty event id it lists the games that have one (`Games`).
Rookie and above.

### Options

| Option | Default | |
|---|---|---|
| `WithBaseURL(url)` | `https://api.owlsinsight.com` | The WebSocket URL follows it unless `WithWSURL` is set. |
| `WithWSURL(url)` | the base URL | |
| `WithHTTPClient(hc)` | `http.DefaultClient` | Leave its `Timeout` at zero. |
| `WithTimeout(d)` | 30 s | Per attempt, through the request context. 0 disables it. `BatchSgp` and `CompareSgpCombo` raise a shorter value to 45 s. |
| `WithRetry(p)` | no retries | Retries 429 and 503 on GET, see below. |
| `WithHistoryConcurrency(n)` | 3 | History requests in flight at once. 0 disables the gate. |

### Errors

A non-2xx response is an `*owls.APIError` with `Status`, `Code`, `Message`, `RetryAfter`
and `Details` (the body's `details`, or the whole JSON body). Match the status with
`errors.Is`:

```go
_, err := c.GetRealtime(ctx, "nba", "")
var apiErr *owls.APIError
switch {
case errors.Is(err, owls.ErrUnauthorized): // 401: bad or missing key
case errors.Is(err, owls.ErrForbidden):    // 403: the plan does not include it (Code FORBIDDEN, or SGP_TIER_REQUIRED for the SGP tools), or owls.DataKeyForbiddenCode
case errors.Is(err, owls.ErrNotFound):     // 404 (Code COMBO_NOT_FOUND from CompareSgpCombo, else NOT_FOUND)
case errors.Is(err, owls.ErrRateLimited) && errors.As(err, &apiErr):
	time.Sleep(apiErr.RetryAfter) // 429; Code is HISTORY_CONCURRENCY or SGP_RATE_LIMIT when the API says so (never wait out SGP_COMPARE_TOO_MANY_BOOKS or SGP_BATCH_TOO_LARGE)
case errors.Is(err, owls.ErrServiceBusy):  // 503
}
```

A data-only key (Sign in with Owls) is refused on the webhook API and the betslip parse
with `Code == owls.DataKeyForbiddenCode`; use a key from your dashboard there.

`Message` is the body's `message`, else its `error`, else the HTTP status text. A
timeout or network failure is returned wrapped, so `errors.Is(err,
context.DeadlineExceeded)` works.

### Retries

Nothing is retried unless you ask:

```go
c, _ := owls.NewClient(key, owls.WithRetry(owls.RetryPolicy{MaxRetries: 3}))
```

Only 429 and 503 on GET requests are retried. The client waits for `Retry-After`
(seconds or an HTTP date) when the server sends one, and gives up instead when it is
longer than `MaxRetryAfter` (120 s). Without the header it backs off from `BaseDelay`
(2 s), doubling up to `MaxDelay` (30 s), with full jitter. A 429 is never retried once
the monthly quota is used up (`X-RateLimit-Remaining-Month: 0`), and a POST, PATCH or
DELETE is never retried.

### History

`/api/v1/history/*` and `/api/odds/history` calls pass through a client-side gate of 3
requests in flight (the MVP plan's per-key allowance), so a burst waits in your process
instead of being refused by the API.

To export a game's history, page through it rather than fanning out requests:

```go
for snap, err := range c.IterHistoryOdds(ctx, owls.HistoryOddsParams{EventID: id, Book: "pinnacle"}, nil) {
	if err != nil {
		return err
	}
	rows = append(rows, snap)
}
```

`IterHistoryOdds` and `IterHistoryProps` read 1000 rows per request (at most 5000),
stop after a short page, and retry a 429 or 503 up to 3 times per page by default
(`PageOptions`).

Past UFC bouts also answer from a third-party archive (2019 on) when an `mma:` event id
has no captured history: `Meta.Source` is `third_party_archive`, `Meta.MatchedEventID`
names the archived bout, and `Meta.ArchiveNote` says why an answer is empty. Those rows
carry `Phase` (`open`, `close`, or `current`, the last price the archive kept) and, for a
book listed per state, `BookRegion`; `RecordedAt` is nil, since the archive kept no quote
times.

`GetHistorySplits` returns how a game's betting splits moved: each reading of a book's
handle and ticket percentages, with the line or price at that moment, oldest first.
Ask for one game by `EventID` (the `eventId` from `GetOdds`), or for a sport by `Sport`
and `StartDate` over at most 7 days, and page with `Limit` (at most 500) and `Offset`.
A market missing from a row was not quoted at that read, and a percentage missing from
a market is nil, not 0: BetMGM (`betmgm`) publishes ticket percentages only, on the live
board (`GetSplits`) and in the history alike.

### v2 books

Every v2 book goes through two methods. `Data` is the book's own JSON, exactly as it
was published, as a `*json.RawMessage`: usually an object keyed by market or event id,
but some books send `[]` or `null` when they have nothing.

```go
leagues, err := c.GetV2Leagues(ctx, "draftkings", "soccer")
board, err := c.GetV2(ctx, "draftkings", "soccer", "england-premier-league")
var markets map[string]json.RawMessage
if board.Data != nil {
	_ = json.Unmarshal(*board.Data, &markets) // stays nil when the book sent [] or null
}
for marketID, raw := range markets {
	// decode raw into your own type for this book
}
```

A new v2 book needs no SDK release; pass its key as the URL has it, including one that
starts with a digit (`4casters`, `888sport`). `owls.V2EventName(book)` gives its
WebSocket event (`<book>-v2-update`, except BetOnline's `betonline-realtime`). Some
books are REST only and send no event: 888sport, betmgm, bookmaker, borgata, bwin, coral, courtside,
gemini, hardrock, ladbrokes, novig, og, pick6, polymarketus, stake, underdog and underdogpredict. `mma` is REST only on kalshi and polymarket, whose events
carry their other sports. Every v2 event decodes into `owls.V2Update`. Books differ
in what they send, so `Markets` (a list of `{marketId, hash, kind, data}` or a count),
`Timestamp` (epoch milliseconds or an ISO string), `Events`, `Data`, `Raw` and the
fields only some books send (`Count`, `TotalCount`, `Leagues`, `Heartbeat`,
`MatchupIds`, `RemovedIds`, `RemovedMatchupIds`, `RemovedGhids`) stay `json.RawMessage`.

`GetV2Markets(ctx, book, sport, league, marketIds)` returns only the entries you name:
a comma-separated list of market ids and prefixes ending in `*` (at most 50), or `*` for
every entry. Every v2 book except hardrock, mybookie, stake, thunderpick, underdog and
underdogpredict reads it. It is also how you ask for the entries a book leaves out by default:
DraftKings `props-*` (its US-sport player props), `tab-*` (further market tabs),
`more-*` (the rest of the game page) and `futures-*`, FanDuel `extra-*`, `futures-*` and
`yourway-*` (nba and nfl), Fanatics `extra-*` (nba and nhl), Bovada `props-*`, theScore
Bet and Courtside `ev-*`,
Fanatics Markets `books-*` (its live order books), Polymarket US `full-*` (each event's full market catalog), OnyxOdds
`full-*` (each game's whole catalog), Cloudbet `full-*` (every market of a few games in play or about to
start) and bet365 and bet365us `betbuilder-*` (soccer Bet
Builder markets) and `futures-*` (futures boards). On a default request `Meta.DefaultExcluded` says how
many entries were left out and the `marketIds` value that includes them (bet365 and
bet365us send a bare count there, which it does not hold: it stays nil); with a filter,
`Meta.MarketIds` echoes it and `Meta.MarketsFilteredOut` counts what it left out.
DraftKings, Fanatics Markets, Polymarket US and OnyxOdds also send `Meta.MarketAges`, the
seconds since each returned entry was last confirmed.

```go
books, err := c.GetV2Markets(ctx, "fanaticsmarkets", "nfl", "", "books-*")
full, err := c.GetV2Markets(ctx, "polymarketus", "nfl", "nfl", "full-*")
```

**Order books.** `GetKalshiV2OrderBook` and `GetPolymarketUsV2OrderBook` return every
resting price, for a whole Kalshi league or Polymarket US event in pages, or for the exact
`MarketIDs` you name:

```go
p := owls.V2OrderBookParams{League: "kxnbagame"}
for {
	page, err := c.GetKalshiV2OrderBook(ctx, "nba", p)
	if err != nil {
		return err
	}
	for ticker, b := range page.Data { // both sides are bids, best LAST
		if n := len(b.OrderbookFp.NoDollars); n > 0 {
			fmt.Println(ticker, "best no bid", b.OrderbookFp.NoDollars[n-1])
		}
	}
	if page.NextCursor == nil {
		break
	}
	p.After = *page.NextCursor
}
```

**DraftKings boards on the WebSocket.** `DraftKingsV2BookSubscription` takes `Board` (the US
sports' `main` and `game-*` entries) and `BoardProps` (their `props-*` entries). With either
on, a `V2Update` whose `Removed` is true means the entry `MarketID` left the board: delete it.

**OnyxOdds** (book `onyxodds`) is a sweepstakes social sportsbook. `Data` is keyed by
OnyxOdds' game id (its `ojId`, such as `54023-24860-2026-11-16`) and holds two kinds of
entry, each as OnyxOdds serves it. `<ojId>` entries are the games of its league list:
teams, start, status, live state, and `markets` (`{marketKey: {selectionName: selection}}`)
with the main lines and the props its tabs carry; futures carry their whole market here.
`full-<ojId>` entries are each game's whole catalog (periods, alternates, every player
prop), up to a few MB a game, and are left out by default: ask with marketIds `full-*`
for every game or `full-<ojId>` for one. Prices are American odds, `lastPrice` on each
selection, and each selection has a stable `semanticId`. nba, ncaab, wnba, nfl, ncaaf,
cfl, nhl and mlb are one league each (pass an empty league); the other sports
(basketball, american-football, hockey, baseball, soccer, tennis, mma, boxing, esports,
table-tennis, golf, motorsport) are keyed by league (`GetV2Leagues`), and an empty league
merges them. Every entry is refreshed within 90 seconds, and `Meta.Status` reads `stale`
after about two missed refreshes (the threshold is in the API manifest); `Meta.MarketAges`
gives each returned entry's age. A few long futures ids are served under a stable shorter
key, so match a game on its entry key, not on the object's own `ojId`.

```go
games, err := c.GetV2(ctx, "onyxodds", "nba", "")
catalogs, err := c.GetV2Markets(ctx, "onyxodds", "nba", "", "full-*")
```

Unlike the other v2 events, `onyxodds-v2-update` carries DELTAS, not whole games: for each
game of one league that moved, OnyxOdds' own socket frames since the last message,
unchanged and in arrival order, sent in batches each second. Each `Markets` entry is
`{marketId, hash, kind: "delta", data: {frames, gap}}`, `marketId` being the game's
`<ojId>` entry key. A frame is `{type, payload, timestamp}`: `odds_update` carries
`payload.odds[]` (each with `semanticId`, `price`, `isMain`, `points`), `lock_update`
carries `payload.lockedLines[]` (`semanticId`, `isLocked`), `game_status` carries
`status`, `isLive`, `homeScore`, `awayScore` and `gameState`, and `game_hidden` means the
game was taken down. Apply each frame to your copy of the game by `semanticId` (an
`odds_update` price is the selection's new `lastPrice`). `RemovedIds` lists the entries
that left the board. Load the board with `GetV2` on every `connect` event, the first and
every reconnect, then apply the deltas on top. Subscribe with
`V2: map[string]map[string]any{"onyxodds": {"nba": "*"}}`.

`gap: true` means frames may have been missed for that game: our feed reconnected or
restarted, or a buffer overflowed. After a reconnect or restart every subscribed game
carries it at once, hundreds of them, so do NOT re-read gapped games one by one: that
spends your rate limit, and a read made at once can return the entry from before the gap.
Reload the game's LEAGUE once, `GetV2(ctx, "onyxodds", sport, league)` (and
`GetV2Markets` with marketIds `full-*` if you keep full catalogs), after its entries have
refreshed. Our feed refreshes every entry within 90 seconds; an entry's `Meta.MarketAges` value
smaller than the seconds since the message's `Timestamp` shows that its refresh has
happened. Keep the frames received since the gap message, and after the reload apply them
again, in order, on the reloaded board: a plain reload rolls back the moves made after each
entry's last read, and frames carry absolute values, so replaying them is safe.

```go
type onyxGame struct {
	MarketID string `json:"marketId"`
	Data     struct {
		Frames []struct {
			Type    string          `json:"type"` // odds_update, lock_update, game_status, game_hidden
			Payload json.RawMessage `json:"payload"`
		} `json:"frames"`
		Gap bool `json:"gap"`
	} `json:"data"`
}
// A league with a pending reload: when its last gap arrived, and every game's frames
// from its first gap on.
type onyxGap struct {
	at      time.Time
	pending []onyxGame
}
gaps := map[string]*onyxGap{} // by sport and league; handlers run one at a time

s.On(owls.V2EventName("onyxodds"), func(raw json.RawMessage) {
	u, err := owls.Decode[owls.V2Update](raw)
	if err != nil || u.Markets == nil || u.Sport == nil || u.League == nil {
		return
	}
	var games []onyxGame
	_ = json.Unmarshal(*u.Markets, &games)
	apply(games) // your code: each game's frames, in order, on your board by semanticId
	// One message is one league: one reload for the league, never a read per gapped game.
	key := *u.Sport + "/" + *u.League
	for _, g := range games {
		if g.Data.Gap {
			if gaps[key] == nil {
				gaps[key] = &onyxGap{}
			}
			gaps[key].at = time.Now() // the reload waits for the latest gap's refresh
		}
	}
	gp := gaps[key]
	if gp == nil {
		return
	}
	gp.pending = append(gp.pending, games...) // the frames from the gap on, in order
	if time.Since(gp.at) < 90*time.Second {
		return // checked again on the next message; add a timer if the league can go quiet
	}
	board, err := c.GetV2(ctx, "onyxodds", *u.Sport, *u.League) // and full-* if you keep catalogs
	if err != nil {
		return // tried again on the next message
	}
	replaceLeague(board) // your code: the league's board becomes the reloaded one
	apply(gp.pending)    // then replay the kept frames, in order
	delete(gaps, key)
})
```

**Rebet** (book `rebet`) is a social sportsbook. `Data` is keyed by Rebet's Sportradar
match id with the colons replaced (`sr:match:73696984` is `match-73696984`); each entry is
`{event, markets, fullMarketsAt}`: the game as Rebet's board lists it, its full market
catalog with player props once read (null until then), and when a detail read last changed
it. Outcomes carry `odds` (a decimal string) and `display_odds` (decimal, american,
fractional). nfl, ncaaf, cfl, nba, ncaab, wnba, nhl and mlb are one league each; soccer,
tennis and mma are keyed by league, and an empty league merges them. `Meta.Status` reads
`stale` after 60 seconds. `rebet-v2-update` sends the games that changed, each whole,
in batches each second, with `RemovedIds`.

**bet365 US** (book `bet365us`) is bet365's US state book, priced separately from
`bet365`, with the same shapes and sports; its event is `bet365us-v2-update`.

`GetV2(ctx, "bet365", "nba", "")` also carries bet365 US's NBA player over/unders, which
bet365's international site does not list: `us-player-ou` and `us-points-ou` in `Data`, each
the bet365us entry (`player-ou`, `points-ou`) exactly as stored. `Meta.MarketSources` names
them, keyed by their key in `Data`: an `owls.Bet365V2MarketSource` with `Source`
(`bet365us-v2`), `MarketID` (the bet365us id), `CacheTimestamp` and `AgeSeconds`; an entry
not listed there comes from `Meta.Source`. They ship only while fresh (captured within 750
seconds) and only beside bet365's own entries, unless `marketIds` names only them (`us-*`);
`Meta.Status` and `Meta.AgeSeconds` keep dating bet365's own entries (on `us-*` alone they
describe only these). REST only: `bet365-v2-update` does not carry them.

**bet365 darts** is pre-match only, by league, while bet365 lists a tournament
(`GetV2(ctx, "bet365", "darts", "pdc-world-championship")`). A fixture's `startTimeConfirmed`
is false while its `startTimeUtc` is a time several matches share, and `Meta.MissingMarkets`
(`owls.Bet365V2MissingMarket`) says why a market is not in `Data`.

**BetMGM** (book `betmgm`) on v2 holds whole soccer games and, on the other sports, futures.
Soccer is before kickoff, by league (`GetV2(ctx, "betmgm", "soccer", "premier-league")`): one
`game-<fixtureId>` entry per game with every market BetMGM lists in `optionMarkets`. Pass a
league, because the merged board is large enough to come back cut short (`Meta.Status`
`partial`). A market or option is open only while its `status` is `Visible` and the game's
`isOpenForBetting` is true. The other sports are futures only: one `futures-<fixtureId>` entry
per futures fixture (champion, conference and division winners, awards, season wins, the
draft), as BetMGM lists it, with BetMGM's own prices. nba, nfl, nhl, mlb, ncaab and ncaaf are
one league each (pass an empty league). Game lines and player props are on `GetOdds` and
`GetProps`, not here. Futures are re-read every 10 minutes and `Meta.Status` reads `stale`
once they are 30 minutes old. REST only.

**SX Bet** (book `sxbet`) is a peer-to-peer sports exchange whose binary markets are priced
as implied probabilities. nfl, ncaaf, nba and ncaab are one league each (pass an empty
league); soccer is keyed per SX league (`english-premier-league-29`, from `GetV2Leagues`)
and the league is required: without it the call is a 400. `Data` holds two entries per SX
event, keyed by SX's event id lower-cased: the catalog `l19767209` (`owls.SxBetEvent`: the
league, the fixture or nil, SX's market rows with `MarketHash`, `OutcomeOneName`,
`OutcomeTwoName`, `Type`, `Line`, `MainLine`, and the live score) and its prices
`odds-l19767209` (`owls.SxBetOdds`: `BestOdds[marketHash]` is SX's best level on each side,
and `OddsAt`); `owls.IsSxBetOddsKey(key)` tells the two apart. There is no `odds-*` entry until a first price is read, a market with no row
is not priced, and a side that is nil has no order resting. `GetV2Markets` takes marketIds
as the other books do (`odds-*` for the prices alone). `Meta.Source` is `sxbet-v2`, and
`Meta.Status` reads `stale` after 180 seconds.

Prices are in the resting MAKER's frame, as decimal strings: `PercentageOdds` is the makers'
implied probability times 1e20, and `Size` their total stake at that price in USDC base units
(6 decimals). To BACK outcome one you take the makers resting on outcome TWO, at
`1 - PercentageOdds / 1e20`, and the reverse. `owls.SxBetBackPrices(row)` does this on
integers and returns, for each outcome, `Probability`, `Decimal`, `American` (rounded half
up on the exact ratio, -100 at exactly 0.5) and the most you can stake against that level,
`MaxStake` (base units, `Size * (1e20 - p) / p` rounded down) and `MaxStakeUSDC`. A side is
nil when nobody rests on the other side; a malformed string is an error.

```go
board, err := c.GetV2(ctx, "sxbet", "nba", "")
if err != nil {
	return err
}
var data map[string]json.RawMessage
if board.Data != nil {
	_ = json.Unmarshal(*board.Data, &data)
}
for key, raw := range data {
	if !owls.IsSxBetOddsKey(key) {
		continue // a catalog entry: owls.Decode[owls.SxBetEvent](raw), markets by MarketHash
	}
	odds, err := owls.Decode[owls.SxBetOdds](raw)
	if err != nil {
		continue
	}
	for hash, row := range odds.BestOdds {
		one, two, err := owls.SxBetBackPrices(row)
		if err != nil {
			continue
		}
		if one != nil { // backing outcome one; two is backing outcome two; nil: no price
			fmt.Println(hash, one.American, one.Decimal, one.MaxStakeUSDC)
		}
		_ = two
	}
}
```

Worked example: a row with `OutcomeTwo` `{PercentageOdds: "59000000000000000000", Size:
"5698520000"}` (makers backing outcome two at 0.59, 5,698.52 USDC) lets you back outcome one
at probability 0.41: decimal 2.439, American +144, for up to 3,959,988,474 base units
(5698520000 x 41 / 59, rounded down), 3,959.988474 USDC. With `OutcomeOne`
`{PercentageOdds: "39875000000000000000", Size: "190640000"}` you back outcome two at
0.60125: American -151, up to 287,454,043 base units (287.454043 USDC). On a half the
rounding goes up: against makers at 0.68 you back at 0.32, exactly +212.5, so +213.
`owls.SxBetProbability` and `owls.SxBetUSDC` read one string each.

`sxbet-v2-update` sends the catalog and `odds-*` entries that changed, each whole (replace
yours by `marketId`), in batches each second, with `RemovedIds`; it is a push of changed
entries, not a tick-by-tick feed. Load the board with `GetV2` on every `connect` event, then
apply the updates. Subscribe with
`V2: map[string]map[string]any{"sxbet": {"nfl": "*", "soccer": []string{"english-premier-league-29"}}}`.

**Pick'em boards: Sleeper, Splash, ParlayPlay, PrizePicks and Dabble** (books `sleeper`,
`splash`, `parlayplay`, `prizepicks`, `dabble`) are daily-fantasy pick'em boards, not
sportsbooks: there are no odds, and each book prices a More/Less pick its own way, passed
through as published. `Data` holds one entry per game, keyed `game-<id>` (PrizePicks also
`league-<id>` for projections with no game); the entries stay raw JSON here:

| Book | Entry | The pick's price |
|---|---|---|
| `sleeper` | `{game_id, teams, players, lines}` | `lines[].options[]`: `outcome` over/under, `outcome_value` (the line), `payout_multiplier` (a decimal string) |
| `splash` | `{game_id, props}` | `props[]`: `line`, `over_probability`, `under_probability` |
| `parlayplay` | `{match_id, match, offerings}` | `offerings[].stats[].altLines.values[]`: `selectionPoints`, `decimalPriceOver`, `decimalPriceUnder` (0: side not offered), `isMainLine` |
| `prizepicks` | `{game_id, game, projections, included}` | `projections[].attributes`: `line_score`, `odds_type` (standard, goblin, demon), `stat_type`; players in `included` |
| `dabble` | `{fixture_id, fixture_name, props}` | `props[].selectionOptions[]`: `type` more/less, `lineValue`, `price` (a decimal string); some props offer only `more` |

Every sport is one league except soccer, keyed by competition (each book its own keys, from
`GetV2Leagues`); an empty league merges the competitions (`Meta.Merged`, with `Leagues`
naming the entries each contributed). `Meta.Status` reads `stale` past 120 seconds
(Sleeper, ParlayPlay), 150 (Splash, Dabble) or 180 (PrizePicks). Each book's event
(`sleeper-v2-update`, ...) sends the games that changed, each whole, in batches each second,
with `RemovedIds`; nothing is sent on subscribe, so load the board on every `connect`.
Subscribe with `V2: map[string]map[string]any{"prizepicks": {"nba": "*", "soccer": []string{"epl"}}}`.

**Books that share a trading platform** carry the same or nearly the same prices, so do not count them as
independent opinions:

- `fourwinds`, `desertdiamond`, `unibet`, `leovegas`, `paf`, `atg`, `svenskaspel` and `jacks` run on the platform of `betrivers`,
  `ballybet` and `betparx`. The shape (`{event, betOffers}` per event id) and the event ids are the same; pass
  a league for a complete board.
- `borgata` carries `betmgm`'s prices, and `bwin` mostly does.
- `ladbrokes` and `coral` are sister brands whose prices mostly match.

**Prices of the new books, as each book sends them.** `gemini` and `robinhood` are prediction markets: prices
are strings from 0 to 1 per $1 contract, not American odds. `ladbrokes` and `coral` send `priceNum`,
`priceDen` and `priceDec` as strings. `cloudbet` and `jazzsports` send decimal odds. `matchbook` is a betting
exchange: each runner's `prices` hold `side` `back` (you can bet on it at that price) and `lay` (you can bet
against it), with `available-amount` in USD; its commission is not in the prices, and its ids are strings.

**Smarkets** (book `smarkets`) is a UK betting exchange, soccer only: a curated set of major
competitions keyed `epl`, `laliga`, `champions-league`, ... (`GetV2Leagues(ctx, "smarkets",
"soccer")`; an empty league merges them). `Data` holds one entry per game, `game-<eventId>`
(`owls.SmarketsGame`): its main markets (`SmarketsMarket`, `MarketType.Name` such as
`WINNER_3_WAY` or `OVER_UNDER` with its line in `MarketType.Param`), each market's
contracts (`SmarketsContract`, one per outcome) and each contract's order book, `Bids` and
`Offers` of `SmarketsLevel` `{Price, Quantity}`. `Price` is the implied probability times
10000 (3077 is 30.77%, decimal 10000 / 3077 = 3.25); `Quantity` is the level's total pot
if matched, the backer's plus the layer's stake, in 1/10000 GBP. It is not a stake: taking
an offer you stake up to `Quantity x Price / 1e8` GBP, hitting a bid you risk up to
`Quantity x (10000 - Price) / 1e8` GBP. To BACK an outcome you take the best (lowest) offer;
to LAY it, the best (highest) bid.

Order books are re-read about every 30 s for games in play, about every 90 s for games
starting within 24 h, and about every 3 minutes otherwise; `Meta.AgeSeconds` is the age of the
oldest book on the board (`Meta.Status` reads `stale` past 300 seconds). Smarkets delays quotes to
readers without an account, so books can lag Smarkets' own site. A merged request is capped: it
reads `partial`, with `Meta.Truncated`, when games were left out, so fetch by league for a whole
competition. `smarkets-v2-update` sends only games whose books changed, each game whole, plus
`RemovedIds`; nothing is sent on subscribe, so load the board with `GetV2` on every `connect`.

`owls.SmarketsBackPrice(contract)` and `owls.SmarketsLayPrice(contract)` read the book:
`Probability`, `Decimal`, `American` (the magnitude rounded half up on the exact ratio, then
the sign: 6800 is -213, 5000 is -100), the raw `Price` and `Quantity`, and the pot in GBP
split into `BackStakeGBP` and `LayLiabilityGBP`. They pick the best level by price, not by
position, among levels with an integer price from 1 to 9999 and a positive quantity; any
other level is skipped, never an error. A level never fails to decode: a field is kept only
when it is a bare JSON number (a quoted `"3077"` is not one), and a level that is not an
object decodes empty, so one bad level cannot fail the decode of a game. No offers means no
back price and no bids (common)
no lay price: nil. `owls.SmarketsLevelPrice(level)` and `owls.SmarketsProbability(price)`
convert one price and return an error unless it is an integer from 1 to 9999.

```go
board, err := c.GetV2(ctx, "smarkets", "soccer", "epl")
if err != nil {
	return err
}
var data map[string]json.RawMessage
if board.Data != nil {
	_ = json.Unmarshal(*board.Data, &data)
}
for _, raw := range data {
	game, err := owls.Decode[owls.SmarketsGame](raw)
	if err != nil {
		continue
	}
	for _, m := range game.Markets {
		for _, ct := range m.Contracts {
			if back := owls.SmarketsBackPrice(ct); back != nil {
				fmt.Printf("%s, %s: back at %.2f (%+d), stake up to %.2f GBP\n", m.Name, ct.Name, back.Decimal, back.American, back.BackStakeGBP)
			}
			if lay := owls.SmarketsLayPrice(ct); lay != nil {
				fmt.Printf("%s, %s: lay at %.2f (%+d), risk up to %.2f GBP\n", m.Name, ct.Name, lay.Decimal, lay.American, lay.LayLiabilityGBP)
			}
		}
	}
}
```

(`ExampleSmarketsBackPrice` in `example_test.go` runs this loop on a real game and checks its
output.) Worked example: offers `[{3077, 5939082}, {3125, 87493253}]` back the outcome at probability
0.3077, decimal 3.2499 (3.25), American +225, for a stake of up to 5939082 x 3077 / 1e8 =
182.74555314 GBP (182.75 to the penny); bid `{3030, 80210174}` lays it at decimal 3.3003,
risking up to 80210174 x 6970 / 1e8 = 5590.6491278 GBP. Subscribe with
`V2: map[string]map[string]any{"smarkets": {"soccer": []string{"epl", "champions-league"}}}`.

**MyBookie live only.** `GetMyBookieV2Live(ctx, "nba")` returns only the games in play, each
with only its in-play markets.

**MyBookie changed markets.** Add `"changedMarketsOnly": true` to the mybookie subscription
(`V2: map[string]map[string]any{"mybookie": {"nba": "*", "changedMarketsOnly": true}}`) to
receive `owls.EventMyBookieMarketsV2Update` (`mybookie-markets-v2-update`) INSTEAD of
`mybookie-v2-update` for those sports: per sport, at most every 5 seconds and only when
something changed, each changed game with only its new or changed markets, each whole
(`owls.MyBookieV2MarketsUpdate`; replace a market by its `gmid`, drop `RemovedGmids` and
`RemovedGhids`; `Full` means the game is sent whole for the first time). To sync, hold the
messages, load `GetV2(ctx, "mybookie", sport, "")`, then apply the held messages whose
`StreamID` equals the board's `Meta.StreamID` and whose `Timestamp` is later than its
`Meta.Timestamp`. `Seq` goes up by 1 per message for a sport within one stream: a gap, another
`StreamID` or a reconnect means load the board again.

**Polymarket US** (book `polymarketus`) is the CFTC-regulated US exchange, not global
Polymarket: its own events, ids and prices, probabilities in 0..1 sent as strings. It is
REST only, and `league` is required for every sport (`GetV2Leagues`; season-long futures
sit under `<league>-futures`, such as `nfl-futures`).

**DraftKings Pick6** (book `pick6`) is a pick'em board, not a sportsbook: no odds, only
More/Less picks on players' stat lines, each side with a multiplier. Every sport is one
league, so pass an empty league. `Data` holds Pick6's own responses: `pickgroups` (the
sport's pick groups and their games) and `cards-<pickGroupId>-<pickCategoryId>` (one
category's player cards). In a card's `activePickableMarkets[].activeSelections`,
`statLinePropositionId` 1 is More and 2 is Less, each with its `standingsMultiplier`.
`GetV2Markets(ctx, "pick6", "nba", "", "cards-*")` returns every category without the
pick-group list. It is REST only and read about every 60 seconds; `Meta.Status` reads
`stale` after 240 seconds.

**Fanatics Markets order books** arrive on their own event,
`owls.EventFanaticsMarketsBooksV2Update` (`fanaticsmarkets-books-v2-update`, decoded into
`owls.V2Update`), when the subscription asks for them next to its sports:
`V2: map[string]map[string]any{"fanaticsmarkets": {"nfl": "*", "books": true}}`. Each
market is a `books-*` entry, whole or a patch (merge by symbol; null means that book is
gone), with `RemovedIds`. `fanaticsmarkets-v2-update` keeps carrying the events alone.

**Prop Builder** (book `propbuilder`; sports `nfl`, `ncaaf`, `nba`, `wnba`, `nhl` and
`mlb`, each one league, so pass an empty league) is a pregame player-props board:
Over/Under lines, "N+" ladders, Player Doubles, player vs player, and game markets.
Several sportsbooks embed this board, and its prices were identical on every site we
compared. Odds are decimal, and a market whose `oddsOverride` is above 1 is priced at
`oddsOverride` instead of `odds`. A game leaves the board when it starts. `Data` is keyed
by entry id, family first:

| Entry id | Holds |
|---|---|
| `game-{gameId}` | The game: `home`, `away`, `startTime`, its tab map (`categories`) and `entries`, every entry id of the game |
| `ou-{gameId}-{stat}-{hash}` | Over/Under lines for one statistic: `condition` 3 is over and 1 under, `value` is the line |
| `ss-{gameId}-{stat}-{hash}` | The "N+" ladder for one statistic: `value` 2 means 2 or more |
| `gfm-{gameId}-{stat}-{hash}` | One game-market group (`to win`, `handicap win`, `total points`) |
| `ppd-{gameId}` | Player Doubles: two legs at one price |
| `h2h-{gameId}` | Player vs player |

Read the statistic from an entry's `statistic`, not from its id. `gameId` is the board's
own game id, not a `GetOdds` event id. More families may be added, so skip one you do not
handle. The game markets are sold as parlay legs only, and a leg's price is not a parlay
price.

```go
// Every Over/Under and N+ board of the sport.
nfl, err := c.GetV2Markets(ctx, "propbuilder", "nfl", "", "ou-*,ss-*")
// One game; the "-" before "*" keeps game 2816110 out.
game, err := c.GetV2Markets(ctx, "propbuilder", "nfl", "",
	"game-281611,ou-281611-*,ss-281611-*,gfm-281611-*,ppd-281611,h2h-281611")
```

`propbuilder-v2-update` pushes the entries that changed within seconds, each one whole
(replace yours by `marketId`), and `RemovedIds` for the entries that left the board.
Load the board with `GetV2` on every `connect` event, the first and every reconnect, then
apply the updates. Updates can arrive while the board loads: hold them, and apply them on
top of the board once it is in. (Handlers run one at a time, so a `GetV2` call inside the
`EventConnect` handler holds them for you, up to the stream's 64-event queue.) Subscribe with
`V2: map[string]map[string]any{"propbuilder": {"nfl": "*"}}`.

### Same game parlays

```go
res, err := c.BuildSgp(ctx, "mlb", owls.SgpBuildParams{
	EventID: "35989831",
	Book:    "fanduel",
	Legs: []owls.SgpLeg{
		{Type: "moneyline", Selection: "New York Yankees"},
		{Type: "player_prop", Player: "Aaron Judge", Category: "hits", Side: "over", Line: owls.Ptr(1.5)},
	},
})
```

The API prices parlays on fanduel (Ohio quotes), draftkings (the `State` you send, default
`nj`; `Meta.State` names the state priced), hardrock (Arizona), betrivers (Pennsylvania),
ballybet and betmgm (New Jersey), caesars (Colorado), bet365, betparx (Pennsylvania),
thescore (Ontario), fanatics and novig (`CompareSgp` and `BatchSgp` ask the last four only
when you name them in `Books`). Novig charges a parlay fee on top of the stake: `Sgp` is the
price after it (`FeeIncluded`) and `Sgp.BeforeFee` the price before it. (`GetSgpEvents(ctx, sport,
book)` lists each book's events; draftkings is the default book). `EventID` is a string for
every book: FanDuel's id is a number in `GetSgpEvents`, every other book's a string.

Books have plan minimums: FanDuel, bet365 and DraftKings are Hall of Fame only. When a
book's minimum is about to change on a set date, a lower plan's answers for it carry `Notices`
(`owls.SgpNotice`) until then. A book above the plan is a 403 with `Code`
`SGP_BOOK_TIER_REQUIRED` (`Details` lists `availableBooks`), refused before anything is
priced; on `CompareSgp` and `BatchSgp` mode `compare` that book is a `tier-required` status
instead. Since DraftKings is the default book, `GetSgpEvents` without a book
below Hall of Fame is that 403: name a book from `availableBooks`. `State` is two letters and
only a book that prices by state reads it (DraftKings today). On `BuildSgp`, only for such a book
is a malformed state a 400 `SGP_STATE_INVALID` and a state it does not run in a 400
`SGP_STATE_UNSUPPORTED`; every other book ignores `State`, malformed or not. `CompareSgp` and
`BatchSgp` refuse a malformed state for the whole request (400 `SGP_STATE_INVALID`) and list a
book that does not run in the state as `unsupported`.

MMA (UFC and PFL, FanDuel) takes `fight` legs: `{Type: "fight", Market: "moneyline",
Selection: "Charles Oliveira"}`, `Market` `total_rounds` (`Selection` `"Over"` or
`"Under"`, `Point` the rounds line), `method` (`"Charles Oliveira by KO/TKO"`),
`go_distance` (`"Yes"` / `"No"`) or `round` (`"Round 2"`).

A 422 that reports unresolved legs or a refused slip is returned, not an error: check
`res.Success` and `res.ReasonCode`. A 503 with `Code == owls.SgpNoPriceCode` means no
usable price came back; wait `RetryAfter` (2 s when the server sends no header). A 503 with
`Code` `not-open-yet` (`RetryAfter` 900 s) means the book lists the game but has not opened
its same game parlay builder for it yet (BetMGM opens it on or near game day): nothing was
priced, the build is given back, and the same params can be sent again later.

On NHL, Hard Rock also prices `team_total` legs (`{Type: "team_total", Team: "Boston
Bruins", Selection: "over", Point: owls.Ptr(2.5)}`) and period legs: `Period` `"P1"`,
`"P2"` or `"P3"` on a moneyline, spread or total leg prices that period. A period
moneyline is the period's 3-way result, so its `Selection` is a team or `"Tie"`. Every
other book refuses these legs: `BuildSgp` answers a 422 (`ReasonCode` `unresolved`), and
`CompareSgp` and `BatchSgp` report that book as `unsupported`.

MVP and Hall of Fame plans also get:

- `Fair: true` on `SgpBuildParams`: a priced 200 carries `res.Fair` (`SgpFairBlock`), our
  estimate of the parlay's price from de-vigged leg probabilities and the book's own
  correlation, beside the book's `Sgp`, never in place of it. `Fair.Price` is nil with
  `Fair.Why` when it cannot be made.
- `CompareSgp(ctx, sport, owls.SgpCompareParams{EventID, Legs, ...})`: the same legs on
  every book at once, from OUR event id (as `GetOdds` gives it), each book's own answer in
  `Books` with a `Status` (`priced`, `refused`, `unresolved`, `busy`, `no-price`, `timeout`,
  `event-not-listed`, `ambiguous-event`, `unsupported`, `tier-required`, `disabled`,
  `skipped`, `not-open-yet`, `pending`; more can be added) and `Best`. A book that does not price is not an error. A book that priced the
  same legs in the last 15 seconds may answer from that quote (`Cached`), unless `Fresh`.
  With `First: true` the answer goes out as soon as one book has priced, and every book,
  FanDuel included, gets `DeadlineMs`; books still pricing then are `pending`, and
  `Pending` (`"cancel"`, the default, or `"keep"`) says whether they are stopped or finish
  and feed the quote cache. `Meta.First` is true when the answer went out early (false with
  `Meta.FirstReason` when it was answered as without `First`), `Meta.FirstBook` and
  `Meta.FirstMs` name the price that ended the wait (nil when none priced) and
  `Meta.BooksPending` counts the pending books.
- `BatchSgp(ctx, sport, owls.SgpBatchParams{Mode: "book", Book: "draftkings", Parlays: ...})`:
  up to 10 parlays on one book, or with `Mode: "compare"` up to 4 on every book. Results
  come back in request order with your `Ref`; one with `Status` `not-started` was not
  priced: send it again. A batch can take close to 40 seconds, so it waits at least 45 s
  whatever a shorter `WithTimeout` says.
- `CompareSgpCombo(ctx, owls.SgpComboCompareParams{ComboTicker: "KXMVE..."})` (or `Legs`, 2
  to 12 Kalshi markets with a `Side`): a Kalshi combo priced as the same game parlay it is.
  Each leg's translation is in `Combo.Legs[].Translated` (an `SgpLeg`), the game's OUR event
  id in `EventID`, and `Compare` is exactly what `CompareSgp` returns for those legs. A 422
  refusal is returned, not an error: `Success` false and `Code` `COMBO_NOT_A_COMBO`,
  `COMBO_LEGS_UNSUPPORTED` (`Combo.Legs[].Why`), `COMBO_MULTI_GAME` (`Games`) or
  `COMBO_EVENT_NOT_FOUND`. It reads Kalshi before pricing, so it waits at least 45 s whatever
  a shorter `WithTimeout` says.
- `GetSgpHistory(ctx, sport, owls.SgpHistoryParams{EventID: ...})` (or `Book` and
  `BookEventID`): the prices YOUR account was quoted for one game, newest first, from the
  calls above. Every priced answer carries `Meta.LegsHash`; pass it as `LegsHash` to
  see one parlay's quotes. `From` / `To` (ISO 8601) set the window, at most 7 days, default
  the last 24 hours (`From` alone: the 24 hours from it, up to now); `Limit` is 1 to 500, default 100. Only priced answers are kept, never a
  cached quote, from the day recording was switched on, for 90 days.

- `CompareParlay(ctx, owls.ParlayCompareParams{Legs: ...})`: a standard parlay, 2 to 12
  legs from DIFFERENT games (each `ParlayLeg` names its `Sport` and OUR `EventID`, then a
  full-game `moneyline`, `spread`, `total` or `player_prop` leg), priced on every book at once
  from our own `/odds` and `/props` boards, as a sportsbook prices it: the product of each
  leg's own price. No book is asked anything, so it answers at once and costs no SGP build.
  `Books` lists every book best first: `priced` books carry every leg (`Parlay`),
  `missing-leg` books do not (`MissingLegs`, and a nil `Legs[i]`). Refusals are
  `*owls.APIError` values with a `PARLAY_*` `Code` and the body in `Details`:
  `PARLAY_INVALID` (400), `PARLAY_SAME_GAME` (send those legs to `CompareSgp`),
  `PARLAY_EVENT_NOT_FOUND`, `PARLAY_EVENT_OVER`, `PARLAY_PLAYER_AMBIGUOUS` and
  `PARLAY_LEG_UNMATCHED` (422). It counts as one request against the plan's limit.

On a lower plan those are a 403 with `Code` `SGP_TIER_REQUIRED` (below Rookie a build is a
403 `FORBIDDEN` whatever its options); a 503 `SGP_FEATURE_DISABLED` means the feature is
not switched on yet. A 429 `SGP_COMPARE_TOO_MANY_BOOKS` or `SGP_BATCH_TOO_LARGE` needs more
builds than the key's limit allows at all: waiting never helps, ask for fewer books or
parlays. The pricing calls are never retried: every attempt is a real pricing request.
`GetSgpHistory` is a read: `WithRetry` retries its 429s and 503s, including
`SGP_HISTORY_UNAVAILABLE` (the history could not be read just then, `RetryAfter` 5 s).

### Webhooks

Webhooks are in beta. MVP and Hall of Fame plans can register HTTPS endpoints that
receive signed POSTs (MVP 3 endpoints, Hall of Fame 10): `line.moved` (Pinnacle's main
moneyline, spread or total for a game that has not started moved by at least your
step), `ev.found` (a price on the EV board became tradeable at or above your `min_ev`),
`game.started`, `game.final` (never for a postponed or cancelled game) and
`props.graded`. Each type covers its own sports; a sport an event type does not cover
is refused with a 400 (`sport_not_covered`), and so is an event type that is not open
yet (`event_type_unavailable`).

```go
created, err := c.CreateWebhook(ctx, owls.CreateWebhookParams{
	URL:        "https://example.com/owls",
	EventTypes: []string{owls.WebhookEventLineMoved, owls.WebhookEventEvFound},
	Filters: &owls.WebhookFiltersInput{
		Sports:    []string{"nba", "nhl"},
		LineMoved: &owls.WebhookLineMovedFiltersInput{PriceStepPp: 2, PointStep: 1},
		EvFound:   &owls.WebhookEvFoundFiltersInput{MinEv: 3},
	},
})
if err != nil {
	log.Fatal(err)
}
secret := *created.Data.Secret // returned ONCE: store it
id := *created.Data.ID

_, _ = c.TestWebhook(ctx, id) // a signed webhook.test event
_, _ = c.ListWebhookDeliveries(ctx, id, &owls.WebhookDeliveriesParams{Limit: 10})
_, _ = c.UpdateWebhook(ctx, id, owls.UpdateWebhookParams{Enabled: owls.Ptr(false)})
rotated, _ := c.RotateWebhookSecret(ctx, id, &owls.RotateWebhookSecretParams{ExpirePreviousAfterHours: owls.Ptr(24.0)})
saveSecret(id, *rotated.Data.Secret) // also returned ONCE; the old secret keeps signing for 24 hours
_, _ = c.DeleteWebhook(ctx, id)
```

The calls that change something are never retried. If one times out, list your
endpoints before creating again; rotate the secret of an endpoint whose secret you
never saw. Verify every delivery against the raw body, then dedupe on the event id
(delivery is at least once and unordered):

```go
http.HandleFunc("/owls", func(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
	if err != nil || !owls.VerifyWebhookSignature(body, r.Header.Get(owls.WebhookSignatureHeader), secret) {
		http.Error(w, "bad signature", http.StatusBadRequest)
		return
	}
	ev, err := owls.ParseWebhookEvent(body)
	if err != nil {
		http.Error(w, "bad body", http.StatusBadRequest)
		return
	}
	if alreadyHandled(ev.EventID()) {
		w.WriteHeader(http.StatusOK)
		return
	}
	switch ev := ev.(type) {
	case *owls.WebhookLineMovedEvent:
		log.Println(*ev.Data.Market, *ev.Data.Reason)
	case *owls.WebhookEvFoundEvent:
		log.Println(*ev.Data.Signal.Venue, *ev.Data.Signal.EvPercent)
	}
	w.WriteHeader(http.StatusOK) // any 2xx within 10 s acknowledges it
})
```

Answer with any 2xx within 10 seconds. 410 Gone disables the endpoint. Anything else,
a redirect included, is a failure: `line.moved` and `ev.found` are retried after about
5, 20 and 60 seconds, the other types up to 8 times over about a day, and nothing is
sent after the event's `expires_at`.

`Owls-Signature` is `t=<unix seconds>,v1=<hex HMAC-SHA256(secret, t + "." + raw body)>`,
keyed with the whole secret (`whsec_` included). During a secret rotation it carries a
v1 for each live secret, and either one verifies. `VerifyWebhookSignature` rejects a `t`
more than 5 minutes from your clock; `VerifyWebhookSignatureAt` takes the tolerance
and the clock. `ParseWebhookEvent` returns an `owls.WebhookEvent` (`EventID`,
`EventType`) holding the model of the event's type, or a `*owls.WebhookDeliveryPayload`
(with `Data` left raw) for a type this version does not know.

### Models

The response types are generated from the API's OpenAPI description
(`spec/openapi.json`), with Go initialisms in field names (`EventID`, `ID`). Every field
is optional: scalars are pointers (a missing spread is not a 0 spread), slices and maps
are nil when absent, and enums are plain strings, so a new value never breaks decoding.
Unknown fields are ignored. A value whose JSON type does not match its field is left
unset instead of failing the call. Union fields, fields whose type varies (a number or
a string, such as `Outcome.SelectionID`) and raw book data are `json.RawMessage`.
`owls.Ptr(v)` builds a pointer for the optional inputs.

`owls.Decode[T](raw)` decodes any payload the same way, for example a WebSocket event:
`n, err := owls.Decode[owls.ServerNotice](raw)`.

A `pinnacle-realtime` or `ps3838-realtime` frame is keyed by sport. `RealtimeOddsPayload`
has a field for each common sport; `owls.RealtimeSportEvents(raw, sport)` reads the
events of any sport from the raw frame, including one added to the API later.
`pinnacle-realtime` and `pinnacle-realtime-sync` frames can carry `Feed`
(`UpstreamAgeSeconds`, `Resubscribing`, `Stalled`, nil when absent), the same as `Meta.Feed` on
`GetRealtime`: `Stalled` is true when the sport has a game in play and Pinnacle has been
silent for longer than its normal quiet spells, so prices can be out of date while
frames keep arriving.

## WebSocket

```go
s := c.Stream(owls.WithSubscription(owls.Subscription{
	Sports: []string{"nba"},
	Books:  []string{"pinnacle"},
}))
s.OnOddsUpdate(func(u *owls.OddsUpdatePayload, err error) {
	// frames are partial after the first snapshot: merge by event id
})
s.On(owls.EventServerNotice, func(raw json.RawMessage) {
	log.Printf("server notice: %s", raw)
})
err := s.Run(ctx) // blocks until ctx ends, the key is refused or the server disconnects
```

WebSocket access needs the Hall of Fame plan, or a paid plan with the WebSocket add-on.

**Subscriptions survive reconnects.** The stream stores the last subscription it sent
and your props subscriptions, and sends them on every connect, in the handshake and as
messages. If the server does not acknowledge them within 5 s it sends them once more.

- `Subscribe(ctx, sub)` replaces the subscription; fields you leave out are cleared.
- `UpdateSubscription(ctx, patch)` merges the fields you set into it. A nil field is left
  alone; an empty one clears it: `Subscription{EventIDs: []string{}}` removes the event
  filter.
- `SubscribeProps(ctx, book, filter)` and `UnsubscribeProps(ctx, book)` manage the props
  streams (`""` for Pinnacle's `player-props-update`). On `fanduel` and `caesars`,
  `PropsFilter{ChangesOnly: true}` sends only the rows that changed, as
  `owls.EventFanDuelPropsChanges` / `owls.EventCaesarsPropsChanges`
  (`owls.PropsChangesPayload`), instead of whole boards.

These return `owls.ErrNotConnected` while the stream is not connected; use
`WithSubscription` for the first connect. The context only bounds the wait for a send
already in progress. Once a call has stored its change it writes it before returning
(within 10 s), so calls reach the server in the order they return.

Three `Subscription` fields are opt-ins rather than filters:

- `Realtime: &owls.RealtimeFeeds{PS3838: owls.Ptr(false)}` stops `ps3838-realtime` for the
  connection and keeps `pinnacle-realtime` (default: both). Only a literal false counts.
  `UpdateSubscription` replaces the whole object, so `Realtime: &owls.RealtimeFeeds{}`
  there turns `ps3838-realtime` back on. The `subscribed` acknowledgement carries the
  same type in `ClientSubscription.Realtime`.
- `Scores: true`, or a list of sport keys such as `[]string{"nfl"}`, opts in to
  `scores-update` (`owls.EventScoresUpdate`, payload `owls.ScoresUpdate`): a full live
  board per sport about every 30 seconds and a delta within a few seconds of a change.
- `Plays: true`, or a list of `nba`, `nhl`, `nfl`, `ncaaf` and `soccer`, opts in to `plays-update`
  (`owls.EventPlaysUpdate`, payload `owls.PlaysUpdate`): one message per sport within a
  few seconds of a new play, each game with the plays new or amended since the previous
  message. There is no full message: start from `GetPlays` and merge plays by `ID`.

**Events.** `On(name, fn)` receives each event's payload as `json.RawMessage`, in order,
on one goroutine; `owls.Decode[T]` turns it into a model type. Up to 64 events queue for
your handlers while the stream keeps answering the server's pings; after that it stops
reading, and the server drops a connection that falls too far behind. Keep handlers
quick: when the context ends, queued events are dropped and `Run` returns once the
handler that is running has returned. The stream also delivers `connect`, `disconnect`
and `connect_error` (the server's refusal, with `data.code`).

The server's own `error` event (`owls.EventError`, payload `owls.WSError` with `Code`
and `Message`) is delivered like any other event and does not close the connection.
The server sends it when it refuses a props subscription your plan does not include
(`TIER_REQUIRED`), when your key is revoked, when your connection limit is lowered, and
just before it disconnects a connection your account no longer allows:

```go
s.On(owls.EventError, func(raw json.RawMessage) {
	log.Printf("server error: %s", raw)
	if e, err := owls.Decode[owls.WSError](raw); err == nil && e.Code != nil && *e.Code == "TIER_REQUIRED" {
		// the plan does not include the props stream you subscribed to
	}
})
```

**Reconnects.** After the first successful connect, `Run` reconnects by itself:

- A dropped connection is retried after about 1 s. Each drop of a connection that had
  lasted less than 60 s doubles the delay, up to 30 s; a connection that lasts 60 s
  resets it.
- A refused reconnect the server marks retryable (for example `CONNECTION_LIMIT` while
  an old connection still holds your slot) is retried on its own schedule: 5, 15, 30,
  then 60 s for `CONNECTION_LIMIT`, 2, 5, 15, 30, then 60 s for the others.
- A reconnect refused for the account (`TIER_NO_WS`, `SUBSCRIPTION_INACTIVE`,
  `PAYMENT_OVERDUE`, `TRIAL_EXPIRED`, `TRIAL_UNVERIFIABLE`) is retried slowly, after
  30 s and then every 60 s. That covers a reconnect after a network drop or a server
  restart: it goes through once the invoice is paid or the plan upgraded.
- Every refusal retry is jittered, never sooner than the server's `retryAfterMs`, and
  at most 4 refusal retries of any kind are made in a minute. Each refusal is also
  delivered as a `connect_error` event, so you can see why the stream is waiting.
- Every other refusal the server marks not retryable ends `Run` with an
  `*owls.RefusalError`: a bad key (`MISSING_API_KEY`, `INVALID_API_KEY`,
  `API_KEY_DEACTIVATED`), a code this SDK does not know, or no code at all (an older
  server, where a bad key looks the same). Waiting never fixes a bad key, and every
  refusal counts toward the server's per-IP block.
- A disconnect sent by the server ends `Run` with `owls.ErrServerDisconnect`, and the
  stream does not reconnect after it. The server checks every connection's account
  every 5 minutes; when the plan, payment or trial no longer allows it, it sends an
  `error` event with the reason and then this disconnect. Call `Run` again once the
  account is fixed.

An expired trial deactivates the key, so the retry after `TRIAL_EXPIRED` meets
`API_KEY_DEACTIVATED` and `Run` returns. A cancelled subscription deactivates the key
too: until the account subscribes again, a reconnect meets `API_KEY_DEACTIVATED`. In
both cases, call `Run` again once the account is active.

If the very first attempt fails, `Run` returns the error at once (an
`*owls.RefusalError`, an `*owls.DialError` or a network error) so a wrong key or URL
fails fast. `RefusalError.Code` is one of the `owls.Refusal*` constants, for example
`owls.RefusalConnectionLimit`. The stream remembers the delay it owes before its next
attempt, so calling `Run` again on the same stream waits it out (the refusal schedule,
the server's `retryAfterMs`, a `Retry-After`, or the dropped-connection backoff): a loop
around `Run` cannot connect faster than the stream would on its own. Network errors
never contain your API key.

**Resume after a reconnect.** A reconnect normally starts from nothing: what was sent
while the stream was away is gone, and you load your state again. A stream made with
`owls.WithResume()` hands the server its last position on every reconnect, and the server
sends the frames it missed, as ordinary events, before live delivery goes on:

```go
s := c.Stream(owls.WithResume(), owls.WithSubscription(owls.Subscription{
	Sports: []string{"nba"},
	Scores: []string{"nba"},
	V2:     map[string]map[string]any{"fanduel": {"nba": "*"}},
}))
s.OnResume(func(r *owls.ResumeResult, err error) {
	if err != nil || r.Status == nil {
		return
	}
	switch *r.Status {
	case owls.ResumeStatusResumed:
		// Every stream continued: the frames you missed arrived before this event.
	case owls.ResumeStatusPartial:
		for _, item := range r.Reload { // load only these again over REST
			if item.Stream != nil && item.Reason != nil {
				log.Printf("reload %s: %s", *item.Stream, *item.Reason)
			}
		}
	default:
		// ResumeStatusFresh (no position was handed in: a first connect, or a
		// reconnect made before one arrived), ResumeStatusReload or
		// ResumeStatusUnavailable: load your state as on any connect.
		log.Printf("load everything: %s", *r.Status)
	}
})
```

- **What is continued:** `pinnacle-realtime`, `scores-update`, `plays-update` and most v2
  events, for up to 60 seconds; the busiest v2 books (FanDuel among them) for a shorter
  time. A stream whose missed frames no longer fit is listed in `Reload` with the reason.
- **Never continued:** `ps3838-realtime`, Kalshi, Polymarket, Hard Rock and the DraftKings
  live and board rooms. A `partial` or `reload` answer lists them in `Reload`.
- **Outside resume:** `odds-update`, the props events and `esports-update` send a snapshot
  when you subscribe on a new connection already. `prophetx-update`, `1xbet-update` and the esports realtime
  events are never sent again: after any reconnect, load those as on any connect.
- **Resume continues a subscription the stream sent.** Give it one with
  `owls.WithSubscription`, or call `Subscribe` right after it connects (the stream sends it
  again on every reconnect). A stream left on the server's default subscription can be told
  to load everything again (`reload`, reason `no-subscription`).
- **Replay is at least once, and in order within a stream.** Frames you received shortly
  before the drop can arrive again (usually the last second or two, at times more), and a
  frame that arrives before the `resume` event of
  its connection can be up to `WindowMs` old. `s.Resuming()` is true while your handlers
  are being given the frames of a connection that handed a position back, until its
  `resume` event has reached them: act on prices after it.
- **The stream keeps the position for you,** for as long as the context you gave `Run`
  lives. A `Run` that returned by itself (a server disconnect, a refusal) had given your
  handlers everything first, so the next `Run` hands the position back: keep your state,
  or use a new `Stream` to start over. Ending the context drops the events still queued
  and forgets the position, so the next `Run` is answered `fresh`. `s.ResumeCursor()` is
  there for logging.
- While resume is switched off on our side the answer is `unavailable`, and everything
  else works as without it.

**Connection limits.** The API allows a small number of WebSocket connection attempts
per IP address per minute (every connect, reconnect and refused attempt counts) and
blocks the whole address, REST included, for 10 minutes when they are exceeded. Every
process behind one IP address shares that budget. Run one stream per API key, keep it
running, and do not restart it in a tight loop.

## Method names

| TypeScript | Go | Endpoint |
|---|---|---|
| `listEvents` | `ListEvents(ctx, sport, league)` | `GET /api/v1/{sport}/events` |
| `getOdds` | `GetOdds(ctx, sport, *OddsParams)` | `GET /api/v1/{sport}/odds` |
| `getMoneyline` | `GetMoneyline(ctx, sport, *OddsParams)` | `GET /api/v1/{sport}/moneyline` |
| `getSpreads` | `GetSpreads(ctx, sport, *OddsParams)` | `GET /api/v1/{sport}/spreads` |
| `getTotals` | `GetTotals(ctx, sport, *OddsParams)` | `GET /api/v1/{sport}/totals` |
| `getRealtime` | `GetRealtime(ctx, sport, league)` | `GET /api/v1/{sport}/realtime` |
| `getEsportsRealtime` | `GetEsportsRealtime(ctx, game, league)` | `GET /api/v1/{cs2,lol,valorant,dota2}/realtime` |
| `getPS3838Realtime` | `GetPS3838Realtime(ctx, sport, league)` | `GET /api/v1/{sport}/ps3838-realtime` |
| `getEV` | `GetEV(ctx, sport, *EVParams)` | `GET /api/v1/{sport}/ev` |
| `getEVLines` | `GetEVLines(ctx, sport, *EVLinesParams)` | `GET /api/v1/{sport}/ev?market=spreads,totals` |
| `getFair` | `GetFair(ctx, sport)` | `GET /api/v1/{sport}/fair` |
| `getOneXBetSoccer` | `GetOneXBetSoccer(ctx)` | `GET /api/v1/1xbet/soccer` |
| `getProphetxOdds` | `GetProphetxOdds(ctx, ProphetXOddsParams)` | `GET /api/v1/prophetx/odds` |
| `getSchedule` | `GetSchedule(ctx, sport)` | `GET /api/v1/{sport}/schedule` |
| `getDaySchedule` | `GetDaySchedule(ctx, DayScheduleParams)` | `GET /api/v1/schedule` |
| `getResults` | `GetResults(ctx, sport)` | `GET /api/v1/{sport}/results` |
| `getSplits` | `GetSplits(ctx, sport)` | `GET /api/v1/{sport}/splits` |
| `getScores` | `GetScores(ctx, sport)` | `GET /api/v1/scores/live` (sport `""`), `GET /api/v1/{sport}/scores/live` |
| `getPlays` | `GetPlays(ctx, sport, eventID, *PlaysParams)` | `GET /api/v1/{sport}/plays` |
| `getInjuries` | `GetInjuries(ctx, sport, *InjuriesParams)` | `GET /api/v1/{sport}/injuries` |
| `normalize` | `Normalize(ctx, name, sport)` | `GET /api/v1/normalize` |
| `normalizeBatch` | `NormalizeBatch(ctx, names, sport)` | `GET /api/v1/normalize/batch` |
| `getProps` | `GetProps(ctx, sport, *PropsParams)` | `GET /api/v1/{sport}/props` |
| `getBookProps` | `GetBookProps(ctx, sport, book, *PropsParams)` | `GET /api/v1/{sport}/props/{book}` |
| `getPropsEV` | `GetPropsEV(ctx, sport, *PropsEVParams)` | `GET /api/v1/{sport}/props/ev` |
| `getPropsHistory` | `GetPropsHistory(ctx, sport, PropsHistoryParams)` | `GET /api/v1/{sport}/props/history` |
| `getPropResults` | `GetPropResults(ctx, sport, PropResultsParams)` | `GET /api/v1/{sport}/props/results` |
| `getPropTrends` | `GetPropTrends(ctx, sport, PropTrendsParams)` | `GET /api/v1/{sport}/props/trends` |
| `getPropsStats` | `GetPropsStats(ctx)` | `GET /api/v1/props/stats` |
| `getBookPropsStats` | `GetBookPropsStats(ctx, book)` | `GET /api/v1/props/{book}/stats` |
| `getStats` | `GetStats(ctx, sport, date)` | `GET /api/v1/{sport}/stats` |
| `getMatchStats` | `GetMatchStats(ctx, sport, eventID)` | `GET /api/v1/{sport}/stats/match` |
| `getH2H` | `GetH2H(ctx, sport, eventID)` | `GET /api/v1/{sport}/stats/h2h` |
| `getPlayerAverages` | `GetPlayerAverages(ctx, sport, PlayerAveragesParams)` | `GET /api/v1/{sport}/stats/averages` |
| (none) | `GetLivePlayerStats(ctx, sport, eventID)` | `GET /api/v1/{sport}/stats/players` |
| `getOddsHistory` | `GetOddsHistory(ctx, OddsHistoryParams)` | `GET /api/odds/history` |
| `getMoneylineHistory` | `GetMoneylineHistory(ctx, LineHistoryParams)` | `GET /api/odds/history`, market `h2h` |
| `getSpreadHistory` | `GetSpreadHistory(ctx, LineHistoryParams)` | `GET /api/odds/history`, market `spreads` |
| `getTotalsHistory` | `GetTotalsHistory(ctx, LineHistoryParams)` | `GET /api/odds/history`, market `totals` |
| `getHistoryCoverage` | `GetHistoryCoverage(ctx)` | `GET /api/v1/history/coverage` |
| `getHistoryGames` | `GetHistoryGames(ctx, *HistoryGamesParams)` | `GET /api/v1/history/games` |
| `getHistoryOdds` | `GetHistoryOdds(ctx, HistoryOddsParams)` | `GET /api/v1/history/odds` |
| `getHistoryProps` | `GetHistoryProps(ctx, HistoryPropsParams)` | `GET /api/v1/history/props` |
| `iterHistoryOdds` | `IterHistoryOdds(ctx, HistoryOddsParams, *PageOptions)` | `GET /api/v1/history/odds`, paged |
| `iterHistoryProps` | `IterHistoryProps(ctx, HistoryPropsParams, *PageOptions)` | `GET /api/v1/history/props`, paged |
| `getHistoryStats` | `GetHistoryStats(ctx, *HistoryStatsParams)` | `GET /api/v1/history/stats` |
| `getHistoryTennisStats` | `GetHistoryTennisStats(ctx, eventID)` | `GET /api/v1/history/tennis-stats` |
| `getGameStatsDetail` | `GetGameStatsDetail(ctx, eventID)` | `GET /api/v1/history/game-stats-detail` |
| `getClosingOdds` | `GetClosingOdds(ctx, *ClosingOddsParams)` | `GET /api/v1/history/closing-odds` |
| `getHistoricalPlayerProps` | `GetHistoricalPlayerProps(ctx, *HistoricalPlayerPropsParams)` | `GET /api/v1/history/player-props` |
| `getPublicBetting` | `GetPublicBetting(ctx, *PublicBettingParams)` | `GET /api/v1/history/public-betting` |
| `getHistorySplits` | `GetHistorySplits(ctx, HistorySplitsParams)` | `GET /api/v1/history/splits` |
| `getCS2Matches` | `GetCS2Matches(ctx, *CS2MatchesParams)` | `GET /api/v1/history/cs2/matches` |
| `getCS2Match` | `GetCS2Match(ctx, matchID)` | `GET /api/v1/history/cs2/matches/{matchId}` |
| `getCS2Players` | `GetCS2Players(ctx, CS2PlayersParams)` | `GET /api/v1/history/cs2/players` |
| `getHardRockLeagues` | `GetHardRockLeagues(ctx, state, sport)` | `GET /api/v2/hardrock/{state}/{sport}/leagues` |
| `getHardRockEvents` | `GetHardRockEvents(ctx, state, sport, league)` | `GET /api/v2/hardrock/{state}/{sport}` |
| `getHardRockLadder` | `GetHardRockLadder(ctx)` | `GET /api/v2/hardrock/ladder` |
| `getStakeBets` | `GetStakeBets(ctx)` | `GET /api/v2/stake/bets` |
| `get<Book>V2` | `GetV2(ctx, book, sport, league)`, `GetV2Markets(ctx, book, sport, league, marketIds)` | `GET /api/v2/{book}/{sport}` |
| `get<Book>V2Leagues` | `GetV2Leagues(ctx, book, sport)` | `GET /api/v2/{book}/{sport}/leagues` |
| `getBooks` | `GetBooks(ctx, *BooksParams)` | `GET /api/v1/books` |
| `getPromos` | `GetPromos(ctx, *PromosParams)` | `GET /api/v1/promos` |
| `getPromoBooks` | `GetPromoBooks(ctx)` | `GET /api/v1/promos/books` |
| `sxbetBackPrices` | `SxBetBackPrices(row)`, `SxBetBackPrice(level)`, `SxBetProbability`, `SxBetUSDC` | SX Bet prices from `odds-*` entries |
| `smarketsBackPrice`, `smarketsLayPrice` | `SmarketsBackPrice(contract)`, `SmarketsLayPrice(contract)`, `SmarketsLevelPrice(level)`, `SmarketsProbability` | Smarkets prices from a contract's order book |
| `getSgpEvents` | `GetSgpEvents(ctx, sport, book)` | `GET /api/v1/{sport}/sgp/events` |
| `buildSgp` | `BuildSgp(ctx, sport, SgpBuildParams)` | `POST /api/v1/{sport}/sgp/build` |
| `compareSgp` | `CompareSgp(ctx, sport, SgpCompareParams)` | `POST /api/v1/{sport}/sgp/compare` |
| `compareSgpCombo` | `CompareSgpCombo(ctx, SgpComboCompareParams)` | `POST /api/v1/sgp/combo-compare` |
| `batchSgp` | `BatchSgp(ctx, sport, SgpBatchParams)` | `POST /api/v1/{sport}/sgp/batch` |
| `compareParlay` | `CompareParlay(ctx, ParlayCompareParams)` | `POST /api/v1/parlay/compare` |
| `getSgpHistory` | `GetSgpHistory(ctx, sport, SgpHistoryParams)` | `GET /api/v1/{sport}/sgp/history` |
| `createWebhook` | `CreateWebhook(ctx, CreateWebhookParams)` | `POST /api/v1/webhooks` |
| `listWebhooks` | `ListWebhooks(ctx)` | `GET /api/v1/webhooks` |
| `getWebhook` | `GetWebhook(ctx, id)` | `GET /api/v1/webhooks/{id}` |
| `updateWebhook` | `UpdateWebhook(ctx, id, UpdateWebhookParams)` | `PATCH /api/v1/webhooks/{id}` |
| `deleteWebhook` | `DeleteWebhook(ctx, id)` | `DELETE /api/v1/webhooks/{id}` |
| `testWebhook` | `TestWebhook(ctx, id)` | `POST /api/v1/webhooks/{id}/test` |
| `rotateWebhookSecret` | `RotateWebhookSecret(ctx, id, *RotateWebhookSecretParams)` | `POST /api/v1/webhooks/{id}/rotate-secret` |
| `listWebhookDeliveries` | `ListWebhookDeliveries(ctx, id, *WebhookDeliveriesParams)` | `GET /api/v1/webhooks/{id}/deliveries` |
| `verifyWebhookSignature` | `VerifyWebhookSignature(payload, header, secret)` | checks a delivery's `Owls-Signature` |

Four methods answer with one of several shapes and return a small result struct with
exactly one field set: `GetScores` (`All` or `Sport`), `GetBookProps` (`Props`, or
`BetMGM` for that book), `GetPropResults` (`Game`, or `Day` when you pass only a
date) and `GetPlays` (`Game`, or `Games` for an empty event id). The bet365 props were retired: `GetBookProps` for `bet365` returns an
`*owls.APIError` with status 410. Bet365 game lines are on `GetV2`.

`GetPropsHistory` serves each line as stored, a number or a decimal string such as
`"25.50"`, so `Line` (on each history point and on `OpeningLine`) is a `*json.RawMessage`.
Read it with `owls.LineFloat`:

```go
for _, p := range res.Data.History {
	if line, ok := owls.LineFloat(p.Line); ok {
		// line is a float64
	}
}
```

## Development

```
make conformance       # npm ci in conformance/: the WebSocket test server's socket.io
go test ./...          # unit tests, WebSocket conformance tests, drift checks
go test -race ./...
make test              # make conformance, then go test ./... with the WebSocket tests required
go generate ./...      # regenerate models_gen.go from spec/openapi.json
```

The WebSocket tests start `conformance/server.mjs`, a local server on the same
socket.io version (4.8.1, engine.io 6.6.4, ws 8.17.1) and transport settings as the
API, so they need Node.js. The server loads socket.io from `$OWLS_API_REPO/node_modules`
when that is set, else from `conformance/node_modules` (pinned by
`conformance/package-lock.json`; `make conformance` or `npm ci` in `conformance/`
installs it), else from a sibling `../nba-odds-app` checkout. Without node or socket.io
the WebSocket tests are skipped with a message, except under CI (`CI` set) or with
`OWLS_REQUIRE_WS_SERVER_TESTS=1`, where they fail.

The drift tests compare the SDK with the API manifest (`OWLS_API_MANIFEST`, else
`../nba-odds-app/docs/api-manifest.json`) and the vendored spec with its source
(`OWLS_OPENAPI_DIR`, else `../owls-insight-sdk-js/openapi`), and are skipped with a
message when those are missing.

The live tests call the production API and are off unless `OWLS_INSIGHT_LIVE=1` and
`OWLS_INSIGHT_API_KEY` are set. Run them at most once a minute.

## License

MIT
