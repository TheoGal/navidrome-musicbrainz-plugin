//go:build wasip1

// MusicBrainz is a Navidrome metadata agent. It matches artists and albums to their MusicBrainz IDs,
// then gets the images and texts that belong to those IDs.
package main

import (
	"encoding/json"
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

// Base URLs are variables so a test build can point them at a local server.
var (
	musicbrainzURL  = "https://musicbrainz.org"
	wikidataURL     = "https://www.wikidata.org"
	wikipediaURL    = "https://%s.wikipedia.org"
	commonsURL      = "https://commons.wikimedia.org"
	fanartURL       = "https://webservice.fanart.tv"
	coverURL        = "https://coverartarchive.org"
	listenbrainzURL = "https://api.listenbrainz.org"
	labsURL         = "https://labs.api.listenbrainz.org"
	discogsURL      = "https://api.discogs.com"
)

// version is set by the build.
var version = "dev"

const (
	siteURL      = "https://musicbrainz.org" // for links shown to the user
	day          = int64(24 * 60 * 60)
	missTTL      = 14 * day // how long "not found" is remembered
	linkTTL      = 60 * day
	slotMs       = 1300 // MusicBrainz allows one request per second, measured on their side
	maxTries     = 5
	maxRetryWait = 3 // seconds
	maxWaitMs    = 6000
	maxTitles    = 15
	imageWidth   = 960 // one of the standard Wikimedia thumbnail sizes
	fanartWidth  = 1000
)

// kind says how a MusicBrainz entity is called there and on Wikidata.
type kind struct{ entity, property string }

var (
	artists = kind{"artist", "P434"}
	albums  = kind{"release-group", "P436"}
)

type agent struct{}

func init() { metadata.Register(&agent{}) }
func main() {}

var (
	_ metadata.ArtistMBIDProvider      = (*agent)(nil)
	_ metadata.ArtistURLProvider       = (*agent)(nil)
	_ metadata.ArtistBiographyProvider = (*agent)(nil)
	_ metadata.ArtistImagesProvider    = (*agent)(nil)
)

func logf(level pdk.LogLevel, format string, args ...any) {
	pdk.Log(level, fmt.Sprintf(format, args...))
}

// --- Agent methods. A nil response with a nil error means "nothing found". ---

func (*agent) GetArtistMBID(in metadata.ArtistMBIDRequest) (*metadata.ArtistMBIDResponse, error) {
	mbid, err := resolve(in.ID, in.Name, "")
	if err != nil || mbid == "" {
		return nil, err
	}
	return &metadata.ArtistMBIDResponse{MBID: mbid}, nil
}

func (*agent) GetArtistURL(in metadata.ArtistRequest) (*metadata.ArtistURLResponse, error) {
	mbid, err := resolve(in.ID, in.Name, in.MBID)
	if err != nil || mbid == "" {
		return nil, err
	}
	return &metadata.ArtistURLResponse{URL: siteURL + "/artist/" + mbid}, nil
}

func (*agent) GetArtistImages(in metadata.ArtistRequest) (*metadata.ArtistImagesResponse, error) {
	mbid, err := resolve(in.ID, in.Name, in.MBID)
	if err != nil {
		return nil, err
	}
	images, err := artistImages(in.Name, mbid)
	if len(images) == 0 {
		more, discogsErr := discogsImage(in.ID, in.Name, mbid)
		if discogsErr != nil {
			err = discogsErr
		}
		images = more
	}
	if len(images) == 0 {
		return nil, err // nil after a real miss, so that only failures are retried
	}
	return &metadata.ArtistImagesResponse{Images: images}, nil
}

// artistImages looks on fanart.tv, then on Wikimedia.
func artistImages(name, mbid string) ([]metadata.ImageInfo, error) {
	if mbid == "" {
		return nil, nil
	}
	images, err := fanartImages(mbid)
	if err != nil {
		logf(pdk.LogWarn, "fanart.tv failed for %s: %v", name, err)
	}
	if len(images) > 0 {
		return images, nil
	}
	img, wdErr := wikidataImage(mbid)
	if wdErr != nil {
		return nil, wdErr
	}
	if img == "" {
		return nil, err
	}
	return []metadata.ImageInfo{{URL: img, Size: imageWidth}}, nil
}

func (*agent) GetArtistBiography(in metadata.ArtistRequest) (*metadata.ArtistBiographyResponse, error) {
	mbid, err := resolve(in.ID, in.Name, in.MBID)
	if err != nil {
		return nil, err
	}
	bio := ""
	if mbid != "" {
		if bio, err = wikipediaText(artists, mbid); err != nil {
			return nil, err
		}
	}
	if bio == "" {
		bio, err = discogsBio(in.ID, in.Name, mbid)
	}
	if err != nil || bio == "" {
		return nil, err
	}
	return &metadata.ArtistBiographyResponse{Biography: bio}, nil
}

// --- Finding the MusicBrainz ID ---

// resolve returns the MusicBrainz ID for an artist: a manual override, the tagged ID, a saved
// match, or a new match, in that order.
func resolve(id, name, tagged string) (string, error) {
	if o := override(name); o != "" {
		return o, nil
	}
	if tagged != "" {
		return tagged, nil
	}
	key, why := "artist:"+id, ""
	mbid, fresh, err := lookup(key, func() (found string, err error) {
		found, why, err = findArtist(id, name)
		return
	})
	if err != nil {
		logf(pdk.LogDebug, "MusicBrainz lookup for %s did not finish: %v", name, err)
		return "", err
	}
	if !fresh {
		return mbid, nil
	}
	if mbid == "" {
		logf(pdk.LogInfo, "No MusicBrainz match for %s: %s", name, why)
		err = host.KVStoreSetWithTTL(key, []byte{}, missTTL)
	} else {
		logf(pdk.LogInfo, "Matched %s to MusicBrainz artist %s (%s)", name, mbid, why)
		err = host.KVStoreSet(key, []byte(mbid))
	}
	if err != nil {
		logf(pdk.LogWarn, "Could not save the match for %s: %v", name, err)
	}
	return mbid, nil
}

var (
	errSaved  = errors.New("saved by a parallel call")
	lookupKey string // the lookup in progress. Every plugin call has its own copy of this
)

// lookup returns the saved value of key, or what find returns for it, with fresh set to true. Navidrome
// asks for the image and biography at once, so another call can save the value while find waits.
func lookup(key string, find func() (string, error)) (value string, fresh bool, err error) {
	if v, ok, err := host.KVStoreGet(key); err == nil && ok {
		return string(v), false, nil
	}
	lookupKey = key
	value, err = find()
	lookupKey = ""
	if errors.Is(err, errSaved) {
		v, _, err := host.KVStoreGet(key)
		return string(v), false, err
	}
	return value, true, err
}

func override(name string) string {
	raw, ok := host.ConfigGet("overrides")
	if !ok || raw == "" {
		return ""
	}
	var list []struct {
		Artist string `json:"artist"`
		MBID   string `json:"mbid"`
	}
	if err := json.Unmarshal([]byte(raw), &list); err != nil {
		logf(pdk.LogWarn, "Cannot read the overrides setting: %v", err)
		return ""
	}
	n := match.Norm(name)
	for _, o := range list {
		if match.Norm(o.Artist) == n {
			return strings.ToLower(strings.TrimSpace(o.MBID))
		}
	}
	return ""
}

func findArtist(id, name string) (mbid, why string, err error) {
	entity, field, kind := "release-group", "releasegroup", "albums"
	titles, songs, err := libraryTitles(id, name)
	if err != nil {
		return "", "", err
	}
	need := 1
	if songs {
		entity, field, kind = "recording", "recording", "songs"
		if len(titles) > 1 {
			need = 2
		}
	}
	if len(titles) == 0 {
		return "", "no albums or songs to compare", nil
	}
	byTitle := match.AnyOf(field, titles, maxTitles)

	// Usual case: the name is spelled the same on MusicBrainz.
	q := match.Quote(name)
	works, err := searchWorks(entity, byTitle+" AND (artist:"+q+" OR artistname:"+q+" OR creditname:"+q+")")
	if err != nil {
		return "", "", err
	}
	if best, n := match.Best(name, titles, works, need); best != "" {
		return best, fmt.Sprintf("%d %s in common", n, kind), nil
	}

	// Otherwise look for artists known by this name through an alias, and check their works.
	ids, err := searchArtists(name)
	if err != nil {
		return "", "", err
	}
	if len(ids) == 0 {
		return "", "nobody there has this name", nil
	}
	works, err = searchWorks(entity, byTitle+" AND arid:("+strings.Join(ids, " OR ")+")")
	if err != nil {
		return "", "", err
	}
	known := map[string]bool{}
	for _, x := range ids {
		known[x] = true
	}
	for i := range works {
		var keep []match.Artist
		for _, a := range works[i].Artists {
			if known[a.ID] {
				keep = append(keep, a)
			}
		}
		works[i].Artists = keep
	}
	best, n := match.Best("", titles, works, need)
	if best == "" {
		return "", fmt.Sprintf("%d with this name, but none clearly has your %s", len(ids), kind), nil
	}
	return best, fmt.Sprintf("by alias, %d %s in common", n, kind), nil
}

type credit struct {
	Name   string   `json:"name"`
	Join   string   `json:"joinphrase"`
	Artist mbArtist `json:"artist"`
}

type mbArtist struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	SortName string `json:"sort-name"`
	Aliases  []struct {
		Name string `json:"name"`
	} `json:"aliases"`
}

