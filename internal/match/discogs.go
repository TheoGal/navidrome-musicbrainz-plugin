package match

import (
	"regexp"
	"strings"
)

var discogsNumber = regexp.MustCompile(` \(\d+\)`)

// DiscogsName turns a Discogs artist name into the plain one: "Surgeon (2)" and "Surgeon*"
// become "Surgeon", and "Orb, The" becomes "The Orb".
func DiscogsName(s string) string {
	s = strings.TrimSpace(strings.ReplaceAll(discogsNumber.ReplaceAllString(s, ""), "*", ""))
	if rest, ok := strings.CutSuffix(s, ", The"); ok {
		s = "The " + rest
	}
	return s
}

// DiscogsRelease reports whether a Discogs search title, "Artist - Title", is this album by this
// artist. credit is the artist as written there, whose number tells apart artists with one name.
func DiscogsRelease(found, artist, album string) (credit string, ok bool) {
	want, _ := AlbumTitle(album)
	for i := 0; ; {
		j := strings.Index(found[i:], " - ")
		if j < 0 {
			return "", false
		}
		left, right := found[:i+j], found[i+j+3:]
		title, _ := AlbumTitle(right)
		if CreditKey(DiscogsName(left)) == CreditKey(artist) && Norm(title) == Norm(want) {
			return strings.TrimSpace(strings.ReplaceAll(left, "*", "")), true
		}
		i += j + 3
	}
}
