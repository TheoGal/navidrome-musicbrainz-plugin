//go:build wasip1

package main

import (
	"fmt"
	"hash/fnv"
	"net/url"
	"strings"

	"github.com/TheoGal/navidrome-musicbrainz-plugin/internal/match"

	"github.com/navidrome/navidrome/plugins/pdk/go/host"
	"github.com/navidrome/navidrome/plugins/pdk/go/metadata"
	"github.com/navidrome/navidrome/plugins/pdk/go/pdk"
)

var (
	_ metadata.AlbumInfoProvider   = (*agent)(nil)
	_ metadata.AlbumImagesProvider = (*agent)(nil)
)

func (*agent) GetAlbumInfo(in metadata.AlbumRequest) (*metadata.AlbumInfoResponse, error) {
	group, err := resolveAlbum(in.Name, in.Artist, in.MBID)
	if err != nil || group == "" {
		return nil, err
	}
	out := &metadata.AlbumInfoResponse{Name: in.Name, MBID: in.MBID, URL: siteURL + "/release-group/" + group}
	if in.MBID != "" {
		out.URL = siteURL + "/release/" + in.MBID
	}
	out.Description, err = wikipediaText(albums, group)
	if err != nil {
		return nil, err // retried later, instead of saving an album without its description
	}
	return out, nil
}

func (*agent) GetAlbumImages(in metadata.AlbumRequest) (*metadata.AlbumImagesResponse, error) {
	if in.MBID != "" { // the exact edition, when the files are tagged with it
		images, err := coverArt("release/" + in.MBID)
		if err != nil {
			return nil, err
		}
		if len(images) > 0 {
			return &metadata.AlbumImagesResponse{Images: images}, nil
		}
	}
	group, err := resolveAlbum(in.Name, in.Artist, in.MBID)
	if err != nil {
		return nil, err
	}
	var images []metadata.ImageInfo
	if group != "" {
		images, err = coverArt("release-group/" + group)
	}
	if len(images) == 0 {
		more, discogsErr := discogsCover(in.Name, in.Artist)
		if discogsErr != nil {
			err = discogsErr
		}
		images = more
	}
	if len(images) == 0 {
		return nil, err
	}
	return &metadata.AlbumImagesResponse{Images: images}, nil
}

// resolveAlbum returns the MusicBrainz release group of an album, from its tagged release ID, a
// saved match or a search.
func resolveAlbum(name, artist, release string) (string, error) {
	h := fnv.New64a()
	h.Write([]byte(match.Norm(artist) + "\x00" + match.Norm(name)))
	key := fmt.Sprintf("album:%x", h.Sum64())
	if release != "" {
		key = "release:" + release
	}
	why := ""
	group, fresh, err := lookup(key, func() (found string, err error) {
		if release != "" {
			why = "from its tagged release ID"
			if found, err = groupOfRelease(release); err != nil || found != "" {
				return
			}
		}
		found, why, err = findAlbum(name, artist)
		return
	})
	if err != nil {
		logf(pdk.LogDebug, "MusicBrainz lookup for album %s by %s did not finish: %v", name, artist, err)
		return "", err
	}
	if !fresh {
		return group, nil
	}
	if group == "" {
		logf(pdk.LogInfo, "No MusicBrainz match for album %s by %s: %s", name, artist, why)
		err = host.KVStoreSetWithTTL(key, []byte{}, missTTL)
	} else {
		logf(pdk.LogInfo, "Matched album %s by %s to MusicBrainz release group %s (%s)", name, artist, group, why)
		err = host.KVStoreSet(key, []byte(group))
	}
	if err != nil {
		logf(pdk.LogWarn, "Could not save the match for album %s: %v", name, err)
	}
	return group, nil
}

func groupOfRelease(release string) (string, error) {
	var res struct {
		Group struct {
			ID string `json:"id"`
		} `json:"release-group"`
	}
	_, err := musicbrainz("release/"+release, url.Values{"inc": {"release-groups"}}, &res)
	return res.Group.ID, err
}

