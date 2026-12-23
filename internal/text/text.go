// Package text turns Wikipedia introductions into what Navidrome shows as a biography.
package text

import (
	"html"
	"net/url"
	"strings"
)

// Wikipedia returns the introduction as HTML, with the credit that its license asks for.
// It returns "" when there is no text.
func Wikipedia(extract, site, title string) string {
	var paragraphs []string
	for _, p := range strings.Split(extract, "\n") {
		if p = strings.TrimSpace(p); p != "" {
			paragraphs = append(paragraphs, html.EscapeString(p))
		}
	}
	if len(paragraphs) == 0 {
		return ""
	}
	page := site + "/wiki/" + url.PathEscape(strings.ReplaceAll(title, " ", "_"))
	return strings.Join(paragraphs, "<br/><br/>") +
		`<br/><br/>Source: <a href="` + html.EscapeString(page) + `">Wikipedia</a> (CC BY-SA 4.0)`
}
