package owls

import (
	"testing"
	"time"
)

// The 0.18.0 additions: the FanDuel fast price event, IncludeWithdrawn, and the CS2
// decimal strings that a *float64 field used to drop.
func TestRelease018(t *testing.T) {
	if !knownEvents()[EventFanDuelV2Core] {
		t.Error("fanduel-v2-core is not a known event")
	}
	if got := (&PropsParams{IncludeWithdrawn: true}).query(true).Get("include_withdrawn"); got != "true" {
		t.Errorf("include_withdrawn = %q", got)
	}
	if (&PropsParams{}).query(true).Has("include_withdrawn") { // CONTROL
		t.Error("include_withdrawn sent when not asked for")
	}
	// A malformed time beside good fields keeps the rest, on every Go version.
	type row struct {
		At time.Time `json:"at"`
		N  int       `json:"n"`
	}
	v, err := decodeInto[row]([]byte(`{"at":"garbage","n":7}`))
	if err != nil || v.(*row).N != 7 {
		t.Errorf("%+v %v", v, err)
	}
	// CONTROL: a document that is not JSON is still an error.
	if _, err := decodeInto[row]([]byte(`{"at":`)); err == nil {
		t.Error("a truncated document decoded")
	}
}
