# Changelog

All notable changes to this module are documented here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and the module uses
[semantic versioning](https://semver.org/).

## [0.22.0] - 2027-01-01

### Added

- **Seventeen Source API (v2) books.** Pass the key to `GetV2`, `GetV2Leagues` and `GetV2Markets`:
  - Sportsbooks: `fourwinds` (Four Winds), `desertdiamond` (Desert Diamond), `unibet`, `leovegas`, `paf`,
    `atg`, `svenskaspel` (Svenska Spel), `jacks` (JACKS.NL), `borgata`, `bwin`, `ladbrokes`, `coral`,
    `cloudbet` and `jazzsports` (Jazz Sports, before the start only).
  - Prediction markets: `gemini` and `robinhood` (contracts listed on Robinhood's own exchange only).
  - Betting exchange: `matchbook`.
- Their WebSocket events, `<book>-v2-update` (`V2EventName`), for fourwinds, desertdiamond, unibet, leovegas,
  paf, atg, svenskaspel, jacks, robinhood, matchbook, cloudbet and jazzsports. borgata, bwin, ladbrokes, coral
  and gemini are REST only.
- README, "Books that share a trading platform": which of them carry another book's prices.
- **The Monday line for football** (`HistoryOddsParams.MondayOpening`; NFL and college football): each book's line
  as it stood at 9:00 AM ET on the Monday of the game week. Rows carry `OpeningBasis` and the answer
  `Meta.MondayOpen`.

## [0.21.0] - 2026-12-30

### Added

- **Resume after a reconnect** (`owls.WithResume()`; off unless you ask for it). On every
  reconnect the stream hands the server its last position, and the server sends the frames you
  missed before live delivery goes on. `OnResume` is called once per connection with a
  `*ResumeResult`: `Status` is `ResumeStatusFresh`, `ResumeStatusResumed`, `ResumeStatusPartial`,
  `ResumeStatusReload` or `ResumeStatusUnavailable`. Only `ResumeStatusResumed` means you missed
  nothing. On `ResumeStatusPartial`, reload the streams listed in `Reload`; on the other three,
  load your state as on any connect. `s.Resuming()` is true from the reconnect until your
  handlers have the answer, and `s.ResumeCursor()` is the position. README, "Resume after a
  reconnect".
- From the spec: `Matched` and `TeamID` on `NormalizeResult` and `NormalizeResponse`. `Matched` is
  true when the name resolved to a team on our roster for that sport; when it is false, `Canonical`
  is your input, tidied, and should not be used as a join key. `TeamID` is the roster id of the
  matched team, nil when `Matched` is false.

## [0.20.0] - 2026-12-29

### Added

- **Novig same game parlays** (`Book: "novig"`; nfl, nba, nhl, ncaaf and ncaab, before the game).
  Novig charges a parlay fee on top of the stake: `Sgp` is the price after it (`FeeIncluded`) and
  `Sgp.BeforeFee` the price before it. `CompareSgp` and `BatchSgp` ask it only when named.
- **Changes-only props** for FanDuel and Caesars: `PropsFilter.ChangesOnly`, with
  `EventFanDuelPropsChanges`, `EventCaesarsPropsChanges` and `PropsChangesPayload`.
- **MyBookie live only**: `GetMyBookieV2Live`.
- **BetMGM v2 soccer** (whole games before kickoff, by league) and **bet365 v2 darts** (by league,
  with `V2Meta.MissingMarkets`), both through `GetV2`.

## [0.19.0] - 2026-12-25

### Added

- **Order books**: `GetKalshiV2OrderBook` and `GetPolymarketUsV2OrderBook` return every resting price of a Kalshi
  league or a Polymarket US event in pages, or of the exact markets you name. REST only.
- **betPARX, Courtside and OG** as v2 books. betPARX also pushes `betparx-v2-update`; Courtside
  and OG are REST only.
- **DraftKings boards on the WebSocket**: `Board` and `BoardProps` on the DraftKings
  subscription, and `Removed` on `V2Update` for an entry that left the board.
- **Same game parlays**: `betparx`, `thescore` and `fanatics` (asked by `CompareSgp`
  and `BatchSgp` only when named), and `SgpBuildParams.Fresh`.
- **College basketball** on FanDuel (REST only), theScore Bet, Underdog and Prop Builder.

## [0.18.0] - 2026-12-22

### Fixed

- `Decode`: a malformed `time.Time`, or on Go 1.26 and earlier a malformed `json.Number`, could fail
  the whole decode. It is now dropped and the rest decodes, on every Go version. On that second
  decode, values of your own types with an `UnmarshalJSON` or `UnmarshalText`, of `,string` fields and
  of embedded structs are kept when they are valid; some were dropped before.
- CS2 history `Adr`, `Kast` and `Rating` are `*string` (were `*float64`): the API sends decimal
  strings such as `"66.1"`, so they always came back nil. Code that reads them must parse the string.

### Added

- `Bet365V2BookSubscription` `Ncaab` and `Tennis` (bet365 and bet365 US) and
  `MyBookieV2BookSubscription` `Soccer` and `Tennis`: sports the API already served.
- `EventFanDuelV2Core` (`fanduel-v2-core`, payload `FanDuelV2CoreUpdate`): FanDuel NBA price
  changes within about a second.
- `PropsParams.IncludeWithdrawn` (on `GetBookProps`, draftkings only), and per-line prop fields (event link, first seen, line since,
  withdrawn).
- From the spec: `InPlay` and `CommenceTime` on `/history/props`, eight more tennis history
  statistics, `HasMore` on the CS2 history paginations.

### Changed

- README and doc comments corrected against the live API: DraftKings same game parlays are Hall of
  Fame only, and which v2 entries a default response leaves out. The vendored spec is regenerated
  from the TypeScript SDK 0.103.1.

## [0.17.0] - 2026-12-21

### Added

- `CompareSgp` first answers, served by the API since 2026-12-17: `SgpCompareParams.First`
  answers as soon as one book has priced the parlay instead of when every book has answered,
  and gives every book `DeadlineMs`, FanDuel included; a refusal, an unresolved leg, `busy`,
  `no-price`, `not-open-yet` or a timeout does not end the wait. `SgpCompareParams.Pending`
  (`"cancel"`, the server's default, or `"keep"`) says whether the books still pricing are
  stopped or finish within the deadline and feed the quote cache. `SgpCompareMeta` gains
  `First` (true when the answer went out early, false when a guard answered it as without
  first), `FirstReason` (`switched-off`, `another-pending`, `guard-unavailable`), `FirstBook`
  and `FirstMs` (the book and time of the price that ended the wait, nil when none priced) and
  `BooksPending`.
- Two `SgpCompareBookStatus` values: `not-open-yet` (the book lists the game but has not
  opened its same game parlay builder for it yet; `Result` is its 503 body; the build is given
  back) and `pending` (with `First`, the book was still being priced when the answer went out).
  `skipped` now also covers a book answered from a cached quote before it was asked.
- `V2Meta.MarketSources` (`map[string]Bet365V2MarketSource`: `Source`, `MarketID`,
  `CacheTimestamp`, `AgeSeconds`): `GetV2(ctx, "bet365", "nba", "")` also carries bet365 US's
  NBA player over/unders, which bet365's international site does not list, as `us-player-ou`
  and `us-points-ou` (bet365us `player-ou` and `points-ou`), named here by their key in `Data`.
  They ship only while fresh (captured within 750 s) and, unless `marketIds` names only them
  (`us-*`), only beside bet365's own entries; `Meta.Status` and `Meta.AgeSeconds` keep dating
  bet365's own entries. REST only. The spec types the v2 meta for every book and does not
  declare the field yet, so the Go overlay adds it, as it does MyBookie's `Hash` and
  `StreamID`.
- BetMGM v2 (book `betmgm`), REST only, through `GetV2`: BetMGM futures only, one
  `futures-<fixtureId>` entry per futures fixture, for nba, nfl, nhl, mlb, ncaab and ncaaf (one
  league each). Game lines and player props stay on `GetOdds` and `GetProps`.

### Changed

- `BuildSgp` docs: a 503 with `Code` `not-open-yet` (`RetryAfter` 900 s, from the server's
  header) means the book lists the game but has not opened its same game parlay builder for it
  yet (BetMGM opens it on or near game day); the build is given back. It was already an
  `*APIError` with that code; it is never retried.
- `GetV2Markets` and README: bet365 and bet365us read `marketIds` (since 2026-11-25) and leave
  their soccer Bet Builder (`betbuilder-*`) and futures (`futures-*`) entries out by default
  (their `defaultExcluded` is a bare count, which `Meta.DefaultExcluded` does not hold: it
  stays nil); earlier docs said they ignored it. The README's REST-only v2 books add betmgm and
  underdogpredict.
- The vendored spec is regenerated from the TypeScript SDK's 0.103.0 spec (commit bee4b3e,
  built from the manifest of API main f174fb8d0). Besides the above, these changes need no Go
  code: prophetx in the history endpoints' `book` values; bet365 dropped from the `/odds`,
  `/moneyline`, `/spreads` and `/totals` `books` values (bet365 is still accepted there but
  returns nothing: its board is on `GetV2`); ProphetX `sport` accepts our sport keys (nba, nfl,
  ...); and doc text on `/results` coverage, `/ps3838-realtime` returning no events after 90 s
  without data, BetMGM NHL on the bet builder BetMGM uses for NFL and NBA, FanDuel alternate
  spreads and totals on NFL and NBA SGPs, and the bet365 v2 events sending a market snapshot
  only when its content changes.

## [0.16.0] - 2026-12-13

### Added

- Five pick'em v2 books, live in the API: Sleeper (book `sleeper`), Splash (`splash`),
  ParlayPlay (`parlayplay`), PrizePicks (`prizepicks`) and Dabble (`dabble`), through `GetV2`,
  `GetV2Markets` and `GetV2Leagues`. They are daily-fantasy pick'em boards, not sportsbooks:
  there are no odds, and each book prices a More/Less pick its own way, passed through as
  published (Sleeper's `payout_multiplier` and ParlayPlay's `decimalPriceOver` /
  `decimalPriceUnder`, Splash's `over_probability` / `under_probability`, PrizePicks'
  `odds_type` standard, goblin or demon, Dabble's `price` per side as a decimal string). `Data`
  holds one entry per game, keyed `game-<id>` (PrizePicks also `league-<id>` for projections
  with no game). Every sport is one league except soccer, keyed by competition (each book its
  own keys, from `GetV2Leagues`); an empty league merges the competitions (`Meta.Merged`,
  `Leagues`). `Meta.Status` reads `stale` past 120 s (Sleeper, ParlayPlay), 150 s (Splash,
  Dabble) or 180 s (PrizePicks). As for most v2 books, the entries stay raw JSON in Go (the
  TypeScript SDK types them).
- Smarkets v2 (book `smarkets`), a UK betting exchange, soccer only: a curated set of major
  competitions keyed `epl`, `laliga`, `champions-league`, ... (an empty league merges them).
  One entry per game, `game-<eventId>` (`SmarketsGame`): its main markets (`SmarketsMarket`),
  each market's contracts (`SmarketsContract`, one per outcome) and each contract's order
  book, `Bids` and `Offers` of `SmarketsLevel` `{Price, Quantity}`: `Price` the implied
  probability x 10000 (3077 is 30.77%, decimal 3.25), `Quantity` the level's total pot if
  matched (backer's plus layer's stake) in 1/10000 GBP. Order books are re-read about every
  30 s for games in play, about every 90 s for games starting within 24 h, and about every 3
  minutes otherwise; `Meta.AgeSeconds` is the age of the oldest book on the board (`stale` past
  300 s). Smarkets delays quotes to readers without an account, so books can lag Smarkets' own
  site. A merged request is capped and reads `partial` (`Meta.Truncated`) when games were left
  out. The level's fields are `json.Number`, and a level never fails to decode
  (`SmarketsLevel.UnmarshalJSON`): a field is kept only when it is a bare JSON number, so a
  quoted `"3077"`, `true` or a missing value is left empty, and a level that is not an object
  decodes empty; the pickers skip such levels, so one bad level never fails the decode of the
  whole game. The levels keep their numbers when a type error elsewhere in a game sends
  `owls.Decode` down its lenient re-decode.
- Smarkets price helpers, on the rule the four SDKs share: `SmarketsBackPrice(contract)` (its
  best, lowest, offer) and `SmarketsLayPrice(contract)` (its best, highest, bid) consider only
  levels whose price is an integer from 1 to 9999 and whose quantity is a positive integer,
  picked by price, not position; every other level is skipped, never an error, so one bad
  level cannot break a loop over a board, and a side with no valid level is no price (nil:
  no offers means no back price, no bids, which is common, no lay price).
  `SmarketsLevelPrice(level)` and `SmarketsProbability(price)` convert one price and return an
  error unless it is an integer from 1 to 9999 (and, for a level, the quantity a non-negative
  integer). `SmarketsPrice` carries the raw `Price` and `Quantity`, `Probability`, `Decimal`,
  `American` (the magnitude rounded half up on the exact ratio, then the sign: 6800 is -213,
  5000 is -100; integer arithmetic) and the pot in GBP, `PotGBP`, split into `BackStakeGBP`
  (`Quantity x Price / 1e8`, the most a backer stakes) and `LayLiabilityGBP`
  (`Quantity x (10000 - Price) / 1e8`, the most a layer risks). Example: offer 3077 with
  quantity 5939082 backs at decimal 3.25, American +225, for up to 182.74555314 GBP.
- `sleeper-v2-update`, `parlayplay-v2-update`, `splash-v2-update`, `prizepicks-v2-update`,
  `dabble-v2-update` and `smarkets-v2-update` in `V2EventName` and the event layer. The pick'em
  events send the games that changed, each whole, in batches each second, with `RemovedIds`;
  `smarkets-v2-update` sends only games whose books changed, each game whole, plus
  `RemovedIds`. None sends anything on subscribe: load the board on every connect. Subscribe
  with, for example,
  `V2: map[string]map[string]any{"prizepicks": {"nba": "*"}, "smarkets": {"soccer": []string{"epl"}}}`.
- `GetLivePlayerStats(ctx, sport, eventID)` (`GET /api/v1/{sport}/stats/players`, nba and
  nhl, Rookie and above): the live box score of one game in play or ended within 6 hours, by
  the id `GetScores` gives it, or with an empty event id the games that have one. The
  TypeScript SDK has the response type only.
- Same game parlays: `State` on `SgpBuildParams`, `SgpCompareParams` and `SgpBatchParams`
  (two letters, default `nj`; DraftKings prices per state), echoed as `Meta.State`; a
  `fight` leg for MMA (UFC and PFL, FanDuel) with the new `SgpLeg.Market` (`moneyline`,
  `total_rounds` with `Point`, `method`, `go_distance`, `round`); `Notices` (`SgpNotice`,
  code `SGP_BOOK_TIER_CHANGE`) on successful build, events, compare and batch responses; the
  `tier-required` compare status. A 403 `SGP_BOOK_TIER_REQUIRED` (the book needs a higher
  plan: FanDuel and bet365 are Hall of Fame only, DraftKings from 2026-12-16 08:00 UTC;
  `Details` lists `availableBooks`) keeps its code, as do the 400s `SGP_STATE_INVALID` and
  `SGP_STATE_UNSUPPORTED`. On `BuildSgp` those 400s come only from a book that prices by state
  (DraftKings); every other book ignores `State`, malformed or not. `CompareSgp` and `BatchSgp`
  refuse a malformed state for the whole request. (0.15.0 read a 403 `SGP_BOOK_TIER_REQUIRED`
  as `FORBIDDEN`.)
- Generated models: `SleeperV2BookSubscription`, `SplashV2BookSubscription`,
  `ParlayPlayV2BookSubscription`, `PrizePicksV2BookSubscription`, `DabbleV2BookSubscription`,
  `SmarketsV2BookSubscription` and their `V2Subscription` fields, `LivePlayerStatsResponse`,
  `LivePlayerStatsPlayer`, `LivePlayerStatsGame`, `SgpNotice`, `SgpState`, `SgpFightMarket`,
  `SgpHistoryLeg.Market`.

### Changed

- `GetSgpEvents` docs: the server's default book is now DraftKings (it was FanDuel), so from
  2026-12-16 08:00 UTC a call without a book below Hall of Fame is a 403
  `SGP_BOOK_TIER_REQUIRED`: name a book from `availableBooks`. The SGP docs list caesars and
  bet365 and each book's jurisdiction.
- The vendored spec is regenerated from the TypeScript SDK's 0.102.0 spec (commit cecb2db,
  built from the manifest of API main dc0f7aeb0, generated from 9518103a8). Prop categories are plain strings here, so the
  new `last_touchdown_scorer` and `shots` need no change.

### Fixed

- `owls.Decode`'s lenient re-decode (taken when a value somewhere does not fit its field) now
  keeps a `json.Number` field holding a number, as the first decode does (0.15.0 dropped a bare
  number and kept only a quoted one), and keeps a value whole for a type whose own
  `UnmarshalJSON` accepts it, so a valid `time.Time` is no longer dropped beside an unrelated
  mistyped field. A value such a type refuses (a `time.Time` given `"garbage"` or `5`, an
  alias-pattern type with a mistyped inner field) is still dropped or walked field by field,
  as before.

## [0.15.0] - 2026-12-01

### Added

- SX Bet v2 (book `sxbet`), a peer-to-peer sports exchange whose binary markets are priced as
  implied probabilities, through `GetV2`, `GetV2Markets` and `GetV2Leagues`. nfl, ncaaf, nba
  and ncaab are one league each; soccer is keyed per SX league (`english-premier-league-29`)
  and the league is required (a 400 without it). `Data` holds two entries per SX event, keyed
  by SX's event id lower-cased: the catalog (`SxBetEvent`, with `SxBetFixture` and
  `SxBetMarket`) and `odds-<eventId>` (`SxBetOdds`: `BestOdds[marketHash]` is SX's best
  level per side, `SxBetBestOdds` and `SxBetLevel`, in the resting MAKER's frame). Stale after
  180 s.
  The Go names drop the TypeScript SDK's `V2` (`SxBetV2Event` there) on purpose: they are
  written by hand, and generated models may later take the `SxBetV2` names.
  `IsSxBetOddsKey(key)` tells a price entry's key from a catalog entry's.
- SX Bet price helpers: `SxBetBackPrices(row)` (the price to BACK each outcome, outcome one
  from the makers resting on outcome two and the reverse), `SxBetBackPrice(level)`,
  `SxBetProbability` and `SxBetUSDC`. `SxBetPrice` carries `Probability`, `Decimal`, `American`
  (rounded half up on the exact ratio, with `math/big`) and the most you can stake against the
  level, `MaxStake` (USDC base units) and `MaxStakeUSDC`. A malformed string is an error (a
  malformed `Size` too, even beside an out-of-range probability, where the TypeScript helper
  returns null); no level, or a probability not strictly between 0 and 1e20, is no price
  (nil).
- `sxbet-v2-update` in `V2EventName` and the event layer: changed catalog and `odds-*`
  entries, each whole, in batches each second, with `RemovedIds`. Subscribe with
  `V2: map[string]map[string]any{"sxbet": {"nfl": "*", "soccer": []string{"english-premier-league-29"}}}`.
- `GetBooks` (`GET /api/v1/books`, `BooksParams`): every venue the API serves with the US
  states it is available in, filtered by `State` and `Kind`. All paying plans.
- `GetPromos` (`GET /api/v1/promos`, `PromosParams`) and `GetPromoBooks`
  (`GET /api/v1/promos/books`): the current promotions and odds boosts of the books the feed
  carries (DraftKings promotions, Bally Bet odds boosts), as published. All paying plans.
- `CompareParlay` (`POST /api/v1/parlay/compare`, MVP and Hall of Fame): a standard parlay of
  2 to 12 legs from different games, priced on every book from our own `/odds` and `/props`
  boards. `ParlayCompareParams` and `ParlayLeg` are hand-written (excluded from generation);
  the response types are generated. Refusals are `*APIError` values with a `PARLAY_*` code
  and the body in `Details`. Never retried.
- `EventMyBookieMarketsV2Update` (`mybookie-markets-v2-update`) and `MyBookieV2MarketsUpdate` /
  `MyBookieV2ChangedGame`: opt in with `"changedMarketsOnly": true` on the mybookie v2
  subscription to receive each changed game with only its changed markets instead of
  `mybookie-v2-update`. `V2Meta.StreamID` and `V2Meta.Hash` (MyBookie's board sends them;
  the Go overlay adds them until the TypeScript SDK's spec declares them) let you follow the
  documented sync. The vendored `spec/ws.json` names `V2Update` as this event's payload until
  the TypeScript SDK's spec is corrected: decode it into `MyBookieV2MarketsUpdate`.
- Generated models: `BooksResponse`, `BookCatalogEntry`, `PromosResponse`, `Promo`,
  `PromoBoost`, `PromoBooksResponse`, `ParlayCompareResponse` and its parts,
  `SxBetV2BookSubscription`, `MyBookieV2BookSubscription.ChangedMarketsOnly`, and the ProphetX
  freshness types (see Changed).

### Changed

- **Breaking:** `ProphetXOddsMeta.Freshness` is now a `*ProphetXFreshness` (it was an
  anonymous `*struct{AgeSeconds; Stale}`). Code that reads `Freshness.AgeSeconds` and
  `Freshness.Stale` still compiles; code that builds the old struct (mocks, tests) does not.
  Its meaning changed in the API on 2026-11-18: `AgeSeconds` is now how old the prices are
  (since the oldest returned price was read when the feed is `partial` or `rest`), and the
  stored snapshot's age moved to `SnapshotAgeSeconds`; `Source`, `RefreshedBy`,
  `LastLiveEventAt` and `RefreshCycleSeconds` are new. Markets carry `Owls`
  (`ProphetXOwlsStamp`) and `prophetx-update` carries `Feed` (`ProphetXFeedBlock`).
- The vendored spec is regenerated from the TypeScript SDK's 0.101.0 spec at 6718b75 (which
  carries 0.99.0 and 0.100.0). It also documents the spread and total fair's `anchor`, `realtime` or
  `odds`. Prop categories are plain strings here, so the new `first_basket_scorer`,
  `first_rush_yards` and `first_reception_yards` need no change.

## [0.14.0] - 2026-11-17

### Added

- OnyxOdds v2 (book `onyxodds`), a sweepstakes social sportsbook, through `GetV2`,
  `GetV2Markets` and `GetV2Leagues`. `<ojId>` entries are its games; `full-<ojId>` entries are
  each game's whole catalog, left out by default: ask with marketIds `full-*` (every game) or
  `full-<ojId>` (one), as in `GetV2Markets(ctx, "onyxodds", "nba", "", "full-*")`. Twenty
  sports: nba, ncaab, wnba, nfl, ncaaf, cfl, nhl and mlb are one league each, the other twelve
  are keyed by league.
- `onyxodds-v2-update` in `V2EventName` and the event layer. Unlike the other v2 events it
  carries DELTAS: each `Markets` entry is `kind: "delta"` with `data.frames`, OnyxOdds' own
  socket frames for that game (`odds_update`, `lock_update`, `game_status`, `game_hidden`),
  unchanged, in batches each second, applied by the REST selections' `semanticId`.
  `data.gap: true` means frames may have been missed. After our feed reconnects or restarts
  every subscribed game carries it at once, so never re-read gapped games one by one: reload
  the message's league once (`GetV2(ctx, "onyxodds", sport, league)`, plus marketIds `full-*`
  if you keep full catalogs) after its entries have refreshed, which takes at most 90 seconds
  (`Meta.MarketAges` shows it). Keep the frames received since the gap message and apply them
  again, in order, on the reloaded board: a plain reload rolls back the moves made after each
  entry's last read, and frames carry absolute values, so replaying them is safe. The README
  shows the decode, the reload and the replay.
- Rebet v2 (book `rebet`, live in the API since 2026-11-13) and bet365 US (book `bet365us`,
  the US state book, same shapes as bet365) join the v2 event books: `rebet-v2-update` and
  `bet365us-v2-update`.
- `LineFloat(raw *json.RawMessage) (float64, bool)` reads a props history line, a JSON
  number or a decimal string such as `"25.50"` (see Breaking below).
- Generated models: `OnyxOddsV2BookSubscription`, `RebetV2BookSubscription`,
  `V2Subscription.Onyxodds`, `Rebet` and `Bet365Us`, and `Bet365V2BookSubscription.Ncaaf`.

### Changed

- **Breaking:** `PropsHistoryPoint.Line` and `PropsHistoryResponse.Data.OpeningLine.Line` are
  now `*json.RawMessage` (they were `*float64`). The API serves the line as stored, which can
  be a decimal string such as `"25.50"`, and the spec now types it as a number or a string;
  0.13.0 left such a line nil. Code that reads it as a `*float64` no longer compiles. Migrate
  with `line, ok := owls.LineFloat(p.Line)`, which takes both forms and reports `ok == false`
  for a missing or null line. The over and under prices there are documented as nil when none
  was stored (their type is unchanged).
- The vendored spec is regenerated from the final JS SDK 0.98.0 spec (with 0.97.0, never
  published to npm). It also lists `nba` for `GetInjuries`, Novig `tennis`, and Versus `futsal`,
  `rugby-union`, `rugby-league` and `snooker` (REST only: `versus-v2-update` does not carry
  them).

## [0.13.0] - 2026-11-10

### Added

- UFC bouts on `GetHistoryGames` (`Sport: "mma"`): `ArchivedGame` gains `Card`, `WeightClass`,
  `ScheduledRounds`, `Status` (`final`, `scheduled` or `canceled`), `Winner` (`away` or `home`),
  `FinishMethod`, `FinishRound` and `FinishTimeSeconds`, each set only when the archive knows it
  (no method of victory before June 2024). `Source` is `third_party_archive` on those games.
- `HistoryOddsResponse.Meta.AwayTeam` / `HomeTeam`: UFC fighters' names in the requested event
  id's order (the id's name keys are sorted, so they are not display names). Always on
  `third_party_archive` answers; on captured (`live`) answers when the UFC archive holds the bout.
