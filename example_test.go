package owls_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"time"

	owls "github.com/owlsinsight/owls-insight-sdk-go"
)

func ExampleNewClient() {
	c, err := owls.NewClient(os.Getenv("OWLS_INSIGHT_API_KEY"),
		owls.WithRetry(owls.RetryPolicy{MaxRetries: 2}))
	if err != nil {
		log.Fatal(err)
	}
	odds, err := c.GetOdds(context.Background(), "nba", &owls.OddsParams{Books: []string{"pinnacle"}})
	var apiErr *owls.APIError
	switch {
	case errors.Is(err, owls.ErrRateLimited) && errors.As(err, &apiErr):
		log.Printf("rate limited, retry in %v", apiErr.RetryAfter)
		return
	case err != nil:
		log.Fatal(err)
	}
	for book, events := range odds.Data {
		fmt.Println(book, len(events))
	}
}

func ExampleClient_Stream() {
	c, err := owls.NewClient(os.Getenv("OWLS_INSIGHT_API_KEY"))
	if err != nil {
		log.Fatal(err)
	}
	s := c.Stream(owls.WithSubscription(owls.Subscription{
		Sports: []string{"nba"},
		Books:  []string{"pinnacle", "fanduel"},
	}))
	s.OnOddsUpdate(func(u *owls.OddsUpdatePayload, err error) {
		if err != nil {
			log.Printf("odds-update: %v", err)
			return
		}
		for sport, events := range u.Sports {
			fmt.Println(sport, len(events), "events changed")
		}
	})
	for {
		// Run keeps its own backoff across calls, so calling it again after a
		// retryable refusal waits as long as the server asked.
		err := s.Run(context.Background())
		var refused *owls.RefusalError
		if errors.As(err, &refused) && refused.Retryable {
			log.Printf("refused, retrying: %v", err)
			continue
		}
		log.Fatal(err)
	}
}

// A stream that continues after a reconnect: the server sends the frames it missed
// and then says, per stream, what it continued and what to load again.
func ExampleWithResume() {
	c, err := owls.NewClient(os.Getenv("OWLS_INSIGHT_API_KEY"))
	if err != nil {
		log.Fatal(err)
	}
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
	s.On(owls.EventScoresUpdate, func(raw json.RawMessage) {
		// While Resuming, a frame can be one the server is sending again: apply it
		// to your state, and act on prices once it is false.
		log.Printf("scores frame, %d bytes, catching up: %v", len(raw), s.Resuming())
	})
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	if err := s.Run(ctx); err != nil && !errors.Is(err, context.DeadlineExceeded) {
		log.Print(err)
	}
}

func ExampleClient_IterHistoryOdds() {
	c, err := owls.NewClient(os.Getenv("OWLS_INSIGHT_API_KEY"))
	if err != nil {
		log.Fatal(err)
	}
	p := owls.HistoryOddsParams{EventID: "nba:Boston Celtics@New York Knicks-20260310", Book: "pinnacle"}
	for snap, err := range c.IterHistoryOdds(context.Background(), p, nil) {
		if err != nil {
			log.Fatal(err)
		}
		fmt.Println(*snap.RecordedAt, *snap.Market, *snap.Price)
	}
}

func ExampleClient_GetPlays() {
	c, err := owls.NewClient(os.Getenv("OWLS_INSIGHT_API_KEY"))
	if err != nil {
		log.Fatal(err)
	}
	ctx := context.Background()
	plays := map[string]owls.Play{} // by play id: a play can be amended after it is first published
	p := &owls.PlaysParams{}
	for {
		res, err := c.GetPlays(ctx, "nfl", "nfl:Cincinnati Bengals@Baltimore Ravens-20261025", p)
		if err != nil {
			log.Fatal(err) // a 404 once the game is no longer covered
		}
		for _, play := range res.Game.Plays {
			plays[*play.ID] = play
		}
		if res.Game.State != nil && *res.Game.State == "post" {
			return
		}
		p.Since = res.Game.LastSeq // the new plays and the amended ones next time
		time.Sleep(10 * time.Second)
	}
}

func ExampleVerifyWebhookSignature() {
	secret := os.Getenv("OWLS_WEBHOOK_SECRET") // CreateWebhook's Data.Secret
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
		log.Println("event", ev.EventID()) // the same on every retry: dedupe on it
		switch ev := ev.(type) {
		case *owls.WebhookLineMovedEvent:
			log.Println(*ev.Data.Market, *ev.Data.Reason)
		case *owls.WebhookEvFoundEvent:
			log.Println(*ev.Data.Signal.Venue, *ev.Data.Signal.EvPercent)
		}
		w.WriteHeader(http.StatusOK) // any 2xx within 10 s acknowledges it; 410 Gone disables the endpoint
	})
	log.Fatal(http.ListenAndServe(":8080", nil))
}

func ExampleClient_CreateWebhook() {
	c, err := owls.NewClient(os.Getenv("OWLS_INSIGHT_API_KEY"))
	if err != nil {
		log.Fatal(err)
	}
	created, err := c.CreateWebhook(context.Background(), owls.CreateWebhookParams{
		URL:        "https://example.com/owls",
		EventTypes: []string{owls.WebhookEventLineMoved},
		Filters:    &owls.WebhookFiltersInput{Sports: []string{"nba"}, LineMoved: &owls.WebhookLineMovedFiltersInput{PointStep: 1}},
	})
	var apiErr *owls.APIError
	if errors.As(err, &apiErr) && apiErr.Status == http.StatusBadRequest {
		log.Fatalf("refused: %s (%s)", apiErr.Message, apiErr.Code)
	} else if err != nil {
		log.Fatal(err)
	}
	fmt.Println(*created.Data.ID, "store the secret now:", len(*created.Data.Secret) > 0)
}

// ExampleSmarketsBackPrice runs the README's Smarkets loop on a real game (Crystal
// Palace v Man Utd, read from the API on 2026-12-13 UTC, cut to its match-result
// market and two levels a side). In a program, board comes from
// c.GetV2(ctx, "smarkets", "soccer", "epl").
func ExampleSmarketsBackPrice() {
	var board owls.V2BookResponse
	_ = json.Unmarshal([]byte(`{"success":true,"sport":"soccer","league":"epl","data":{"game-45472936":{
		"event_id":"45472936","event_name":"Crystal Palace vs Man Utd","start":"2026-12-13T19:00:00Z","state":"upcoming",
		"sport":"soccer","league":"epl","market_count":1,"markets":[{"id":"182268343","event_id":"45472936",
		"name":"Full-time result","market_type":{"name":"WINNER_3_WAY"},"contracts":[
			{"id":"502015649","market_id":"182268343","name":"Crystal Palace","contract_type":{"name":"HOME"},
				"bids":[{"price":3030,"quantity":80210174},{"price":2941,"quantity":3275044}],
				"offers":[{"price":3077,"quantity":5939082},{"price":3125,"quantity":87493253}]},
			{"id":"502015651","market_id":"182268343","name":"Draw","contract_type":{"name":"DRAW"},
				"bids":[],"offers":[{"price":2564,"quantity":461455},{"price":2597,"quantity":12822487}]}]}]}}}`), &board)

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
	// Output:
	// Full-time result, Crystal Palace: back at 3.25 (+225), stake up to 182.75 GBP
	// Full-time result, Crystal Palace: lay at 3.30 (+230), risk up to 5590.65 GBP
	// Full-time result, Draw: back at 3.90 (+290), stake up to 11.83 GBP
}
