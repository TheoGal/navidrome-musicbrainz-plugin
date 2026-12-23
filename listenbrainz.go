//go:build wasip1

package main

import (
	"net/url"
	"strings"

	"github.com/navidrome/navidrome/plugins/pdk/go/host"
	"github.com/navidrome/navidrome/plugins/pdk/go/metadata"
	"github.com/navidrome/navidrome/plugins/pdk/go/pdk"
	"github.com/navidrome/navidrome/plugins/pdk/go/types"
)

var (
	_ metadata.ArtistTopSongsProvider = (*agent)(nil)
	_ metadata.SimilarArtistsProvider = (*agent)(nil)
)

// similarAlgorithm is the one Navidrome's own ListenBrainz agent uses by default.
const similarAlgorithm = "session_based_days_9000_session_300_contribution_5_threshold_15_limit_50_skip_30"

func listenbrainzToken() string {
	t, _ := host.ConfigGet("listenbrainz_token")
	return strings.TrimSpace(t)
}

func (*agent) GetArtistTopSongs(in metadata.TopSongsRequest) (*metadata.TopSongsResponse, error) {
	if listenbrainzToken() == "" {
		logf(pdk.LogInfo, "Top songs for %s skipped: ListenBrainz needs a token, see the plugin settings", in.Name)
		return nil, nil
	}
	mbid, err := resolve(in.ID, in.Name, in.MBID)
	if err != nil || mbid == "" {
		return nil, err
	}
	var res []struct {
		Name    string  `json:"recording_name"`
		MBID    string  `json:"recording_mbid"`
		Artist  string  `json:"artist_name"`
		Album   string  `json:"release_name"`
		AlbumID string  `json:"release_mbid"`
		Length  float32 `json:"length"`
	}
	if _, err := getJSON(listenbrainzURL+"/1/popularity/top-recordings-for-artist/"+mbid, &res); err != nil {
		logf(pdk.LogWarn, "Top songs for %s failed: %v", in.Name, err)
		return nil, err
	}
	var songs []types.SongRef
	for _, r := range res {
		if len(songs) == int(in.Count) {
			break
		}
		songs = append(songs, types.SongRef{Name: r.Name, MBID: r.MBID, Artists: []types.ArtistRef{{Name: r.Artist}},
			Album: r.Album, AlbumMBID: r.AlbumID, Duration: r.Length / 1000})
	}
	if len(songs) == 0 {
		return nil, nil
	}
	return &metadata.TopSongsResponse{Songs: songs}, nil
}

func (*agent) GetSimilarArtists(in metadata.SimilarArtistsRequest) (*metadata.SimilarArtistsResponse, error) {
	mbid, err := resolve(in.ID, in.Name, in.MBID)
	if err != nil || mbid == "" {
		return nil, err
	}
	var res []struct {
		MBID string `json:"artist_mbid"`
		Name string `json:"name"`
	}
	params := url.Values{"artist_mbids": {mbid}, "algorithm": {similarAlgorithm}}
	if _, err := getJSON(labsURL+"/similar-artists/json?"+params.Encode(), &res); err != nil {
		logf(pdk.LogWarn, "Similar artists for %s failed: %v", in.Name, err)
		return nil, err
	}
	var artists []types.ArtistRef
	for _, a := range res {
		if len(artists) == int(in.Limit) {
			break
		}
		if a.MBID != mbid {
			artists = append(artists, types.ArtistRef{Name: a.Name, MBID: a.MBID})
		}
	}
	if len(artists) == 0 {
		return nil, nil
	}
	return &metadata.SimilarArtistsResponse{Artists: artists}, nil
}
