package text

import "testing"

func TestWikipedia(t *testing.T) {
	got := Wikipedia("A & B <duo>.\n\nSecond.\n", "https://en.wikipedia.org", `AC/DC "x"`)
	want := `A &amp; B &lt;duo&gt;.<br/><br/>Second.<br/><br/>Source: <a href="https://en.wikipedia.org/wiki/AC%2FDC_%22x%22">Wikipedia</a> (CC BY-SA 4.0)`
	if got != want {
		t.Errorf("got %s", got)
	}
	if Wikipedia(" \n ", "https://en.wikipedia.org", "X") != "" {
		t.Error("empty text got a credit")
	}
}