- `OddsEvent.Score` (`Home`, `Away`): Pinnacle realtime's live score on in-play events (soccer,
  NBA, NCAAB, NFL, NCAAF, NHL, MLB), oriented to the event's teams; nil before kickoff and on
  other sources. Not a final result.
- `BovadaV2BookSubscription.Soccer`: Bovada soccer (`GetV2(ctx, "bovada", "soccer", "")`), one
  league holding every competition on Bovada's soccer coupon, game lines only.

### Changed

- The vendored spec is regenerated from the JS SDK 0.96.0 spec.

## [0.12.0] - 2026-11-09

### Added

- The UFC odds archive on `GetHistoryOdds` and `IterHistoryOdds`: an `mma:` event id with no
  captured history is answered from a third-party archive (2019 on). `Meta.Source` is
  `third_party_archive`, with `Meta.MatchedEventID` (the archived bout the id matched) and
  `Meta.ArchiveNote` (why an answer is empty, e.g. `Opening` on a bout with no opening price).
  `OddsSnapshot.Phase` (`open`, `close` or `current`) and `OddsSnapshot.BookRegion` are set
  only on those rows, and their `RecordedAt` is nil.
- `V2EventName` and the event layer know `bovada-v2-update`, `fanatics-v2-update`,
  `thescore-v2-update` and `fliff-v2-update`; subscribe with the book key (`bovada`,
  `fanatics`, `thescore`, `fliff`). `GetV2(ctx, "fliff", sport, league)` reads Fliff
  (nfl, ncaaf, cfl, nba, ncaab, nhl, mlb, soccer, tennis, mma, boxing).
