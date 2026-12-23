//go:build wasip1

package main

import (
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/TheoGal/navidrome-musicbrainz-plugin/internal/match"
	"github.com/TheoGal/navidrome-musicbrainz-plugin/internal/text"

	"github.com/navidrome/navidrome/plugins/pdk/go/host"
	"github.com/navidrome/navidrome/plugins/pdk/go/metadata"
	"github.com/navidrome/navidrome/plugins/pdk/go/pdk"
)

const (
	discogsPerMinute = 50 // the limit is 60
	discogsAlbums    = 3  // how many albums are searched to recognize an artist
	discogsNames     = 3  // how many names mentioned in a profile are looked up
)

var errDiscogsToken = errors.New("Discogs rejected the token")

// withoutToken turns a rejected token into "nothing found". As an error it would make Navidrome
// pause all images of this plugin, not only those from Discogs.
func withoutToken(err error) error {
	if errors.Is(err, errDiscogsToken) {
		logf(pdk.LogWarn, "%v, check it in the plugin settings", err)
		return nil
	}
	return err
}

func discogsToken() string {
	t, _ := host.ConfigGet("discogs_token")
	return strings.TrimSpace(t)
}

// discogs reads from the Discogs API, and asks to be retried when this minute's requests are used up.
func discogs(path string, params url.Values, out any) (bool, error) {
	now := time.Now().Unix()
	key := fmt.Sprintf("discogs:%d", now/60)
	used, _, _ := host.CacheGetInt(key)
	if used >= discogsPerMinute {
		return false, retryLater(60 - now%60)
	}
	if err := host.CacheSetInt(key, used+1, 120); err != nil {
		return false, err
	}
	if len(params) > 0 {
		path += "?" + params.Encode()
	}
	return getJSON(discogsURL+path, out)
}

type discogsArtist struct {
	ID      int64  `json:"id"`
	Name    string `json:"name"`
	Profile string `json:"profile"`
	Images  []struct {
		Type  string `json:"type"`
		URL   string `json:"uri"`
		Width int32  `json:"width"`
	} `json:"images"`
	Aliases []discogsRef `json:"aliases"`
	Members []discogsRef `json:"members"`
	Groups  []discogsRef `json:"groups"`
}

type discogsRef struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
	ANV  string `json:"anv"`
}

// discogsPage returns the Discogs data of an artist, or nil when there is none or no token is set.
func discogsPage(id, name, mbid string) (*discogsArtist, error) {
	if discogsToken() == "" {
		return nil, nil
	}
	did, err := discogsID(id, name, mbid)
	if err != nil || did == "" {
		return nil, withoutToken(err)
	}
	var a discogsArtist
	found, err := discogs("/artists/"+did, nil, &a)
	if err != nil || !found {
		return nil, withoutToken(err)
	}
	return &a, nil
}

// discogsID finds the Discogs artist from the link on the MusicBrainz page, or by comparing albums
// for an artist that isn't on MusicBrainz.
func discogsID(id, name, mbid string) (string, error) {
	key := "discogs:" + mbid
	if mbid == "" {
		key = "discogs-artist:" + id
	}
	if v, ok, err := host.KVStoreGet(key); err == nil && ok {
		return string(v), nil
	}
	var did string
	var err error
	if mbid != "" {
		did, err = discogsLink(mbid)
	} else {
		did, err = discogsMatch(id, name)
	}
	if err != nil {
		return "", err
	}
	ttl := linkTTL
	if did == "" {
		ttl = missTTL
		logf(pdk.LogInfo, "No Discogs match for %s", name)
	} else {
		logf(pdk.LogInfo, "Matched %s to Discogs artist %s", name, did)
	}
	if err := host.KVStoreSetWithTTL(key, []byte(did), ttl); err != nil {
		logf(pdk.LogWarn, "Could not save the Discogs match: %v", err)
	}
	return did, nil
}

func discogsLink(mbid string) (string, error) {
	links, err := musicbrainzLinks(artists, mbid, "discogs")
	if err != nil {
		return "", err
	}
	for _, l := range links {
		_, id, ok := strings.Cut(l, "/artist/")
		id, _, _ = strings.Cut(id, "-")
		if _, err := strconv.ParseInt(id, 10, 64); ok && err == nil {
			return id, nil
		}
	}
	return "", nil
}

