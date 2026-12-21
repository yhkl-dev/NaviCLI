package subsonic

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
)

func (c *Client) GetServerInfo() error {
	params, err := c.buildParams(map[string]string{})
	if err != nil {
		return fmt.Errorf("build params: %w", err)
	}
	requestUrl := fmt.Sprintf("%s/rest/ping.view?%s", c.BaseURL, params.Encode())

	req, err := http.NewRequest("GET", requestUrl, nil)
	if err != nil {
		return fmt.Errorf("create request: %w", err)
	}

	resp, err := c.HttpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("unexpected status: %d, response: %s", resp.StatusCode, string(body))
	}

	// Consume body for connection reuse
	io.Copy(io.Discard, resp.Body)
	return nil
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

	req, err := http.NewRequest("GET", fmt.Sprintf("%s/rest/search3.view?%s", c.BaseURL, params.Encode()), nil)
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}

	resp, err := c.HttpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("unexpected status: %d, response: %s", resp.StatusCode, string(body))
	}

	var result struct {
		SubsonicResponse struct {
			SearchResult3 struct {
				Songs []Song `json:"song"`
			} `json:"searchResult3"`
		} `json:"subsonic-response"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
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

	req, err := http.NewRequest("GET", fmt.Sprintf("%s/rest/getAlbumList2?%s", c.BaseURL, params.Encode()), nil)
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}

	resp, err := c.HttpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("unexpected status: %d, response: %s", resp.StatusCode, string(body))
	}

	var result struct {
		SubsonicResponse struct {
			AlbumList2 struct {
				Albums []AlbumID3 `json:"album"`
			} `json:"albumList2"`
		} `json:"subsonic-response"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("decode response: %w", err)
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

	req, err := http.NewRequest("GET", fmt.Sprintf("%s/rest/getAlbum?%s", c.BaseURL, params.Encode()), nil)
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}

	resp, err := c.HttpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("unexpected status: %d, response: %s", resp.StatusCode, string(body))
	}

	var result struct {
		SubsonicResponse struct {
			Album struct {
				Songs []Song `json:"song"`
			} `json:"album"`
		} `json:"subsonic-response"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("decode response: %w", err)
	}

	return result.SubsonicResponse.Album.Songs, nil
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