- Generated models from JS 0.92.0-0.95.0: `FootballStats`, `HockeySkaterStats` and
  `HockeyGoalieStats` (NFL, NCAAF and NHL box scores in `GetHistoryStats`), and the
  `BovadaV2BookSubscription`, `FanaticsV2BookSubscription`, `TheScoreV2BookSubscription`
  and `FliffV2BookSubscription` shapes.

### Changed

- The vendored spec is regenerated from the JS SDK 0.95.0 spec. Bovada, Fanatics Sportsbook
  and theScore Bet are no longer listed as REST only in the README.

## [0.11.0] - 2026-11-03

### Added

- `PinnacleV2BookSubscription.Basketball`: Pinnacle v2 international basketball (EuroLeague,
  EuroCup, Champions League, ACB, Bundesliga, French Cup, Lega A, Polish Basket Liga, CBA,
  B.League, KBL, NBL; the NBA, NCAAB and WNBA keep their own keys). Multi-league: list the
  league keys with `GetV2Leagues(ctx, "pinnacle", "basketball")` (e.g. `europe-euroleague`),
  read one with `GetV2(ctx, "pinnacle", "basketball", "europe-euroleague")`, and subscribe
  for `pinnacle-v2-update` with `Basketball` set.

### Changed

- The vendored spec is regenerated from the JS SDK 0.91.0 spec and the current API manifest:
  `RecentGame.MatchID` is documented as absent on `/api/v1/history/game-stats-detail`,
  `pick6` is in the v2 book lists, the same game parlay descriptions name Caesars, and the
  `GetPlays` description names soccer's period start and end markers.

