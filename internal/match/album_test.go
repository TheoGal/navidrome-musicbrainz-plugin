package match

import "testing"

func TestAlbumTitle(t *testing.T) {
	for in, want := range map[string][2]string{
		"Kid A (Deluxe Edition) [2009 Remaster]": {"Kid A", ""}, "Kid A (Live)": {"Kid A (Live)", ""},
		"Foo - Single": {"Foo", "Single"}, "Foo EP": {"Foo", "EP"}, "Foo (EP)": {"Foo", "EP"}, "Foo E.P.": {"Foo", "EP"},
		"Foo (The Remixes) - EP": {"Foo (The Remixes)", "EP"}, "EP": {"EP", ""}, "Single": {"Single", ""},
		"Foo (Remixes Deluxe Edition)": {"Foo (Remixes Deluxe Edition)", ""}, "(EP)": {"(EP)", ""},
		"Deluxe": {"Deluxe", ""}, "Step": {"Step", ""},
	} {
		if a, b := AlbumTitle(in); a != want[0] || b != want[1] {
			t.Errorf("%q: got %q %q", in, a, b)
		}
	}
}

func TestCreditKey(t *testing.T) {
	if CreditKey("360, Nuno Dos Santos & Patrice Baumel") != CreditKey("360 feat. Nuno dos Santos and Patrice Bäumel") {
		t.Error("credits differ")
	}
}

func TestPick(t *testing.T) {
	by := []Artist{{ID: "a", Names: []string{"Foo"}}}
	g := func(id, title, kind string, sec int) Group {
		return Group{ID: id, Title: title, Type: kind, Secondary: sec, Credit: "Foo", Artists: by}
	}
	groups := []Group{g("album", "One", "Album", 0), g("single", "One", "Single", 0), g("live", "One", "Album", 1),
		g("w1", "Foo", "Album", 0), g("w2", "Foo", "Album", 0), g("dlx", "Two (Deluxe Edition)", "Album", 0), g("two", "Two", "Album", 0)}
	for _, c := range []struct {
		title, artist string
		songs         int
		want          string
	}{
		{"One", "Foo", 12, "album"}, {"One", "Foo", 0, "album"}, {"One", "Foo", 2, "single"}, {"One - Single", "Foo", 12, "single"},
		{"One (Remastered)", "Foo", 12, "album"}, {"One (Live)", "Foo", 12, ""}, {"Foo", "Foo", 10, ""},
		{"Two (Deluxe Edition)", "Foo", 10, "dlx"}, {"Two", "Foo", 10, "two"}, {"One", "Bar", 12, ""}, {"One", "", 12, "album"},
	} {
		if got := Pick(c.title, Candidates(c.title, c.artist, groups), c.songs); got != c.want {
			t.Errorf("%+v: got %q", c, got)
		}
	}
}
