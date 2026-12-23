package match

import "testing"

func TestDiscogsRelease(t *testing.T) {
	for _, c := range []struct{ found, artist, album, credit string }{
		{"Surgeon (2) - Force + Form", "Surgeon", "Force & Form", "Surgeon (2)"},
		{"Orb, The - U.F.Orb", "The Orb", "UFOrb", "Orb, The"},
		{"A - B - C - D", "A - B", "C - D", "A - B"},
		{"Regis* - Gymnastics (Remastered)", "Regis", "Gymnastics", "Regis"},
		{"Surgeon - Other", "Surgeon", "Force & Form", ""},
		{"Surgeons - Force + Form", "Surgeon", "Force & Form", ""},
		{"No separator", "No", "separator", ""},
	} {
		if got, ok := DiscogsRelease(c.found, c.artist, c.album); got != c.credit || ok != (c.credit != "") {
			t.Errorf("%+v: got %q %v", c, got, ok)
		}
	}
}
