package words

import (
	"encoding/json"
	"testing"
)

func TestBoth(t *testing.T) {
	kept := T{De: `Mail an "Korn" ging nicht hinaus`, En: `The mail to "Korn" did not go out`}.Both()
	if a, b := Read("1. "+kept+"!", "de"), Read("1. "+kept+"!", "en"); a != `1. Mail an "Korn" ging nicht hinaus!` || b != `1. The mail to "Korn" did not go out!` {
		t.Errorf("%q %q", a, b)
	}
	// One kept text inside another, and one there is no second language for.
	if a := Read(T{De: "Weil: " + kept, En: "Because: " + kept}.Both(), "en"); a != `Because: The mail to "Korn" did not go out` {
		t.Errorf("%q", a)
	}
	if a := (T{De: "Nur so"}).Both(); a != "Nur so" {
		t.Errorf("%q", a)
	}
}

// Whatever a stranger writes into a mail, the page gets JSON and loses nothing of the others.
func TestReadJSON(t *testing.T) {
	kept := T{De: `"Ja" \\ nein`, En: `"Yes" \\ no`}.Both()
	raw, _ := json.Marshal([]string{"a" + both + "b\"", kept, both, or, end, both + "x" + or + "y"})
	var out []string
	if err := json.Unmarshal(ReadJSON(raw, "en"), &out); err != nil {
		t.Fatal(err)
	}
	if out[0] != "a"+both+"b\"" || out[1] != `"Yes" \\ no` || out[2] != both || out[5] != both+"x"+or+"y" {
		t.Errorf("%q", out)
	}
}