## [0.10.0] - 2026-10-28

### Added

- `CompareSgp(ctx, sport, SgpCompareParams)` (`POST /api/v1/{sport}/sgp/compare`, MVP and
  Hall of Fame): one same game parlay on every SGP book at once from OUR event id (as
  `GetOdds` gives it), each book's own answer side by side (`SgpCompareBook`, `Status`
  priced, refused, unresolved, busy, no-price, timeout, event-not-listed,
  ambiguous-event, unsupported, disabled or skipped), with `Best`, an optional `Fair`, and
  the cache label (`Cached`, `Result.Meta.CacheAgeMs`). Options `Books`, `DeadlineMs`
  (1000-15000), `FanDuel` (`"cold"` or `"skip"`), `Fair` and `Fresh`.
- `BatchSgp(ctx, sport, SgpBatchParams)` (`POST /api/v1/{sport}/sgp/batch`, MVP and Hall
  of Fame): several parlays per call, `Mode` `"book"` (one `Book`, at most 10 parlays) or
  `"compare"` (every book, at most 4). Results come back in request order with your
  `Ref`; `Status` is `done` or `not-started` (not priced, no fair block: send it again).
  Each attempt waits at least 45 s whatever a shorter `WithTimeout` says, since a batch
  can rightly take close to 40 s; a longer timeout, or none, is kept.
- `SgpBuildParams.Fair`: a priced 200 from `BuildSgp` carries `Fair` (`SgpFairBlock`), our
  estimate of the parlay's price from de-vigged leg probabilities and the book's own
  correlation, beside the book's `Sgp`, never in place of it. `Fair.Price` is nil with
  `Fair.Why` when the estimate cannot be made. On the Rookie plan `Fair` is a 403
  `SGP_TIER_REQUIRED`; below Rookie the builder itself is a 403 `FORBIDDEN`.