func (a mbArtist) names() []string {
	out := []string{a.Name, a.SortName}
	for _, x := range a.Aliases {
		out = append(out, x.Name)
	}
	return out
}

func searchWorks(entity, query string) ([]match.Work, error) {
	type item struct {
		Title    string   `json:"title"`
		Credit   []credit `json:"artist-credit"`
		Releases []struct {
			Title string `json:"title"`
		} `json:"releases"`
	}
	var res struct {
		Groups     []item `json:"release-groups"`
		Recordings []item `json:"recordings"`
	}
	if _, err := musicbrainz(entity, url.Values{"query": {query}, "limit": {"100"}}, &res); err != nil {
		return nil, err
	}
	var works []match.Work
	for _, it := range append(res.Groups, res.Recordings...) {
		w := match.Work{Titles: []string{it.Title}}
		if entity == "release-group" {
			for _, r := range it.Releases {
				w.Titles = append(w.Titles, r.Title)
			}
		}
		for _, c := range it.Credit {
			w.Artists = append(w.Artists, match.Artist{ID: c.Artist.ID, Names: append(c.Artist.names(), c.Name)})
		}
		works = append(works, w)
	}
	return works, nil
}

func searchArtists(name string) ([]string, error) {
	q := match.Quote(name)
	var res struct {
		Artists []mbArtist `json:"artists"`
	}
	params := url.Values{"query": {"artist:" + q + " OR alias:" + q + " OR sortname:" + q}, "limit": {"50"}}
	if _, err := musicbrainz("artist", params, &res); err != nil {
		return nil, err
	}
	var ids []string
	n := match.Norm(name)
	for _, a := range res.Artists {
		if match.HasName(a.names(), n) {
			ids = append(ids, a.ID)
		}
	}
	return ids, nil
}

