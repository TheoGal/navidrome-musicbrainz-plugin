package match

import "testing"

func TestNorm(t *testing.T) {
	for _, c := range [][2]string{{"R.E.M.", "REM"}, {"Björk", "bjork"}, {"The Cure", "Cure"},
		{"Simon & Garfunkel", "simon and garfunkel"}, {"Χάρις Αλεξίου", "ΧΑΡΙΣ ΑΛΕΞΙΟΥ"}, {"Guns N’ Roses", "Guns N' Roses"}} {
		if Norm(c[0]) != Norm(c[1]) {
			t.Errorf("%q != %q (%q, %q)", c[0], c[1], Norm(c[0]), Norm(c[1]))
		}
	}
	for _, s := range []string{"!!!", "The The", "The"} {
		if Norm(s) == "" {
			t.Errorf("%q normalizes to nothing", s)
		}
	}
}

func TestBaseTitle(t *testing.T) {
	for in, want := range map[string]string{"Kid A (Deluxe) [2009]": "Kid A", "(What's the Story)": "(What's the Story)",
		"(Hybrid)": "(Hybrid)", "()": "()", "Plain": "Plain"} {
		if got := BaseTitle(in); got != want {
			t.Errorf("%q: got %q want %q", in, got, want)
		}
	}
}

func work(title string, ids ...string) Work {
	w := Work{Titles: []string{title}}
	for _, id := range ids {
		w.Artists = append(w.Artists, Artist{ID: id, Names: []string{"Nirvana"}})
	}
	return w
}

func TestBest(t *testing.T) {
	works := []Work{work("Nevermind", "us"), work("In Utero", "us"), work("Greatest Hits", "us", "uk"), work("Local Anaesthetic", "uk")}
	for _, c := range []struct {
		name   string
		titles []string
		min    int
		want   string
	}{
		{"Nirvana", []string{"Nevermind (Remastered)", "In Utero"}, 1, "us"},
		{"Nirvana", []string{"Local Anaesthetic"}, 1, "uk"},
		{"Nirvana", []string{"Greatest Hits"}, 1, ""}, // tie
		{"Nirvana", []string{"Unknown"}, 1, ""},
		{"Nirvana", []string{"Nevermind"}, 2, ""},
		{"Other", []string{"Nevermind"}, 1, ""},
		{"", []string{"Nevermind"}, 1, "us"},
	} {
		if got, _ := Best(c.name, c.titles, works, c.min); got != c.want {
			t.Errorf("%+v: got %q", c, got)
		}
	}
}

func TestAnyOf(t *testing.T) {
	if got := AnyOf("releasegroup", []string{`A "B"`, `a b`, "C (Live)", "D"}, 2); got != `releasegroup:("A \"B\"" OR "C")` {
		t.Error(got)
	}
}