- `SgpLeg.Team` for `team_total` legs (one team's own full-game total) and `SgpLeg.Period`
  (`"P1"`, `"P2"` or `"P3"`) on NHL moneyline, spread and total legs. A period moneyline is
  the period's 3-way result, so its `Selection` is a team or `"Tie"`. Both price on Hard
  Rock NHL only. Every other book refuses them rather than pricing the full game:
  `BuildSgp` answers a 422 (`ReasonCode` `unresolved`), and `CompareSgp` and `BatchSgp`
  report that book with status `unsupported`.
- `GetSgpHistory(ctx, sport, SgpHistoryParams)` (`GET /api/v1/{sport}/sgp/history`, MVP and
  Hall of Fame): the same game parlay prices YOUR account was quoted for one game, newest
  first, from `BuildSgp`, `CompareSgp` and `BatchSgp`. Name the game by our `EventID`, or by
  `Book` and `BookEventID` (FanDuel's numeric id as its digits), never both; `LegsHash`
  narrows it to one parlay; `From` / `To` (ISO 8601) set the window, at most 7 days, default
  the last 24 hours; `Limit` 1 to 500, default 100. Each `SgpHistoryQuote` carries
  `QuotedAt` (the book's `Meta.PricedAt`), `Book`, `BookEventID`, `EventID` (ours, or nil),
  `LegsHash`, `Legs` (`SgpHistoryLeg`: the leg as sent, the book's `Description` and
  `SelectionIds`), `Sgp` and `Singles` (`SgpHistoryPrice`, a nil entry for a leg with no
  price), `Fair` (`SgpHistoryFair`, only on a quote from `BuildSgp` with `Fair` set whose
  estimate was made, else nil) and `Via`; `Meta` (`SgpHistoryMeta`) echoes the query as applied. Only priced
  answers are kept, never a cached quote, and only from the day recording was switched on.
  A GET, so `WithRetry` retries its 429s and 503s. A test checks that `SgpHistoryParams`
  sends exactly the query parameters the spec gives the path.
- `SgpBuildMeta.LegsHash` (16 hex characters) on every priced 200 of `BuildSgp`, and on
  each priced book's `Result.Meta` on `CompareSgp` and `BatchSgp`
  (`SgpCompareResultMeta.LegsHash`): the key the price history files the parlay under.
- `SGP_HISTORY_UNAVAILABLE` (503, `ErrServiceBusy`, `RetryAfter` 5 s: the history could not
  be read just then) arrives as the API sends it. A plan below MVP is a 403 `SGP_TIER_REQUIRED`, and
  a 503 `SGP_FEATURE_DISABLED` (`"feature": "history"`) means the history is not switched
  on yet.
- Soccer play-by-play: `GetPlays(ctx, "soccer", ...)` and `Subscription.Plays` with
  `soccer`, for every soccer game on the live board whatever its league. A soccer play is a
  match incident (goal, own goal, penalty, card, substitution): `Clock` is the match
  minute as shown (`"45+2"`) and `Detail` decodes with `Decode[SoccerPlayDetail]`
  (`SoccerPlayer`).

- `CompareSgpCombo(ctx, SgpComboCompareParams)` (`POST /api/v1/sgp/combo-compare`, not
  sport-scoped, MVP and Hall of Fame): a Kalshi combo priced as the same game parlay it is.
  Set `ComboTicker` (a Kalshi combo market, whose legs are read from Kalshi) or `Legs` (2 to
  12 `SgpComboLegInput`: `MarketTicker` and `Side` `"yes"` or `"no"`), never both, plus
  `CompareSgp`'s `Books`, `DeadlineMs`, `FanDuel`, `Fair` and `Fresh`; an empty `Venue` sends
  `"kalshi"`. `SgpComboCompareResponse` carries `Combo` (`SgpCombo`: `Ticker` and `Legs`,
  each an `SgpComboLeg` with Kalshi's `Title`, the `Translated` leg as an `SgpLeg`, or `Why`
  it has none), `VenuePrice` (`SgpComboVenuePrice`: the combo's own quote on Kalshi, for
  context), OUR `EventID`, and `Compare`, exactly the `CompareSgp` 200 body for those legs.
  A 422 whose body carries a code and an error is returned, not an error: `Success` false and `Code`
  `COMBO_NOT_A_COMBO`, `COMBO_LEGS_UNSUPPORTED` (`Combo.Legs[].Why`), `COMBO_MULTI_GAME`
  (`Games`, `SgpComboGame`), `COMBO_EVENT_NOT_FOUND` or a code added later (the API sends
  `COMBO_NOT_A_COMBO` without `success`; the SDK sets it to false); one that is not JSON,
  lacks a string code or error, or claims success is an `*APIError`. Errors keep their code:
  400 `COMBO_INVALID`, 404 `COMBO_NOT_FOUND`, 503 `COMBO_VENUE_UNAVAILABLE` (wait
  `RetryAfter`), and `CompareSgp`'s SGP codes. Never retried; each attempt waits at least
  45 s whatever a shorter `WithTimeout` says, since Kalshi is read before the books are
  priced.

### Changed

- A 404 keeps the API's code when it is `COMBO_NOT_FOUND` (`CompareSgpCombo`'s unknown
  combo); every other 404 is still `NOT_FOUND`, and every 404 still matches `ErrNotFound`.
- A 403 keeps the API's code when it is `SGP_TIER_REQUIRED` (a same game parlay
  comparison, batch or price history on a plan below MVP, or the fair price on the Rookie
  plan), as it already did for `DataKeyForbiddenCode`. Every other 403 is still
  `FORBIDDEN`, and every 403 still matches `ErrForbidden`. `SGP_FEATURE_DISABLED` (503, 60 s),
  `SGP_COMPARE_TOO_MANY_BOOKS` and `SGP_BATCH_TOO_LARGE` (429 without Retry-After: waiting
  never helps, ask for fewer books or parlays) arrive as the API sends them.
- `SgpCompareParams`, `SgpBatchParams`, `SgpBatchParlay`, `SgpComboCompareParams` and
  `SgpComboLegInput` are hand-written like
  `SgpBuildParams` (value fields), not generated, and a test checks that every SGP input
  sends exactly the properties the spec gives it.
- `spec/` is the TypeScript SDK's 0.89.0 spec (at its `compareSgpCombo` commit) and the
  models are regenerated from it: soccer in `PlaysSport` (`SoccerPlayDetail`,
  `SoccerPlayer`), the SGP fair price, compare and batch types (`SgpFairBlock`,
  `SgpFairLeg`, `SgpFairPrice`, `SgpCompareResponse`, `SgpCompareBook`,
  `SgpCompareBookResult`, `SgpCompareResultMeta`, `SgpCompareMeta`, `SgpBatchResponse`,
  `SgpBatchResult`, `SgpBatchMeta`), the price history types (`SgpHistoryResponse`,
  `SgpHistoryQuote`, `SgpHistoryLeg`, `SgpHistorySelectionIds`, `SgpHistoryPrice`,
  `SgpHistoryFair`, `SgpHistoryMeta`), the combo types (`SgpComboCompareResponse`,
  `SgpCombo`, `SgpComboLeg`, `SgpComboVenuePrice`, `SgpComboGame`), `SgpBuildResponse.Fair`,
  `LegsHash` on the build meta, `SgpPeriod`, and the play-by-play `FirstSeenAt`, `Withdrawn`
  and `Replaces`; the clock docs now say `ScoreClock.AsOf` is the instant the clock was true
  at the venue (the read less the feed's edge-cache age) and that the status period and
  detail follow the clock while it is present. The spec's docs now say a price-history quote's `Fair` comes only from
  `BuildSgp` with `Fair` set (`SgpHistoryFair`, `SgpHistoryQuote.Fair`).
- README: `CompareSgp`, `CompareSgpCombo`, `BatchSgp`, `GetSgpHistory`, the fair price, the NHL leg shapes
  and soccer play-by-play.

## [0.9.0] - 2026-10-26

### Added

- `GetFair(ctx, sport)`: the Owls fair line, `GET /api/v1/{sport}/fair` (MVP and Hall of
  Fame). Every upcoming game's fair moneyline, spread and total, each side as a
  probability and as American odds, anchored on Pinnacle (`FairResponse`, `FairEvent`,
  `FairPrice`, `FairLineSide`). A market is nil when it has no current fair. Spreads and
  totals are priced at Pinnacle's main number for nba, ncaab, nfl, ncaaf, nhl, mlb, wnba
  and soccer (`Meta.Markets`); other sports carry the moneyline only.
- `GetEVLines(ctx, sport, *EVLinesParams)`: positive EV on spreads and totals,
  `GET /api/v1/{sport}/ev?market=` with `spreads`, `totals` or both (the default when
  `Markets` is empty), plus `MinEV` and `Book`. The math of `GetEV`, scored at Pinnacle's
  main number against books that hang exactly that number; each opportunity has its own
  `Point` (`EVLinesResponse`, `EVLineEvent`, `EVLineOpportunity`). The route answers
  with the moneyline board unless every market it is sent is spreads or totals, so
  `Markets` is checked before any request, as the route reads it (split on commas,
  trimmed, lower-cased, empty entries dropped): any other value (`h2h`, `spread`,
  `moneyline`) is an error, and so is a `Markets` with no entry left or an answer that
  reports the moneyline market. The moneyline is `GetEV`, which is unchanged.
- `GetPropsEV(ctx, sport, *PropsEVParams)`: the fair line and positive-EV prices of
  player props, `GET /api/v1/{sport}/props/ev` (`MinEV`, `Book`, `Player`, `Category`,
  and `All`, sent as `all=true` only when set, to list every Pinnacle-priced prop with
  its fair line). `PropsEVResponse`, `PropsEVRow`, `PropsEVOpportunity`.
- Play-by-play for NBA, NHL, NFL and NCAAF: `GetPlays(ctx, sport, eventID, *PlaysParams)`
  returns `Plays` with exactly one field set: `Game` (`PlaysResponse`, every play of one
  game in play or ended within the last 6 hours, by the event id `GetScores` gives the
  game) or, with an empty event id, `Games` (`PlaysGamesResponse`, the games that have
  play-by-play). `PlaysParams.Since` takes the previous `LastSeq` as it is (nil sends
  nothing, 0 is sent) and returns the new plays plus every play amended in the last 2
  minutes; `Limit` the last n. Merge plays by `ID`. `Play.Detail` is the sport's own
  fields as raw JSON: `Decode[FootballPlayDetail]`, `Decode[HockeyPlayDetail]` or
  `Decode[BasketballPlayDetail]`. A game with no play-by-play is a 404. Without an event
  id, a `Since` or `Limit` is an error rather than a silent game list.
- `Subscription.Plays` and `EventPlaysUpdate`: opt in to `plays-update` with `true` or a
  list of sport keys and decode it with `Decode[PlaysUpdate]`: one message per sport
  within a few seconds of a new play, with the plays new or amended since the previous
  message. There is no full message: start from `GetPlays`. Same access as
  `scores-update`. The generated `ClientSubscription` (the `subscribed`
  acknowledgement) has `Plays`, the opt-in as the server kept it.
- `OddsParams.State` (`GetOdds`, `GetMoneyline`, `GetSpreads`, `GetTotals`) and
  `PropsParams.State` (`GetProps`, `GetBookProps` for `fanduel`): a two-letter FanDuel
  state code whose marketIds to serve on the FanDuel prices, since FanDuel issues a
  different marketId in every state while the selectionId is the same everywhere. An
  outcome with no id for the state has its marketId omitted, and the odds routes leave
  the FanDuel `deepLink` out. `OddsMeta.FanduelMarketIds` (`FanDuelStateOddsMeta`, with
  `Available`) and the props `Meta.FanduelMarketIds` / `Meta.MarketIds`
  (`FanDuelStateMarketIdsMeta`) report what was mapped. Default New Jersey; REST only.
- Fanatics Markets live order books: `EventFanaticsMarketsBooksV2Update`
  (`fanaticsmarkets-books-v2-update`, decodes into `V2Update`), opted in with
  `"books": true` next to the sports of the `fanaticsmarkets` v2 subscription, for
  example `{"fanaticsmarkets": {"nfl": "*", "books": true}}` (the generated
  `FanaticsMarketsV2BookSubscription` has `Books`). On REST the `books-*` entries are
  left out unless asked for: `GetV2Markets(ctx, "fanaticsmarkets", "nfl", "", "books-*")`.
- `V2BookResponse.Meta` (`V2Meta`) carries the `marketIds` filter fields of the v2 books
  that read it: `DefaultExcluded` (`MarketIds`, `Count`, `Include`: on a default request,
  the entries the book left out and the value that includes them), `MarketIds` (the
  echo of your filter) and `MarketsFilteredOut`. `MarketAges` (seconds since each
  returned entry was last confirmed, by entry id) is sent only by the books that opt in:
  DraftKings, Fanatics Markets and Polymarket US.
- Polymarket US, book `polymarketus` (the CFTC-regulated US exchange, not global
  Polymarket), through `GetV2`, `GetV2Markets` and `GetV2Leagues`; `league` is required
  for every sport. REST only. An event's full market catalog is `full-<eventSlug>`, left
  out unless asked for: `GetV2Markets(ctx, "polymarketus", "nfl", "nfl", "full-*")`.
- `DataKeyForbiddenCode`: the `Code` of the 403 that refuses a data-only key (Sign in with
  Owls) on the webhook API or the betslip parse. Every other 403 stays `FORBIDDEN`; both
  match `ErrForbidden`.
- From the spec: `ScoreStatus.Clock` (`ScoreClock`: `SecondsRemaining`, `Running`,
  `Intermission`, `Period`, `AsOf`) on NBA, NHL, NFL and NCAAF games in play, on
  `GetScores` and `scores-update`; `RecordedAtUtc` on history odds and props snapshots
  (most rows stored before 2026-09-16 hold US Eastern wall time in `RecordedAt`);
  `TimestampUtc` on the odds and props line history, read when the API sends it: API
  v2.504.0 does not, and the API release after it does, so until then it stays nil;
  `PropsSnapshot.QualityFlags` and
  `AmericanPrice`, and `HistoryPropsResponse.Data.DataQuality`
  (`HistoryPropsDataQuality`) when a row on the page is flagged; `PlayerProp.ComboType`,
  `ComboStat`, `Players` and `RawMarketName` on multi-player props;
  `SgpResolvedLeg.BookSelection` (`SgpBookSelection`); the Stake bet feed leg's
  `Fixture.Slug` and `Fixture.Tournament`. Fields the API already sent: on `OddsMeta`,
  `ExcludeExchanges` (the echo of `OddsParams.ExcludeExchanges`), `ExchangeBooks` (the
  exchanges the board can carry) and `AvailableLeagues` (every league key on the board);
  the props `Meta.RetiredBooks` (a book named in `Books` whose props moved, with where
  they are served now); and `OddsHistoryResponse.Data.DataQuality` on the odds line
  history (`AllPricesSuppressed` when every snapshot of the market was withheld).

### Changed

- `spec/` is the TypeScript SDK's 0.87.0 spec and the models are regenerated from it.
- `StakeBetLeg.Fixture` is now the named type `StakeBetLegFixture`. In 0.8.0 it was an
  anonymous struct with `ID`, `Name` and `StartTime`: code that spelled out that
  anonymous struct type, for example a test fake building a `StakeBetLeg`, no longer
  compiles (build the fixture with `&owls.StakeBetLegFixture{...}`). Reading its fields
  is unaffected.
- A 403 that refuses a data-only key now has `Code` `data_key_forbidden`
  (`DataKeyForbiddenCode`) instead of `FORBIDDEN`. Code that compares `Code` with
  `FORBIDDEN` sees the new value for those keys; `errors.Is(err, owls.ErrForbidden)`
  still matches every 403.
- The same game parlay docs name the six books the API prices: fanduel, draftkings,
  hardrock, betrivers, ballybet and betmgm. `SgpBuildParams.EventID` is a string for every
  book: FanDuel's id is a number in `GetSgpEvents`, every other book's a string (BetMGM
  NFL: `6:43680`).
- `OddsParams.ExcludeExchanges` (already sent as `exclude_exchanges=true`) documents the
  400 when it removes every book named in `Books`.
- README: the fair line, EV on spreads, totals and props, play-by-play, FanDuel state
  marketIds, Polymarket US and the Fanatics Markets order books.

## [0.8.0] - 2026-10-15

### Added

- Prop Builder on the v2 endpoints, book `propbuilder`, through the methods every v2 book
  uses: `GetV2(ctx, "propbuilder", sport, "")`, `GetV2Markets` and `GetV2Leagues`, for
  `nfl`, `ncaaf`, `nba`, `wnba`, `nhl` and `mlb` (each one league). It is a pregame
  player-props board (Over/Under lines, "N+" ladders, Player Doubles, player vs player)
  with game markets. Several sportsbooks embed this board, and its prices were identical
  on every site we compared. Odds are decimal. `Data` is keyed by entry id, family first,
  so `GetV2Markets(ctx, "propbuilder", "nfl", "", "ou-*,ss-*")` returns every Over/Under
  and N+ board of the sport. The game markets are sold as parlay legs only, and a leg's
  price is not a parlay price.
- `propbuilder-v2-update` (`V2EventName("propbuilder")`), opted in with the `Subscription.V2`
  book `propbuilder`, for example `{"propbuilder": {"nfl": "*"}}`: the entries that
  changed, each one whole, and `RemovedIds`. It decodes into `V2Update`, and the generated
  `V2Subscription` has a `Propbuilder` field.
- `Subscription.Realtime` (`RealtimeFeeds`, an alias of the generated
  `RealtimeFeedsSubscription` that the `subscribed` acknowledgement carries):
  `&RealtimeFeeds{PS3838: Ptr(false)}` stops
  `ps3838-realtime` for the connection and keeps `pinnacle-realtime`. Nil, the default,
  gets both. Only a literal false is honoured. `UpdateSubscription` replaces the whole
  object (`&RealtimeFeeds{}` there turns `ps3838-realtime` back on), and the stream sends
  it again on every reconnect with the rest of the stored subscription.
- `Subscription.Scores` and `EventScoresUpdate`: opt in to `scores-update` with `true` or
  a list of sport keys, and decode it with `Decode[ScoresUpdate]`. The model came with
  0.7.0; the subscription field did not.
- `RealtimeOddsPayload.Feed` and `PinnacleRealtimeSyncPayload.Feed` (`RealtimeFrameFeed`:
  `UpstreamAgeSeconds`, `Resubscribing`, `Stalled`) on every `pinnacle-realtime` and
  `pinnacle-realtime-sync` frame, and `RealtimeFeedState.Stalled` on `GetRealtime`:
  true when the sport has a game in play and Pinnacle has been silent for longer than its
  normal quiet spells, so prices can be out of date while frames keep arriving. It does
  not change `freshness.stale`.

### Changed

- `spec/` is the TypeScript SDK's 0.78.0 spec and the models are regenerated from it. The
  spec's props `category` values list all 85 categories `/api/v1/{sport}/props` serves
  (football periods, kickers, `longest_completion`, `assisted_tackles`, ...); `category`
  is a plain string in Go, so nothing changes in the Go types. `ArchivedGame.OddsSnapshots` and
  `PropsSnapshots` are documented as null when not counted (they were already pointers),
  and the generated `ClientSubscription`, the `subscribed` acknowledgement, has `Realtime`.
- README: Prop Builder, `GetV2Markets`, the realtime opt-out, the scores opt-in and the
  frame feed state.

## [0.7.0] - 2026-10-13

### Added

- `GetV2Markets(ctx, book, sport, league, marketIds)`: `GetV2` with the `marketIds`
  filter, comma-separated market ids and prefixes ending in `*`. DraftKings stores
  its US-sport player props (nba, nfl, nhl, mlb, ncaab, ncaaf) one entry per
  subcategory, `props-<subcategoryId>`, and leaves them out unless asked for:
  `GetV2Markets(ctx, "draftkings", "nfl", "", "props-*")`.
- The spec is the JS SDK's 0.75.0: the `scores-update` WebSocket event, `AlternateLine.last_seen`,
  `Market.suspended` on pulled Pinnacle main markets, the v2 `meta.marketIds`,
  `marketsFilteredOut`, `defaultExcluded` and `marketAges`, and the leagues
  `marketCountExcludedByDefault`.

### Changed

- Closing odds: `total.line` can be null when a live-derived total is withheld, and a
  withheld spread arrives with every field null. Both were already pointers.

## [0.6.0] - 2026-10-07

### Added

- UFC/MMA on the FanDuel, DraftKings, Kalshi, Polymarket and Bovada v2 endpoints.
  `GetV2`, `GetV2Leagues` and `Subscription.V2` take the book and sport as strings, so
  no method changed: `GetV2(ctx, "fanduel", "mma", "ufc")`, the same for `draftkings`
  and `polymarket`; `GetV2(ctx, "kalshi", "mma", key)` with a lowercase series ticker
  (the UFC's, such as `kxufcfight`, and other promotions', such as `kxmmafight`); and
  `GetV2(ctx, "bovada", "mma", "")`, one league with every card.
  `GetV2Leagues(ctx, book, "mma")` lists the leagues.
- `fanduel-v2-update` and `draftkings-v2-update` carry MMA, for example
  `Subscription{V2: map[string]map[string]any{"fanduel": {"mma": []string{"ufc"}}}}`.
  `kalshi-v2-update` and `polymarket-v2-update` do not, so `mma` is REST only on
  Kalshi and Polymarket.
- The generated v2 subscription models follow the API description:
  `FanDuelV2BookSubscription` and `DraftKingsV2BookSubscription` have an `Mma` field,
  and `DraftKingsV2BookSubscription` also has `Mlb`, `Nba`, `Ncaab`, `Ncaaf`, `Nfl` and
  `Nhl`, as the API accepts them (pass `"*"`). For those six sports
  `draftkings-v2-update` pushes only the live slice (market id `live`), unless it is
  too large to send; their main catalog is REST only.

### Changed

- `spec/` is the TypeScript SDK's current spec (0.74.0) and the models are regenerated
  from it. Besides the subscription fields above, only doc comments changed: the two
  subscription types (and `V2Subscription.Draftkings` and `V2Subscription.Fanduel`).
  The spec also brings the API description's other updates: the webhook management
  paths (so the spec test now checks the webhook methods' return types against them),
  the scores, stats and splits descriptions, and on the WebSocket side the
  `draftkings-v2-update` and `ps3838-realtime` descriptions, the access lines of the
  props events, the esports realtime events and the Pinnacle and PS3838 realtime
  events, and `bet365-props-update`, which the API no longer documents (use
  `bet365-v2-update`).
- README: `mma` is REST only on Kalshi and Polymarket.

## [0.5.0] - 2026-10-02

### Added

- Customer webhooks (beta; MVP and Hall of Fame), the methods named after the
  TypeScript SDK's: `CreateWebhook`, `ListWebhooks`, `GetWebhook`, `UpdateWebhook`,
  `DeleteWebhook`, `TestWebhook`, `RotateWebhookSecret` and `ListWebhookDeliveries`
  for `/api/v1/webhooks`. The calls that change something are never retried, whatever
  `RetryPolicy` says (a retried create could register the endpoint twice). The signing
  secret is returned by `CreateWebhook` and `RotateWebhookSecret` only. A 400 or 409 is
  an `*APIError` with the API's `Code` (such as `sport_not_covered`, `https_required`,
  `event_type_unavailable` or `endpoint_limit`) and the body in `Details`. An empty id,
  `.` or `..` is refused before anything is sent, since a URL would resolve it to
  another route.
- Request inputs, written by hand with value fields: `CreateWebhookParams`,
  `UpdateWebhookParams` (only the fields you set are sent), `RotateWebhookSecretParams`,
  `WebhookFiltersInput` with `WebhookLineMovedFiltersInput` and
  `WebhookEvFoundFiltersInput` (a nil list is not sent; a non-nil empty `Sports` or
  `Venues` sends `[]`, which means all; their JSON tags let a config loaded from JSON
  keep every field), and `WebhookDeliveriesParams`.
- `VerifyWebhookSignature(payload, header, secret)` and `VerifyWebhookSignatureAt`
  (tolerance and clock given) check a delivery's `Owls-Signature` header against the raw
  body: HMAC-SHA256 of `t`, a period and the body, keyed with the whole secret; any v1
  may match (two are sent during a secret rotation), each compared in constant time,
  and a `t` more than `DefaultWebhookTolerance` (5 minutes) from the clock is refused.
  The header is read exactly as the API reads it. Also `ComputeWebhookSignature`,
  `ParseWebhookSignature` (`WebhookSignature`), `WebhookSignatureHeader` and the
  `WebhookEvent*` event type constants. It passes the known-answer vector the API and
  every Owls Insight SDK share.
- `ParseWebhookEvent(body)` decodes a verified delivery into a `WebhookEvent` (with
  `EventID()` to dedupe on and `EventType()`) holding the model of its type
  (`*WebhookLineMovedEvent`, `*WebhookEvFoundEvent`, `*WebhookGameStartedEvent`,
  `*WebhookGameFinalEvent`, `*WebhookPropsGradedEvent`, `*WebhookTestEvent`), or a
  `*WebhookDeliveryPayload` for a type this version does not know.
- Models generated from the API description: the endpoint (`WebhookEndpoint`,
  `WebhookEndpointWithSecret`, `WebhookFilters`), the responses, the deliveries
  (`WebhookDelivery`, `WebhookDeliveryPayload`) and the delivery bodies with their data
  (`WebhookLineMovedData`, `WebhookEvFoundData`, `WebhookGameData`,
  `WebhookPropsGradedData`, `WebhookTestData` and their parts). The tests decode the
  API's own bodies for every event type with unknown fields disallowed.

### Changed

- `spec/` is the TypeScript SDK's current spec (0.73.0) and the models are regenerated
  from it. Besides the webhook models nothing in the generated code changed. The Go
  overlay also removes the spec's `webhooks` operations (models only, as for the
  paths).
- The spec drift test checks an operation's only 2xx response when it has no 200 (a
  create answers 201), so `CreateWebhook` and `TestWebhook` are covered once the
  webhook paths are in the spec.