// --- Navidrome library ---

type libItem struct {
	Title    string `json:"title"`
	Name     string `json:"name"`
	ArtistID string `json:"artistId"`
	Artists  []struct {
		ID string `json:"id"`
	} `json:"artists"`
}

func (it libItem) by(id string) bool {
	if it.ArtistID == id {
		return true
	}
	for _, a := range it.Artists {
		if a.ID == id {
			return true
		}
	}
	return false
}

// subsonic calls Navidrome's own API as an admin, or as any other user the plugin was given.
func subsonic(endpoint string, params url.Values) (*library, error) {
	users, err := host.UsersGetUsers()
	if err != nil {
		return nil, err
	}
	if len(users) == 0 {
		return nil, fmt.Errorf("no user is selected in the plugin settings")
	}
	user := users[0].UserName
	for _, u := range users {
		if u.IsAdmin {
			user = u.UserName
			break
		}
	}
	params.Set("u", user)
	body, err := host.SubsonicAPICall(endpoint + "?" + params.Encode())
	if err != nil {
		return nil, err
	}
	var res library
	return &res, json.Unmarshal([]byte(body), &res)
}

type library struct {
	Response struct {
		Artist struct {
			Album []libItem `json:"album"`
		} `json:"artist"`
		Search struct {
			Song  []libItem `json:"song"`
			Album []struct {
				Name      string `json:"name"`
				Artist    string `json:"artist"`
				SongCount int    `json:"songCount"`
			} `json:"album"`
		} `json:"searchResult3"`
	} `json:"subsonic-response"`
}

