package match

import (
	"regexp"
	"strings"
)

// Group is a MusicBrainz release group: an album, EP or single with all its editions.
type Group struct {
	ID        string
	Title     string
	Editions  []string // titles of its releases
	Type      string   // Album, EP, Single, ...
	Secondary int      // number of secondary types, like Live or Compilation
	Credit    string   // the full artist credit, "A feat. B"
	Artists   []Artist
}

var (
	editionNote = regexp.MustCompile(`(?i)\b(deluxe|edition|remaster(ed)?|expanded|anniversary|bonus|reissue|explicit|digital|version|limited|special|collector'?s?|hi-?res|web|vinyl|cd|ep|single)\b`)
	otherMusic  = regexp.MustCompile(`(?i)\b(live|remix(es|ed)?|instrumentals?|acoustic|demos?|dub)\b`)
	kindSuffix  = regexp.MustCompile(`(?i)(?:\s+-)?\s+(single|e\.?p\.?)$`)
	joiners     = map[string]bool{"and": true, "feat": true, "featuring": true, "ft": true, "vs": true, "versus": true, "with": true, "x": true}
)

// AlbumTitle strips notes that don't change which album it is, such as "(Deluxe Edition)" or
// " - EP", and returns the type if the title states it. "(Live)" or "(Remixes)" stays.
func AlbumTitle(s string) (title, kind string) {
	s = strings.TrimSpace(s)
	for {
		base := BaseTitle(s)
		if base != s {
			// BaseTitle can drop several notes at once, so look at everything it dropped.
			note := s[len(base):]
			if !editionNote.MatchString(note) || otherMusic.MatchString(note) {
				return s, kind
			}
			kind = kindOf(note, kind)
			s = base
			continue
		}
		loc := kindSuffix.FindStringIndex(s)
		if loc == nil || loc[0] == 0 {
			return s, kind
		}
		kind = kindOf(s[loc[0]:], kind)
		s = strings.TrimSpace(s[:loc[0]])
	}
}

func kindOf(note, current string) string {
	words := " " + Norm(note) + " "
	switch {
	case strings.Contains(words, " single "):
		return "Single"
	case strings.Contains(words, " ep "):
		return "EP"
	}
	return current
}

// CreditKey makes "A, B & C" and "A feat. B and C" compare equal.
func CreditKey(s string) string {
	var out []string
	for _, w := range strings.Fields(Norm(s)) {
		if !joiners[w] {
			out = append(out, w)
		}
	}
	if len(out) == 0 {
		return Norm(s)
	}
	return strings.Join(out, " ")
}

func (g Group) by(artist string) bool {
	if CreditKey(g.Credit) == CreditKey(artist) {
		return true
	}
	n := Norm(artist)
	for _, a := range g.Artists {
		if HasName(a.Names, n) {
			return true
		}
	}
	return false
}

// Candidates keeps the groups with this title, and with this artist unless artist is empty.
// An exact title wins over one that only matches without its edition note.
func Candidates(title, artist string, groups []Group) []Group {
	short, _ := AlbumTitle(title)
	full, base := Norm(title), Norm(short)
	var exact, loose []Group
	for _, g := range groups {
		if g.ID == "" || (artist != "" && !g.by(artist)) {
			continue
		}
		isExact, isLoose := false, false
		for _, t := range append([]string{g.Title}, g.Editions...) {
			s, _ := AlbumTitle(t)
			isExact = isExact || Norm(t) == full
			isLoose = isLoose || Norm(s) == base
		}
		if isExact {
			exact = append(exact, g)
		} else if isLoose {
			loose = append(loose, g)
		}
	}
	if len(exact) > 0 {
		return exact
	}
	return loose
}

// Pick chooses one of the candidates, or returns "" when they can't be told apart.
// songs is the number of songs the library has for it, 0 when unknown.
func Pick(title string, candidates []Group, songs int) string {
	order := []string{"Album", "EP", "Single"}
	switch {
	case songs >= 1 && songs <= 3:
		order = []string{"Single", "EP", "Album"}
	case songs >= 4 && songs <= 6:
		order = []string{"EP", "Album", "Single"}
	}
	if _, kind := AlbumTitle(title); kind != "" {
		order = append([]string{kind}, order...)
	}
	rank := func(g Group) int {
		r := len(order)
		for i, t := range order {
			if g.Type == t {
				r = i
				break
			}
		}
		r *= 2
		if g.Secondary > 0 {
			r++
		}
		return r
	}
	best, bestRank, tied := "", 1<<30, false
	for _, g := range candidates {
		switch r := rank(g); {
		case r < bestRank:
			best, bestRank, tied = g.ID, r, false
		case r == bestRank && g.ID != best:
			tied = true
		}
	}
	if tied {
		return ""
	}
	return best
}
