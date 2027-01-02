package owls

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

// The seventeen v2 books of 0.22.0, and whether each has a WebSocket event.
var books022 = map[string]bool{
	"fourwinds": true, "desertdiamond": true, "unibet": true, "leovegas": true, "paf": true, "atg": true,
	"svenskaspel": true, "jacks": true,
	"robinhood": true, "matchbook": true, "cloudbet": true, "jazzsports": true,
	"gemini": false, "borgata": false, "bwin": false, "ladbrokes": false, "coral": false,
}

func TestNewV2BooksEvents(t *testing.T) {
	known := knownEvents()
	for book, push := range books022 {
		name := V2EventName(book)
		if want := book + "-v2-update"; name != want {
			t.Errorf("V2EventName(%q) = %q, want %q", book, name, want)
		}
		// The REST-only books are the control: their event must not be listed as one we know.
		if known[name] != push {
			t.Errorf("known[%q] = %v, want %v", name, known[name], push)
		}
	}
}

func TestNewV2BooksPaths(t *testing.T) {
	var got string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.URL.RequestURI()
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"success":true,"data":{"event-1":{"id":"1"}},"meta":{"status":"ok"}}`)
	}))
	defer srv.Close()
	c, err := NewClient("key", WithBaseURL(srv.URL))
	if err != nil {
		t.Fatal(err)
	}
	for book := range books022 {
		if _, err := c.GetV2(context.Background(), book, "nba", ""); err != nil || got != "/api/v2/"+book+"/nba" {
			t.Errorf("GetV2(%q): %q, %v", book, got, err)
		}
		if _, err := c.GetV2Leagues(context.Background(), book, "soccer"); err != nil || got != "/api/v2/"+book+"/soccer/leagues" {
			t.Errorf("GetV2Leagues(%q): %q, %v", book, got, err)
		}
	}
	if _, err := c.GetV2Markets(context.Background(), "cloudbet", "nba", "", "full-*"); err != nil || got != "/api/v2/cloudbet/nba?marketIds=full-%2A" {
		t.Errorf("GetV2Markets: %q, %v", got, err)
	}
}