// libraryTitles returns the artist's album titles, or song titles when it has no album of its own.
func libraryTitles(id, name string) (titles []string, songs bool, err error) {
	res, err := subsonic("getArtist", url.Values{"id": {id}})
	if err != nil {
		return nil, false, err
	}
	for _, a := range res.Response.Artist.Album {
		if a.by(id) {
			t := a.Name
			if t == "" {
				t = a.Title
			}
			titles = append(titles, t)
		}
	}
	if len(titles) > 0 {
		return titles, false, nil
	}
	res, err = subsonic("search3", url.Values{"query": {name}, "songCount": {"100"}, "albumCount": {"0"}, "artistCount": {"0"}})
	if err != nil {
		return nil, false, err
	}
	for _, s := range res.Response.Search.Song {
		if s.by(id) {
			titles = append(titles, s.Title)
		}
	}
	return titles, true, nil
}

// --- Image and biography sources ---

func fanartImages(mbid string) ([]metadata.ImageInfo, error) {
	apiKey, _ := host.ConfigGet("fanart_api_key")
	apiKey = strings.TrimSpace(apiKey)
	if apiKey == "" {
		return nil, nil
	}
	var res struct {
		Thumbs []struct {
			URL   string `json:"url"`
			Likes string `json:"likes"`
		} `json:"artistthumb"`
	}
	found, err := getJSON(fanartURL+"/v3/music/"+mbid+"?api_key="+url.QueryEscape(apiKey), &res)
	if err != nil || !found {
		return nil, err
	}
	best, likes := "", -1
	for _, t := range res.Thumbs {
		n, _ := strconv.Atoi(t.Likes)
		if t.URL != "" && n > likes {
			best, likes = t.URL, n
		}
	}
	if best == "" {
		return nil, nil
	}
	return []metadata.ImageInfo{{URL: best, Size: fanartWidth}}, nil
}

// musicbrainzLinks returns the links of one type on a MusicBrainz page.
func musicbrainzLinks(k kind, mbid, linkType string) ([]string, error) {
	var res struct {
		Relations []struct {
			Type string `json:"type"`
			URL  struct {
				Resource string `json:"resource"`
			} `json:"url"`
		} `json:"relations"`
	}
	if _, err := musicbrainz(k.entity+"/"+mbid, url.Values{"inc": {"url-rels"}}, &res); err != nil {
		return nil, err
	}
	var links []string
	for _, r := range res.Relations {
		if r.Type == linkType {
			links = append(links, r.URL.Resource)
		}
	}
	return links, nil
}

// wikidataID finds the Wikidata item for a MusicBrainz artist or album, first from Wikidata's own
// MusicBrainz ID property, then from the links on the MusicBrainz page.
func wikidataID(k kind, mbid string) (string, error) {
	key := "wikidata:" + mbid
	qid, fresh, err := lookup(key, func() (string, error) { return findWikidata(k, mbid) })
	if err != nil || !fresh {
		return qid, err
	}
	ttl := linkTTL
	if qid == "" {
		ttl = missTTL
	}
	if err := host.KVStoreSetWithTTL(key, []byte(qid), ttl); err != nil {
		logf(pdk.LogWarn, "Could not save the Wikidata link: %v", err)
	}
	return qid, nil
}

