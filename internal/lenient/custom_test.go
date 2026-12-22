package lenient

import (
	"encoding/json"
	"errors"
	"net/netip"
	"strings"
	"testing"
	"time"
)

type fussy string

func (f *fussy) UnmarshalJSON(b []byte) error {
	var s string
	if json.Unmarshal(b, &s) != nil || s == "no" {
		return errors.New("refused")
	}
	*f = fussy(s)
	return nil
}

type wordNum int

func (w *wordNum) UnmarshalJSON(b []byte) error {
	if string(b) != `"two"` {
		return errors.New("refused")
	}
	*w = 2
	return nil
}

type base struct {
	At   time.Time `json:"at"`
	Name string    `json:"name"`
}

type mine struct {
	base
	T    time.Time    `json:"t"`
	Q    int          `json:"q,string"`
	Addr netip.Addr   `json:"addr"`
	W    wordNum      `json:"w"`
	F    fussy        `json:"f"`
	Ts   []*time.Time `json:"ts"`
}

// A bad value is dropped without taking the good values of self-decoding types, of
// ",string" fields or of an embedded struct with it.
func TestBadTimeKeepsValidCustomValues(t *testing.T) {
	const good = `"q":"12","addr":"10.0.0.1","w":"two","f":"yes","name":"a","ts":["2026-12-22T00:00:00Z",null]`
	check := func(name, body string, wantF fussy) {
		t.Helper()
		var m mine
		if err := Unmarshal([]byte(body), &m); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if m.Q != 12 || m.Addr.String() != "10.0.0.1" || m.W != 2 || m.F != wantF || m.Name != "a" || len(m.Ts) != 2 || m.Ts[0] == nil || !m.T.IsZero() || !m.At.IsZero() {
			t.Errorf("%s: %+v", name, m)
		}
	}
	check("control: all good", `{`+good+`}`, "yes")
	check("bad time", `{"t":"garbage",`+good+`}`, "yes")
	check("bad time in an embedded struct", `{"at":"garbage",`+good+`}`, "yes")
	check("bad string-kind value", strings.Replace(`{`+good+`}`, `"yes"`, `"no"`, 1), "")

	var m mine
	bad := `{"q":"x","addr":"nope","w":3,"name":"a","ts":["garbage","2026-12-22T00:00:00Z"]}`
	if err := Unmarshal([]byte(bad), &m); err != nil || m.Q != 0 || m.Addr.IsValid() || m.W != 0 || m.Name != "a" || len(m.Ts) != 2 || m.Ts[0] != nil || m.Ts[1] == nil {
		t.Errorf("bad values: %+v %v", m, err)
	}
	// CONTROL: not JSON, or a top level that does not fit, is still an error.
	for _, b := range []string{`{"q":`, `[1]`, `"x"`} {
		if Unmarshal([]byte(b), new(mine)) == nil {
			t.Errorf("%s decoded", b)
		}
	}
}
