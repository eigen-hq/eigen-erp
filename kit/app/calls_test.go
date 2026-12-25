package app

import "testing"

// Only a request that calls one tool gets that one alone. For every other the whole list is there.
func TestWhichToolIsCalled(t *testing.T) {
	for raw, want := range map[string]string{
		`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"getToday","arguments":{"name":"x"}}}`: "getToday",
		`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`:                                                       "",
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"name":"getToday"}}`:                          "",
		`[{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"getToday"}}]`:                        "",
		`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":7}}`:                                   "",
		``: "",
	} {
		if got := calls([]byte(raw)); got != want {
			t.Errorf("%s: %q, not %q", raw, got, want)
		}
	}
}