func findWikidata(k kind, mbid string) (string, error) {
	var res struct {
		Query struct {
			Search []struct {
				Title string `json:"title"`
			} `json:"search"`
		} `json:"query"`
	}
	params := url.Values{"action": {"query"}, "list": {"search"}, "srlimit": {"1"}, "format": {"json"},
		"srsearch": {"haswbstatement:" + k.property + "=" + mbid}}
	if _, err := getJSON(wikidataURL+"/w/api.php?"+params.Encode(), &res); err != nil {
		return "", err
	}
	if len(res.Query.Search) > 0 {
		return res.Query.Search[0].Title, nil
	}
	links, err := musicbrainzLinks(k, mbid, "wikidata")
	if err != nil || len(links) == 0 {
		return "", err
	}
	return links[0][strings.LastIndexByte(links[0], '/')+1:], nil
}

func wikidataImage(mbid string) (string, error) {
	qid, err := wikidataID(artists, mbid)
	if err != nil || qid == "" {
		return "", err
	}
	var res struct {
		Claims map[string][]struct {
			Rank string `json:"rank"`
			Snak struct {
				Data struct {
					Value string `json:"value"`
				} `json:"datavalue"`
			} `json:"mainsnak"`
		} `json:"claims"`
	}
	params := url.Values{"action": {"wbgetclaims"}, "entity": {qid}, "property": {"P18"}, "format": {"json"}}
	if _, err := getJSON(wikidataURL+"/w/api.php?"+params.Encode(), &res); err != nil {
		return "", err
	}
	file := ""
	for _, c := range res.Claims["P18"] {
		v := c.Snak.Data.Value
		if v == "" || c.Rank == "deprecated" {
			continue
		}
		if file == "" || c.Rank == "preferred" {
			file = v
		}
		if c.Rank == "preferred" {
			break
		}
	}
	if file == "" {
		return "", nil
	}
	return commonsURL + "/wiki/Special:FilePath/" + url.PathEscape(file) + "?width=" + strconv.Itoa(imageWidth), nil
}

// wikipediaText returns the introduction of the Wikipedia page about a MusicBrainz artist or album.
func wikipediaText(k kind, mbid string) (string, error) {
	qid, err := wikidataID(k, mbid)
	if err != nil || qid == "" {
		return "", err
	}
	setting, _ := host.ConfigGet("languages")
	var langs, sites []string
	for _, l := range strings.Split(setting, ",") {
		if l = strings.ToLower(strings.TrimSpace(l)); l != "" {
			langs = append(langs, l)
			sites = append(sites, strings.ReplaceAll(l, "-", "_")+"wiki")
		}
	}
	if len(langs) == 0 {
		langs, sites = []string{"en"}, []string{"enwiki"}
	}
	var res struct {
		Entities map[string]struct {
			Sitelinks map[string]struct {
				Title string `json:"title"`
			} `json:"sitelinks"`
		} `json:"entities"`
	}
	params := url.Values{"action": {"wbgetentities"}, "ids": {qid}, "props": {"sitelinks"},
		"sitefilter": {strings.Join(sites, "|")}, "format": {"json"}}
	if _, err := getJSON(wikidataURL+"/w/api.php?"+params.Encode(), &res); err != nil {
		return "", err
	}
	links := map[string]string{}
	for _, e := range res.Entities { // a merged item can come back under its new ID
		for site, l := range e.Sitelinks {
			links[site] = l.Title
		}
	}
	for i, lang := range langs {
		title := links[sites[i]]
		if title == "" {
			continue
		}
		var page struct {
			Query struct {
				Pages []struct {
					Extract string `json:"extract"`
				} `json:"pages"`
			} `json:"query"`
		}
		params := url.Values{"action": {"query"}, "prop": {"extracts"}, "exintro": {"1"}, "explaintext": {"1"},
			"redirects": {"1"}, "titles": {title}, "format": {"json"}, "formatversion": {"2"}}
		base := strings.ReplaceAll(wikipediaURL, "%s", lang)
		if _, err := getJSON(base+"/w/api.php?"+params.Encode(), &page); err != nil {
			return "", err
		}
		for _, p := range page.Query.Pages {
			if t := text.Wikipedia(p.Extract, base, title); t != "" {
				return t, nil
			}
		}
	}
	return "", nil
}

// --- HTTP ---