type discogsResult struct {
	ID    int64  `json:"id"`
	Title string `json:"title"`
	Cover string `json:"cover_image"`
}

func discogsSearch(artist, album string) ([]discogsResult, error) {
	title, _ := match.AlbumTitle(album)
	var res struct {
		Results []discogsResult `json:"results"`
	}
	_, err := discogs("/database/search", url.Values{"type": {"release"}, "artist": {artist},
		"release_title": {title}, "per_page": {"50"}}, &res)
	return res.Results, err
}

func discogsMatch(id, name string) (string, error) {
	titles, songs, err := libraryTitles(id, name)
	if err != nil || songs {
		return "", err
	}
	albums := map[string]int{}
	release := map[string]int64{}
	best := ""
	for i, t := range titles {
		if i == discogsAlbums {
			break
		}
		results, err := discogsSearch(name, t)
		if err != nil {
			return "", err
		}
		seen := map[string]bool{}
		for _, r := range results {
			if credit, ok := match.DiscogsRelease(r.Title, name, t); ok && !seen[credit] {
				seen[credit] = true
				albums[credit]++
				release[credit] = r.ID
			}
		}
		top, tied := 0, false
		for credit, n := range albums {
			if n > top {
				best, top, tied = credit, n, false
			} else if n == top {
				tied = true
			}
		}
		if tied {
			best = "" // two artists with this name, the next album may tell
		}
		if best != "" {
			break
		}
	}
	if best == "" {
		return "", nil
	}
	var res struct {
		Artists []discogsRef `json:"artists"`
	}
	if _, err := discogs(fmt.Sprintf("/releases/%d", release[best]), nil, &res); err != nil {
		return "", err
	}
	n := match.Norm(name)
	for _, a := range res.Artists {
		if match.HasName([]string{match.DiscogsName(a.Name), match.DiscogsName(a.ANV)}, n) {
			return strconv.FormatInt(a.ID, 10), nil
		}
	}
	return "", nil // a joint credit, not one artist
}

func discogsImage(id, name, mbid string) ([]metadata.ImageInfo, error) {
	a, err := discogsPage(id, name, mbid)
	if err != nil || a == nil {
		return nil, err
	}
	var out []metadata.ImageInfo
	for _, img := range a.Images {
		if img.URL == "" {
			continue
		}
		info := metadata.ImageInfo{URL: img.URL, Size: img.Width}
		if img.Type == "primary" {
			return []metadata.ImageInfo{info}, nil
		}
		if out == nil {
			out = []metadata.ImageInfo{info}
		}
	}
	return out, nil
}

func discogsBio(id, name, mbid string) (string, error) {
	a, err := discogsPage(id, name, mbid)
	if err != nil || a == nil || a.Profile == "" {
		return "", err
	}
	names := map[string]string{}
	for _, refs := range [][]discogsRef{a.Aliases, a.Members, a.Groups} {
		for _, r := range refs {
			names[strconv.FormatInt(r.ID, 10)] = match.DiscogsName(r.Name)
		}
	}
	lookups := 0
	for _, ref := range text.ArtistRefs(a.Profile) {
		if names[ref] != "" || lookups == discogsNames {
			continue
		}
		lookups++
		var other discogsRef
		if _, err := discogs("/artists/"+ref, nil, &other); err != nil {
			return "", err
		}
		names[ref] = match.DiscogsName(other.Name)
	}
	return text.Discogs(a.Profile, fmt.Sprintf("https://www.discogs.com/artist/%d", a.ID), names), nil
}

// discogsCover returns the cover of a release with exactly this title and artist.
func discogsCover(album, artist string) ([]metadata.ImageInfo, error) {
	if discogsToken() == "" {
		return nil, nil
	}
	results, err := discogsSearch(artist, album)
	if err != nil {
		return nil, withoutToken(err)
	}
	for _, r := range results {
		if r.Cover == "" || strings.Contains(r.Cover, "spacer.gif") {
			continue
		}
		if _, ok := match.DiscogsRelease(r.Title, artist, album); ok {
			return []metadata.ImageInfo{{URL: r.Cover, Size: 600}}, nil
		}
	}
	return nil, nil
}
