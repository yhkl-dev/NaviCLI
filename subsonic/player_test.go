package subsonic

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func newTestClient(t *testing.T, handler http.HandlerFunc) *Client {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	return Init(srv.URL, "user", "pass", "navicli-test", "1.16.1", 5*time.Second)
}

const okPrefix = `{"subsonic-response":{"status":"ok","version":"1.16.1"`

// failedEnvelope mimics what Navidrome/Subsonic servers return for bad
// credentials or unknown ids: HTTP 200 with a failed envelope.
const failedEnvelope = `{"subsonic-response":{"status":"failed","error":{"code":40,"message":"Wrong password or username"}}}`

func TestSearchSongsSuccess(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("u") != "user" || q.Get("t") == "" || q.Get("s") == "" {
			t.Errorf("missing auth params: %v", q)
		}
		w.Write([]byte(okPrefix + `,"searchResult3":{"song":[{"id":"s1","title":"Song A","artist":"Artist A","album":"Album A","duration":180,"track":1,"suffix":"mp3"}]}}}`))
	})

	songs, err := c.SearchSongs("song", 10)
	if err != nil {
		t.Fatalf("SearchSongs: %v", err)
	}
	if len(songs) != 1 || songs[0].Title != "Song A" || songs[0].Duration != 180 {
		t.Fatalf("got %+v, want 1 song titled Song A", songs)
	}
}

func TestSearchSongsEnvelopeError(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(failedEnvelope))
	})

	_, err := c.SearchSongs("song", 10)
	if err == nil || !strings.Contains(err.Error(), "Wrong password") {
		t.Fatalf("want envelope error, got %v", err)
	}
}

func TestGetServerInfoDetectsBadCredentials(t *testing.T) {
	// The startup ping must fail on a 200 + failed envelope, otherwise a wrong
	// password silently becomes "0 songs loaded".
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(failedEnvelope))
	})

	err := c.GetServerInfo()
	if err == nil || !strings.Contains(err.Error(), "Wrong password") {
		t.Fatalf("ping should fail on envelope error, got %v", err)
	}
}

func TestGetServerInfoSuccess(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(okPrefix + "}}"))
	})
	if err := c.GetServerInfo(); err != nil {
		t.Fatalf("ping: %v", err)
	}
}

func TestNonOKStatus(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		w.Write([]byte("boom"))
	})

	if err := c.GetServerInfo(); err == nil || !strings.Contains(err.Error(), "500") {
		t.Fatalf("want status error, got %v", err)
	}
}

func TestGarbageJSON(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("<html>not json</html>"))
	})

	if err := c.GetServerInfo(); err == nil {
		t.Fatal("want decode error, got nil")
	}
}

func TestGetAlbumList2(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(okPrefix + `,"albumList2":{"album":[{"id":"a1","name":"Album One","artist":"X","songCount":2}]}}}`))
	})

	albums, err := c.GetAlbumList2("alphabeticalByName", 50, 0)
	if err != nil {
		t.Fatalf("GetAlbumList2: %v", err)
	}
	if len(albums) != 1 || albums[0].Name != "Album One" || albums[0].ID != "a1" {
		t.Fatalf("got %+v, want Album One", albums)
	}
}

func TestGetAlbumError(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"subsonic-response":{"status":"failed","error":{"code":70,"message":"The requested data was not found."}}}`))
	})

	if _, err := c.GetAlbum("missing"); err == nil || !strings.Contains(err.Error(), "not found") {
		t.Fatalf("want not-found error, got %v", err)
	}
}

func TestFailedWithoutDetail(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"subsonic-response":{"status":"failed"}}`))
	})

	if err := c.GetServerInfo(); err == nil {
		t.Fatal("want error for failed status without detail, got nil")
	}
}

func TestMissingEnvelopeStatus(t *testing.T) {
	for _, body := range []string{`{}`, `null`, `{"subsonic-response":{}}`} {
		t.Run(body, func(t *testing.T) {
			c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
				w.Write([]byte(body))
			})
			if err := c.GetServerInfo(); err == nil {
				t.Fatalf("want error for body %s, got nil", body)
			}
		})
	}
}