func musicbrainz(path string, params url.Values, out any) (bool, error) {
	params.Set("fmt", "json")
	address := musicbrainzURL + "/ws/2/" + path + "?" + params.Encode()
	for try := 1; ; try++ {
		waited, err := waitForSlot()
		if err != nil {
			return false, err
		}
		if waited && lookupKey != "" {
			if saved, _ := host.KVStoreHas(lookupKey); saved {
				return false, errSaved
			}
		}
		found, err := getJSON(address, out)
		secs := retrySeconds(err)
		if secs == 0 {
			return found, err
		}
		if try == maxTries || secs > maxRetryWait {
			logf(pdk.LogWarn, "MusicBrainz is busy, this lookup will be tried again later")
			return false, retryLater(max(secs, 15))
		}
		// It often refuses a single request and takes the next one. Parallel calls wait as well.
		next, _, _ := host.CacheGetInt("mb-slot")
		if err := host.CacheSetInt("mb-slot", max(next, time.Now().UnixMilli()+secs*1000+200), 60); err != nil {
			return false, err
		}
	}
}

// waitForSlot keeps requests to MusicBrainz at least slotMs apart, across parallel plugin calls.
// Navidrome gives plugins a real clock but a sleep that returns at once, so it has to poll the clock.
func waitForSlot() (waited bool, err error) {
	now := time.Now().UnixMilli()
	next, _, _ := host.CacheGetInt("mb-slot")
	if next < now {
		next = now
	}
	if wait := next - now; wait > maxWaitMs {
		return false, retryLater(wait/1000 + 1)
	}
	if err := host.CacheSetInt("mb-slot", next+slotMs, 60); err != nil {
		return false, err
	}
	for time.Now().UnixMilli() < next {
	}
	return next > now, nil
}

// retrySeconds returns the wait that a "retry later" error asks for, or 0 for any other error.
func retrySeconds(err error) int64 {
	var secs int64
	if err != nil {
		_, _ = fmt.Sscanf(err.Error(), "agent(retry_later:%d)", &secs)
	}
	return secs
}

func retryLater(seconds int64) error {
	return metadata.MetadataAgentError(fmt.Sprintf("agent(retry_later:%d)", seconds))
}

// getJSON reports false for a 404. Throttling becomes "retry later", anything else unexpected an error.
func getJSON(address string, out any) (bool, error) {
	where := address
	if u, err := url.Parse(address); err == nil {
		where = u.Host // never log the full address, it can hold an API key
	}
	headers := map[string]string{"User-Agent": "NavidromeMusicBrainz/" + version + " (https://github.com/TheoGal/navidrome-musicbrainz-plugin)", "Accept": "application/json"}
	timeout := int32(8000)
	if strings.HasPrefix(address, listenbrainzURL+"/") || strings.HasPrefix(address, labsURL+"/") {
		timeout = 20000 // often slow
		if t := listenbrainzToken(); t != "" {
			headers["Authorization"] = "Token " + t
		}
	}
	if strings.HasPrefix(address, discogsURL+"/") {
		headers["Authorization"] = "Discogs token=" + discogsToken()
	}
	resp, err := host.HTTPSend(host.HTTPRequest{Method: "GET", URL: address, TimeoutMs: timeout, Headers: headers})
	if err != nil {
		return false, fmt.Errorf("%s: request failed", where)
	}
	switch resp.StatusCode {
	case 200:
		if err := json.Unmarshal(resp.Body, out); err != nil {
			return false, fmt.Errorf("%s: unreadable answer: %w", where, err)
		}
		return true, nil
	case 404:
		return false, nil
	case 401:
		if strings.HasPrefix(address, discogsURL+"/") {
			return false, errDiscogsToken
		}
	case 429, 503:
		// "Retry later" pauses the whole agent, which only makes sense for the sites everything needs.
		if !strings.HasPrefix(address, musicbrainzURL+"/ws/") && !strings.HasPrefix(address, wikidataURL) {
			break
		}
		secs := int64(30)
		for k, v := range resp.Headers {
			if strings.EqualFold(k, "Retry-After") {
				if n, err := strconv.ParseInt(v, 10, 64); err == nil && n > 0 {
					secs = n
				}
			}
		}
		return false, retryLater(secs)
	}
	return false, fmt.Errorf("%s: HTTP %d", where, resp.StatusCode)
}