## [0.4.0] - 2026-10-02

### Added

- `EVParams.Venues`: `GetEV` sends `venues=true` when it is set, and the API then also
  lists Kalshi and Polymarket, their trading fee included in the EV. `EVParams.Book`
  takes `kalshi` or `polymarket` with it. Sportsbooks and Novig are listed either way.
- Optional fields of the EV answer (`GET /api/v1/{sport}/ev`), generated from the API
  description:
  - `EVOpportunity`: `Kind` (`book` or `venue`; Novig, Kalshi and Polymarket are
    venues), `FairUnadjusted` (the fair before the 1-point margin), `Roi` (`EvPct / 100`,
    not rounded), `Fee` (a venue's fee per contract in dollars, 0 for a sportsbook),
    `Tradeable` (clears the markets page trade bar: 2% EV for a sportsbook; 4%, a bid, a
    spread of 4 cents or less and $50 at the ask for a venue), `Reason` (why not),
    `Route` (`yes` or `no:<CODE>` on Kalshi and Polymarket), `Size` (dollars at the
    ask), `Link` (the venue's page) and `QuoteAgeMs` (the price's age in milliseconds
    when the answer was served, by its own timestamp). Each is nil when the API sends
    null or leaves it out.
  - `EVEvent`: `CanonicalEventID` (the stable `{sport}:{away}@{home}-{date}` id the
    history endpoints take) and `Fair` (new type `EVFair`: `Method` `pinnacle` or
    `consensus`, `Anchor` `realtime` or `odds`, `Sources`, `Reason`, and `Home`, `Away`
    and `Draw`, the fair before the margin).
  - `EVResponse.Meta.Board` (new type `EVBoard`): `BuiltAt`, `AgeMs`, `Stale`, `Venues`
    and `VenueQuotes`, for the board the answer was read from.

### Changed

- The EV doc comments say how each value is computed (`FairProbability` is the
  conservative fair, the fair minus 1 percentage point, and `FairPrice`, `EvPct`,
  `EdgePp` and `KellyFraction` are computed at it), what `BooksInConsensus` counts, and
  the freshness rules. No existing field changed name or type.
- The models are regenerated from the current API description (`spec/openapi.json`
  and `spec/ws.json`). Besides the EV models above, nothing in the generated code
  changed.

## [0.3.0] - 2026-10-01

### Added

- `GetDaySchedule` for `GET /api/v1/schedule` (every paying tier): every game of a
  calendar day in a time zone, across NFL, college football, MLB, NBA, WNBA, NHL,
  tennis, soccer and UFC. Each game has its start time, status, score and clock, both
  sides, Kalshi win prices (and the draw price on soccer), the `eventId` that `GetOdds`
  gives it when the game was found there (else nil), and its start time checked against
  other sources. `DayScheduleParams` takes `Date` (YYYY-MM-DD in `TZ`, default today
  there), `TZ` (an IANA zone, default America/New_York), `Days` (1 to 10, default 1)
  and `Sports` (default every sport); the zero value sends no query. `Meta.Status`
  (`ok`, `partial`, `stale` or `no-data`) says whether the answer is complete and
  fresh. New types: `DayScheduleParams`, `DayScheduleResponse`, `DayScheduleGame`,
  `DayScheduleCompetitor`, `DayScheduleMeta`, `DayScheduleStartCheck`,
  `DayScheduleWindow` and `DayScheduleBuildWindow`, with `DayScheduleStatus` and
  `DayScheduleStartCheckResult` as string aliases. `GetSchedule(ctx, sport)`, the
  per-sport list of upcoming games, is unchanged.
- The generated v2 subscription models follow the API description:
  `Bet365V2BookSubscription` has an `Nfl` field and `BetOnlineV2BookSubscription` an
  `Ncaaf` field. Nothing else needed to change for them: `Subscription.V2`, `GetV2` and
  `GetV2Leagues` take the book and sport as strings.

### Changed

- The models are regenerated from the current API description (`spec/openapi.json`
  and `spec/ws.json`), which brings the day schedule types and the two subscription
  fields above.

## [0.2.0] - 2026-10-01

### Added

- `GetHistorySplits` for `GET /api/v1/history/splits` (MVP and above): how a game's
  betting splits moved. Each row is one recorded reading of a book's handle and ticket
  percentages on the spread, total and moneyline, with the line or price at that moment,
  oldest first. Ask for one game by `EventID` (the `eventId` from `GetOdds`), or for a
  sport by `Sport` and `StartDate` over at most 7 days; filter by `Book` and page with
  `Limit` (at most 500) and `Offset`. Like the other history methods it counts against
  the client-side history gate and uses the opt-in 429/503 retry. New types:
  `HistorySplitsParams`, `HistorySplitsResponse` and `SplitsHistoryRow`.
- `SplitsBookEntry.AsOf`: when that book's splits figures were read. The books are read
  on different schedules, so two books on one game can show different times. Absent on
  responses from before 2026-09-27.
- 888sport, a new v2 book, works through `GetV2(ctx, "888sport", sport, league)` and
  `GetV2Leagues` (soccer and tennis need a league). It is REST only and sends no
  WebSocket event. No new method was needed: v2 book keys that start with a digit
  (`4casters`, `888sport`) pass as the URL has them. It is now covered by tests, and
  the README lists the REST-only v2 books.
- BetMGM on the splits board: `GetSplits` can return `betmgm` entries (since
  2026-09-29). BetMGM publishes ticket percentages only, so those entries have their
  bets fields and nil handle fields, never 0. Treat any splits field as possibly absent.

### Changed

- Splits doc comments follow the API since 2026-09-27: `SplitsGame.EventID` is the
  `eventId` that `GetOdds` gives the same game (before, it was an upstream game code
  that did not match /odds), and `AwayTeam` and `HomeTeam` are the /odds team names, so
  splits join to odds on `EventID`. `SplitsResponse.Meta.AsOf` is the oldest of the
  books' latest reads, `Meta.Books` lists the books on the board (it can be DraftKings
  alone), and `Meta.Source` is a fixed legacy value: read the book set from `Meta.Books`.
  `Meta.Status` and `Meta.PartialReason` now describe each book's latest read rather
  than one fetch of the whole board.

