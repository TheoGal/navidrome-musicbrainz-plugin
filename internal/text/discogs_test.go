package text

import (
	"strings"
	"testing"
)

func TestDiscogs(t *testing.T) {
	profile := "UK techno [b]producer[/b], half of [a=British Murder Boys (2)] with [a12].\r\nRuns [l=Counterbalance]. Also on [l345]. See [url=http://x.y/z]his site[/url] & more.\n\n[r99]"
	if got := ArtistRefs(profile + "[a12][a13]"); strings.Join(got, ",") != "12,13" {
		t.Error(got)
	}
	got := Discogs(profile, "https://www.discogs.com/artist/1", map[string]string{"12": "Regis"})
	want := `UK techno producer, half of British Murder Boys with Regis.<br/><br/>Runs Counterbalance. See his site &amp; more.` +
		`<br/><br/>Data provided by <a href="https://www.discogs.com/artist/1">Discogs</a>.`
	if got != want {
		t.Errorf("got %s", got)
	}
	for _, empty := range []string{"", "[a1]", " \n"} {
		if got := Discogs(empty, "x", nil); got != "" {
			t.Errorf("%q: got %s", empty, got)
		}
	}
}
