// Package match decides which MusicBrainz artist a library artist is.
// It has no plugin dependencies, so it can be tested with plain "go test".
package match

import (
	"strings"
	"unicode"
)

// Work is an album or a track found on MusicBrainz, with its credited artists.
type Work struct {
	Titles  []string
	Artists []Artist
}

// Artist is a MusicBrainz artist. Names holds its name, credited name and aliases.
type Artist struct {
	ID    string
	Names []string
}

var folds = func() map[rune]string {
	m := map[rune]string{'&': " and ", '+': " and ", '$': "s", 'ß': "ss", 'æ': "ae", 'œ': "oe", 'ø': "o",
		'đ': "d", 'ð': "d", 'þ': "th", 'ł': "l", 'ı': "i", 'ς': "σ"}
	for base, variants := range map[string]string{
		"a": "àáâãäåāăą", "c": "çćĉċč", "d": "ď", "e": "èéêëēĕėęě", "g": "ĝğġģ", "h": "ĥħ",
		"i": "ìíîïĩīĭį", "j": "ĵ", "k": "ķ", "l": "ĺļľ", "n": "ñńņň", "o": "òóôõöōŏő", "r": "ŕŗř",
		"s": "śŝşšș", "t": "ţťŧț", "u": "ùúûüũūŭůűų", "w": "ŵ", "y": "ýÿŷ", "z": "źżž",
		"α": "ά", "ε": "έ", "η": "ή", "ι": "ίϊΐ", "ο": "ό", "υ": "ύϋΰ", "ω": "ώ",
	} {
		for _, r := range variants {
			m[r] = base
		}
	}
	return m
}()

// Norm folds case, accents and punctuation, so spelling variants compare equal.
func Norm(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if f, ok := folds[r]; ok {
			b.WriteString(f)
			continue
		}
		switch {
		case unicode.IsLetter(r), unicode.IsDigit(r):
			b.WriteRune(r)
		case unicode.Is(unicode.Mn, r), r == '\'', r == '’', r == '.':
			// dropped, so "R.E.M." equals "REM"
		default:
			b.WriteByte(' ')
		}
	}
	out := strings.Join(strings.Fields(b.String()), " ")
	if t := strings.TrimPrefix(out, "the "); t != "" {
		out = t
	}
	if out == "" { // names made only of symbols, like "!!!"
		return strings.TrimSpace(strings.ToLower(s))
	}
	return out
}

// BaseTitle removes trailing edition notes: "Album (Deluxe Edition) [Remastered]" becomes "Album".
func BaseTitle(s string) string {
	s = strings.TrimSpace(s)
	for {
		var open byte
		switch {
		case strings.HasSuffix(s, ")"):
			open = '('
		case strings.HasSuffix(s, "]"):
			open = '['
		default:
			return s
		}
		i := strings.LastIndexByte(s, open)
		if i <= 0 || strings.TrimSpace(s[:i]) == "" {
			return s
		}
		s = strings.TrimSpace(s[:i])
	}
}

// Best returns the artist whose works cover the most library titles, and how many it covers.
// When name is not empty, the artist must also carry that name. It returns "" when no artist
// reaches min titles, or when two artists are tied.
func Best(name string, titles []string, works []Work, min int) (string, int) {
	want := map[string]bool{}
	for _, t := range titles {
		want[Norm(BaseTitle(t))] = true
	}
	n := Norm(name)
	hits := map[string]map[string]bool{}
	for _, w := range works {
		for _, t := range w.Titles {
			key := Norm(BaseTitle(t))
			if !want[key] {
				continue
			}
			for _, a := range w.Artists {
				if a.ID == "" || (name != "" && !HasName(a.Names, n)) {
					continue
				}
				if hits[a.ID] == nil {
					hits[a.ID] = map[string]bool{}
				}
				hits[a.ID][key] = true
			}
		}
	}
	best, count, tied := "", 0, false
	for id, h := range hits {
		switch {
		case len(h) > count:
			best, count, tied = id, len(h), false
		case len(h) == count:
			tied = true
		}
	}
	if tied || count < min {
		return "", count
	}
	return best, count
}

// HasName reports whether any of names equals the already normalized name.
func HasName(names []string, normalized string) bool {
	for _, x := range names {
		if Norm(x) == normalized {
			return true
		}
	}
	return false
}

// Quote builds a Lucene phrase.
func Quote(s string) string {
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s) + `"`
}

// AnyOf builds field:("a" OR "b") from titles, without repeats and at most max of them.
func AnyOf(field string, titles []string, max int) string {
	seen := map[string]bool{}
	var parts []string
	for _, t := range titles {
		t = BaseTitle(t)
		k := Norm(t)
		if t == "" || seen[k] {
			continue
		}
		seen[k] = true
		parts = append(parts, Quote(t))
		if len(parts) == max {
			break
		}
	}
	return field + ":(" + strings.Join(parts, " OR ") + ")"
}