## [0.1.2] - 2026-09-26

### Changed

- The module path is now `github.com/owlsinsight/owls-insight-sdk-go`. Install with
  `go get github.com/owlsinsight/owls-insight-sdk-go@latest` and change the import from
  `github.com/Davidgsilva/owls-insight-sdk-go`. The code is otherwise identical to 0.1.0.
- The licence holder is Owls Insight LLC.

## [0.1.1] - 2026-09-26

### Deprecated

- This module path is deprecated. The SDK moved to
  `github.com/owlsinsight/owls-insight-sdk-go`; switch with
  `go get github.com/owlsinsight/owls-insight-sdk-go@latest` and update the import.
  The code is otherwise identical to 0.1.0.

## [0.1.0] - 2026-09-26

### Added

- `Client` with one method per documented REST endpoint, named after the TypeScript
  SDK's methods (`getOdds` is `GetOdds`), plus `GetV2` and `GetV2Leagues` for every v2
  book and `V2EventName`.
- `*APIError` with `errors.Is` sentinels for 401, 403, 404, 429 and 503; opt-in retries
  of 429 and 503 on GET honouring `Retry-After`; a client-side gate of 3 history
  requests in flight; `IterHistoryOdds` and `IterHistoryProps` pagers.
- `Stream`, a WebSocket client that re-sends the stored subscription on every connect,
  backs off when connections do not last, and retries retryable refused reconnects on
  their own schedule. A reconnect refused with an account code (`TIER_NO_WS`,
  `SUBSCRIPTION_INACTIVE`, `PAYMENT_OVERDUE`, `TRIAL_EXPIRED`, `TRIAL_UNVERIFIABLE`) is
  retried after 30 s and then every 60 s. Every other non-retryable refusal (a bad key,
  an unknown code, no code) ends `Run`, and so does a server disconnect, which the
  server sends when its periodic account check closes the connection.
