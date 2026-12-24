package subsonic

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
)

// maxResponseBytes caps how much of a response body we read, so a misbehaving
// server cannot exhaust memory. Subsonic metadata responses are small.
const maxResponseBytes = 16 << 20

type subsonicError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

// get performs a GET against the Subsonic REST API and decodes the JSON body
// into target. Subsonic-level failures (wrong credentials, unknown ids) are
// commonly returned as HTTP 200 with status="failed" and an error object in
// the envelope, so the HTTP status code alone cannot be trusted: the envelope
// is checked on every response.
func (c *Client) get(endpoint string, params url.Values, target interface{}) error {
	req, err := http.NewRequest("GET", fmt.Sprintf("%s/rest/%s?%s", c.BaseURL, endpoint, params.Encode()), nil)
	if err != nil {
		return fmt.Errorf("create request: %w", err)
	}

	resp, err := c.HttpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
	if err != nil {
		return fmt.Errorf("read response: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("unexpected status %d: %s", resp.StatusCode, responseSnippet(body))
	}

	var envelope struct {
		SubsonicResponse struct {
			Status string         `json:"status"`
			Error  *subsonicError `json:"error"`
		} `json:"subsonic-response"`
	}
	if err := json.Unmarshal(body, &envelope); err != nil {
		return fmt.Errorf("decode response: %w", err)
	}
	if e := envelope.SubsonicResponse.Error; e != nil {
		return fmt.Errorf("server error %d: %s", e.Code, e.Message)
	}
	if envelope.SubsonicResponse.Status == "failed" {
		return fmt.Errorf("server reported failure without detail")
	}
	if envelope.SubsonicResponse.Status != "ok" {
		return fmt.Errorf("unexpected response status %q", envelope.SubsonicResponse.Status)
	}
	return json.Unmarshal(body, target)
}

// responseSnippet truncates a response body for error messages.
func responseSnippet(b []byte) string {
	const max = 512
	if len(b) > max {
		return string(b[:max]) + "..."
	}
	return string(b)
}

func (c *Client) GetServerInfo() error {
	params, err := c.buildParams(map[string]string{})
	if err != nil {
		return fmt.Errorf("build params: %w", err)
	}
	var result struct{}
	return c.get("ping.view", params, &result)
}

func (c *Client) SearchSongs(query string, count int) ([]Song, error) {
	if count <= 0 {
		count = 50
	}
	params, err := c.buildParams(map[string]string{
		"query":     query,
		"songCount": fmt.Sprintf("%d", count),
	})
	if err != nil {
		return nil, fmt.Errorf("build params: %w", err)
	}

	var result struct {
		SubsonicResponse struct {
			SearchResult3 struct {
				Songs []Song `json:"song"`
			} `json:"searchResult3"`
		} `json:"subsonic-response"`
	}
	if err := c.get("search3.view", params, &result); err != nil {
		return nil, err
	}
	return result.SubsonicResponse.SearchResult3.Songs, nil
}

func (c *Client) GetPlayURL(songID string) string {
	// No format param: stream the original file. Forcing format=mp3 would make
	// the server transcode lossless sources, burning server CPU and degrading
	// audio quality for no benefit (mpv plays the original container natively).
	params, err := c.buildParams(map[string]string{
		"id": songID,
	})
	if err != nil {
		log.Printf("GetPlayURL buildParams error: %v", err)
		return ""
	}
	return fmt.Sprintf("%s/rest/stream.view?%s", c.BaseURL, params.Encode())
}

func (c *Client) GetAlbumList2(albumType string, size, offset int) ([]AlbumID3, error) {
	if size <= 0 {
		size = 20
	}
	params, err := c.buildParams(map[string]string{
		"type":   albumType,
		"size":   fmt.Sprintf("%d", size),
		"offset": fmt.Sprintf("%d", offset),
	})
	if err != nil {
		return nil, fmt.Errorf("build params: %w", err)
	}

	var result struct {
		SubsonicResponse struct {
			AlbumList2 struct {
				Albums []AlbumID3 `json:"album"`
			} `json:"albumList2"`
		} `json:"subsonic-response"`
	}
	if err := c.get("getAlbumList2", params, &result); err != nil {
		return nil, err
	}
	return result.SubsonicResponse.AlbumList2.Albums, nil
}

func (c *Client) GetAlbum(albumID string) ([]Song, error) {
	params, err := c.buildParams(map[string]string{
		"id": albumID,
	})
	if err != nil {
		return nil, fmt.Errorf("build params: %w", err)
	}

	var result struct {
		SubsonicResponse struct {
			Album struct {
				Songs []Song `json:"song"`
			} `json:"album"`
		} `json:"subsonic-response"`
	}
	if err := c.get("getAlbum", params, &result); err != nil {
		return nil, err
	}
	return result.SubsonicResponse.Album.Songs, nil
}

// GetPlaylists returns the playlists visible to the user, in server order.
func (c *Client) GetPlaylists() ([]Playlist, error) {
	params, err := c.buildParams(map[string]string{})
	if err != nil {
		return nil, fmt.Errorf("build params: %w", err)
	}

	var result struct {
		SubsonicResponse struct {
			Playlists struct {
				Playlists []Playlist `json:"playlist"`
			} `json:"playlists"`
		} `json:"subsonic-response"`
	}
	if err := c.get("getPlaylists.view", params, &result); err != nil {
		return nil, err
	}
	return result.SubsonicResponse.Playlists.Playlists, nil
}

// GetPlaylist returns the playlist's tracks in entry order. A playlist entry
// is shaped like a song, so the same Song type decodes it.
func (c *Client) GetPlaylist(id string) ([]Song, error) {
	params, err := c.buildParams(map[string]string{
		"id": id,
	})
	if err != nil {
		return nil, fmt.Errorf("build params: %w", err)
	}

	var result struct {
		SubsonicResponse struct {
			Playlist struct {
				Entry []Song `json:"entry"`
			} `json:"playlist"`
		} `json:"subsonic-response"`
	}
	if err := c.get("getPlaylist.view", params, &result); err != nil {
		return nil, err
	}
	return result.SubsonicResponse.Playlist.Entry, nil
}

func (c *Client) GetCoverArtURL(coverArtID string) string {
	if coverArtID == "" {
		return ""
	}
	params, err := c.buildParams(map[string]string{
		"id":   coverArtID,
		"size": "300",
	})
	if err != nil {
		log.Printf("GetCoverArtURL buildParams error: %v", err)
		return ""
	}
	return fmt.Sprintf("%s/rest/getCoverArt.view?%s", c.BaseURL, params.Encode())
}