func findAlbum(name, artist string) (group, why string, err error) {
	short, _ := match.AlbumTitle(name)
	title := "(releasegroup:" + match.Quote(short) + " OR release:" + match.Quote(name) + ")"

	var who []string
	if o := override(artist); o != "" {
		who = []string{"arid:" + o}
	} else {
		q := match.Quote(artist)
		who = []string{"artist:" + q, "artistname:" + q, "creditname:" + q}
		for _, w := range strings.Fields(match.CreditKey(artist)) { // for credits joined in another way
			who = append(who, "artist:"+match.Quote(w))
		}
	}
	groups, err := searchGroups(title + " AND (" + strings.Join(who, " OR ") + ")")
	if err != nil {
		return "", "", err
	}
	byName := artist
	if strings.HasPrefix(who[0], "arid:") {
		byName = "" // the search was already limited to the right artist
	}
	found := match.Candidates(name, byName, groups)

	if len(found) == 0 && byName != "" { // the artist may be known there by another name
		ids, err := searchArtists(artist)
		if err != nil {
			return "", "", err
		}
		if len(ids) > 0 {
			groups, err = searchGroups(title + " AND arid:(" + strings.Join(ids, " OR ") + ")")
			if err != nil {
				return "", "", err
			}
			found = match.Candidates(name, "", groups)
		}
	}
	switch len(found) {
	case 0:
		return "", "no album there with this title and artist", nil
	case 1:
		return found[0].ID, "title and artist", nil
	}
	songs, err := songCount(name, artist)
	if err != nil {
		return "", "", err
	}
	if id := match.Pick(name, found, songs); id != "" {
		return id, fmt.Sprintf("best of %d with this title", len(found)), nil
	}
	return "", fmt.Sprintf("%d with this title, and no way to tell them apart", len(found)), nil
}

func searchGroups(query string) ([]match.Group, error) {
	var res struct {
		Groups []struct {
			ID        string   `json:"id"`
			Title     string   `json:"title"`
			Type      string   `json:"primary-type"`
			Secondary []string `json:"secondary-types"`
			Credit    []credit `json:"artist-credit"`
			Releases  []struct {
				Title string `json:"title"`
			} `json:"releases"`
		} `json:"release-groups"`
	}
	if _, err := musicbrainz("release-group", url.Values{"query": {query}, "limit": {"100"}}, &res); err != nil {
		return nil, err
	}
	var out []match.Group
	for _, r := range res.Groups {
		g := match.Group{ID: r.ID, Title: r.Title, Type: r.Type, Secondary: len(r.Secondary)}
		for _, x := range r.Releases {
			g.Editions = append(g.Editions, x.Title)
		}
		for _, c := range r.Credit {
			name := c.Name
			if name == "" {
				name = c.Artist.Name
			}
			g.Credit += name + c.Join + " "
			g.Artists = append(g.Artists, match.Artist{ID: c.Artist.ID, Names: append(c.Artist.names(), c.Name)})
		}
		out = append(out, g)
	}
	return out, nil
}

// songCount returns how many songs the library has for an album, 0 when it can't tell.
func songCount(name, artist string) (int, error) {
	res, err := subsonic("search3", url.Values{"query": {name}, "albumCount": {"50"}, "songCount": {"0"}, "artistCount": {"0"}})
	if err != nil {
		return 0, err
	}
	n, a := match.Norm(name), match.CreditKey(artist)
	for _, x := range res.Response.Search.Album {
		if match.Norm(x.Name) == n && match.CreditKey(x.Artist) == a {
			return x.SongCount, nil
		}
	}
	return 0, nil
}

// coverArt returns the front cover from the Cover Art Archive.
func coverArt(path string) ([]metadata.ImageInfo, error) {
	var res struct {
		Images []struct {
			Front  bool              `json:"front"`
			Image  string            `json:"image"`
			Thumbs map[string]string `json:"thumbnails"`
		} `json:"images"`
	}
	if _, err := getJSON(coverURL+"/"+path, &res); err != nil {
		return nil, err
	}
	for _, img := range res.Images {
		if !img.Front {
			continue
		}
		var out []metadata.ImageInfo
		for _, s := range []struct {
			key  string
			size int32
		}{{"1200", 1200}, {"500", 500}, {"250", 250}} {
			if u := img.Thumbs[s.key]; u != "" {
				out = append(out, metadata.ImageInfo{URL: secure(u), Size: s.size})
			}
		}
		if len(out) == 0 && img.Image != "" {
			out = append(out, metadata.ImageInfo{URL: secure(img.Image)})
		}
		return out, nil
	}
	return nil, nil
}

func secure(u string) string {
	if rest, ok := strings.CutPrefix(u, "http://coverartarchive.org/"); ok {
		return "https://coverartarchive.org/" + rest
	}
	return u
}