- `RealtimeSportEvents`, which reads any sport's events from a `pinnacle-realtime` or
  `ps3838-realtime` frame.
- `GetBookProps` returns `BetMGM` for betmgm and `Props` for every other book; the
  retired bet365 props answer 410 Gone.
- `GetEsportsRealtime` for the esports real-time endpoints (league required, Pinnacle
  rows kept as `json.RawMessage`); `GetRealtime` refuses the esports keys.
- `GetMoneylineHistory`, `GetSpreadHistory` and `GetTotalsHistory`.
- `Decode[T]` for event payloads; `OnOddsUpdate` passes decode errors to the handler.
- `Refusal*` constants for `RefusalError.Code`.
- `EventError` and `WSError`: the server's application-level `error` event (a props
  subscription the plan does not include, a revoked key, a lowered connection limit),
  delivered like any other event.
- Models generated from the API's OpenAPI description with oapi-codegen v2.8.0, with
  Go initialisms in names (`EventID`). Every v2 WebSocket event decodes into
  `V2Update`, whose fields that differ between books (`Markets`, `Timestamp`,
  `Count`, `RemovedIds` and others) are `json.RawMessage`; `V2BookResponse.Data` is the
  book's JSON as one `json.RawMessage` (some books send `[]` or `null`); every other
  field whose type varies is `json.RawMessage` too.
