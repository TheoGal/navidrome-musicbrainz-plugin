package text

import (
	"html"
	"regexp"
	"strings"
)

var (
	namedRef   = regexp.MustCompile(`\[(?:a|l)=([^\]]+)\]`)
	artistRef  = regexp.MustCompile(`\[a(\d+)\]`)
	anyRef     = regexp.MustCompile(`\[[almrg]=?\d+\]`)
	formatting = regexp.MustCompile(`(?i)\[/?(?:b|i|u|s|url|img|quote)(?:=[^\]]*)?\]`)
	number     = regexp.MustCompile(` \(\d+\)`)
	sentence   = regexp.MustCompile(`[^.!?]*(?:[.!?]+(?:\s+|$)|$)`)
)

// ArtistRefs lists the IDs of the artists that a Discogs profile mentions by number only.
func ArtistRefs(profile string) []string {
	var ids []string
	seen := map[string]bool{}
	for _, m := range artistRef.FindAllStringSubmatch(profile, -1) {
		if !seen[m[1]] {
			seen[m[1]] = true
			ids = append(ids, m[1])
		}
	}
	return ids
}

// Discogs returns a Discogs profile as HTML with a credit, or "" when there is no text. names maps
// artist IDs to names. A sentence that mentions something without a known name is left out.
func Discogs(profile, page string, names map[string]string) string {
	profile = namedRef.ReplaceAllStringFunc(profile, func(m string) string {
		name := namedRef.FindStringSubmatch(m)[1]
		if strings.Trim(name, "0123456789") == "" {
			return m // an ID, handled below
		}
		return number.ReplaceAllString(name, "")
	})
	profile = artistRef.ReplaceAllStringFunc(profile, func(m string) string {
		if n := names[artistRef.FindStringSubmatch(m)[1]]; n != "" {
			return n
		}
		return m
	})
	profile = formatting.ReplaceAllString(profile, "")
	var paragraphs []string
	for _, line := range strings.Split(profile, "\n") {
		if anyRef.MatchString(line) {
			var keep strings.Builder
			for _, s := range sentence.FindAllString(line, -1) {
				if !anyRef.MatchString(s) {
					keep.WriteString(s)
				}
			}
			line = keep.String()
		}
		if line = strings.TrimSpace(line); line != "" {
			paragraphs = append(paragraphs, html.EscapeString(line))
		}
	}
	if len(paragraphs) == 0 {
		return ""
	}
	return strings.Join(paragraphs, "<br/><br/>") +
		`<br/><br/>Data provided by <a href="` + html.EscapeString(page) + `">Discogs</a>.`
}
