package library

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/yhkl-dev/NaviCLI/subsonic"
)

func newTestClient(t *testing.T, handler http.HandlerFunc) *subsonic.Client {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	return subsonic.Init(srv.URL, "u", "p", "test", "1.16.1", 5*time.Second)
}

// albumListJSON builds a getAlbumList2 response with n albums starting at
// index offset.
func albumListJSON(n, offset int) string {
	var b strings.Builder
	b.WriteString(`{"subsonic-response":{"status":"ok","version":"1.16.1","albumList2":{"album":[`)
	for i := 0; i < n; i++ {
		if i > 0 {
			b.WriteByte(',')
		}
		idx := offset + i
		fmt.Fprintf(&b, `{"id":"al%d","name":"Album %d","artist":"A","songCount":1,"coverArt":"cv%d"}`, idx, idx, idx)
	}
	b.WriteString(`]}}}`)
	return b.String()
}

func songListJSON(id string) string {
	return fmt.Sprintf(
		`{"subsonic-response":{"status":"ok","version":"1.16.1","album":{"song":[{"id":"%s-s1","title":"Track","artist":"A","album":"Al","duration":10,"track":1}]}}}`,
		id)
}

const notFoundJSON = `{"subsonic-response":{"status":"failed","error":{"code":70,"message":"not found"}}}`

func TestGetAllSongsMergesAlbums(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/getAlbumList2"):
			w.Write([]byte(albumListJSON(3, 0)))
		case strings.HasSuffix(r.URL.Path, "/getAlbum"):
			if r.URL.Query().Get("id") == "al1" {
				w.Write([]byte(notFoundJSON))
				return
			}
			w.Write([]byte(songListJSON("al")))
		}
	})
	lib := &SubsonicLibrary{client: newTestClient(t, handler)}

	songs, err := lib.GetAllSongs()
	if err != nil {
		t.Fatalf("GetAllSongs: %v", err)
	}
	// 3 albums, one broken: the broken album is skipped, the rest merge.
	if len(songs) != 2 {
		t.Fatalf("got %d songs, want 2 (broken album skipped)", len(songs))
	}
}

func TestGetAllSongsPaginates(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, "/getAlbumList2") {
			w.Write([]byte(songListJSON(r.URL.Query().Get("id"))))
			return
		}
		offset, _ := strconv.Atoi(r.URL.Query().Get("offset"))
		if offset == 0 {
			w.Write([]byte(albumListJSON(50, 0))) // full batch: keep paging
			return
		}
		w.Write([]byte(albumListJSON(1, 50))) // short batch: end pagination
	})
	lib := &SubsonicLibrary{client: newTestClient(t, handler)}

	songs, err := lib.GetAllSongs()
	if err != nil {
		t.Fatalf("GetAllSongs: %v", err)
	}
	if len(songs) != 51 {
		t.Fatalf("got %d songs, want 51 (50 + 1 across two pages)", len(songs))
	}
}

func TestGetPlaylists(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, "/getPlaylists.view") {
			t.Errorf("unexpected endpoint %s", r.URL.Path)
		}
		w.Write([]byte(`{"subsonic-response":{"status":"ok","version":"1.16.1","playlists":{"playlist":[
			{"id":"pl1","name":"Road Trip","comment":"classic rock","owner":"u","public":false,"songCount":42,"duration":8000,"changed":"2024-01-02T03:04:05Z"},
			{"id":"pl2","name":"Shared","owner":"other","public":true,"songCount":7,"duration":1500}
		]}}}`))
	})
	lib := &SubsonicLibrary{client: newTestClient(t, handler)}

	pls, err := lib.GetPlaylists()
	if err != nil {
		t.Fatalf("GetPlaylists: %v", err)
	}
	if len(pls) != 2 {
		t.Fatalf("got %d playlists, want 2", len(pls))
	}
	p := pls[0]
	if p.ID != "pl1" || p.Name != "Road Trip" || p.Owner != "u" || p.Public ||
		p.SongCount != 42 || p.Duration != 8000 {
		t.Fatalf("playlist mapping mismatch: %+v", p)
	}
	if !pls[1].Public || pls[1].Owner != "other" {
		t.Fatalf("public playlist mapping mismatch: %+v", pls[1])
	}
}

func TestGetPlaylistKeepsEntryOrder(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, "/getPlaylist.view") {
			t.Errorf("unexpected endpoint %s", r.URL.Path)
		}
		if got := r.URL.Query().Get("id"); got != "pl1" {
			t.Errorf("playlist id = %q, want pl1", got)
		}
		w.Write([]byte(`{"subsonic-response":{"status":"ok","version":"1.16.1","playlist":{"entry":[
			{"id":"s3","title":"C","artist":"A","album":"Al","duration":10,"track":3},
			{"id":"s1","title":"A","artist":"A","album":"Al","duration":20,"track":1},
			{"id":"s2","title":"B","artist":"A","album":"Al","duration":30,"track":2}
		]}}}`))
	})
	lib := &SubsonicLibrary{client: newTestClient(t, handler)}

	songs, err := lib.GetPlaylist("pl1")
	if err != nil {
		t.Fatalf("GetPlaylist: %v", err)
	}
	if len(songs) != 3 {
		t.Fatalf("got %d songs, want 3", len(songs))
	}
	// Entry order must survive untouched: the UI plays a playlist top to
	// bottom, in the server's order.
	for i, want := range []string{"s3", "s1", "s2"} {
		if songs[i].ID != want {
			t.Fatalf("entry order changed at %d: got %q, want %q", i, songs[i].ID, want)
		}
	}
	if songs[0].Duration != 10 || songs[0].Track != 3 {
		t.Fatalf("song fields not mapped: %+v", songs[0])
	}
}

func TestGetPlaylistNotFound(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(notFoundJSON))
	})
	lib := &SubsonicLibrary{client: newTestClient(t, handler)}

	if _, err := lib.GetPlaylist("nope"); err == nil {
		t.Fatal("missing playlist must return an error")
	} else if !strings.Contains(err.Error(), "70") {
		t.Fatalf("error should carry the server code: %v", err)
	}
}

func TestGetAllSongsKeepsAlbumOrder(t *testing.T) {
	// The merged list must follow the album list order, not whichever album
	// fetch finished first: the Default sort mode depends on a stable order
	// (and so does the disk cache). alA is delayed so completion order and
	// list order differ.
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/getAlbumList2"):
			w.Write([]byte(`{"subsonic-response":{"status":"ok","version":"1.16.1","albumList2":{"album":[
				{"id":"alC","name":"C","artist":"A","songCount":1},
				{"id":"alA","name":"A","artist":"A","songCount":1},
				{"id":"alB","name":"B","artist":"A","songCount":1}
			]}}}`))
		case strings.HasSuffix(r.URL.Path, "/getAlbum"):
			id := r.URL.Query().Get("id")
			if id == "alA" {
				time.Sleep(30 * time.Millisecond)
			}
			w.Write([]byte(fmt.Sprintf(
				`{"subsonic-response":{"status":"ok","version":"1.16.1","album":{"song":[{"id":"%s-s","title":"T","artist":"A","album":"%s","albumId":"%s","duration":1,"track":1}]}}}`,
				id, id, id)))
		}
	})
	lib := &SubsonicLibrary{client: newTestClient(t, handler)}

	songs, err := lib.GetAllSongs()
	if err != nil {
		t.Fatalf("GetAllSongs: %v", err)
	}
	if len(songs) != 3 {
		t.Fatalf("got %d songs, want 3", len(songs))
	}
	for i, want := range []string{"alC-s", "alA-s", "alB-s"} {
		if songs[i].ID != want {
			t.Fatalf("album order not preserved at %d: got %q, want %q", i, songs[i].ID, want)
		}
	}
}

func TestGetAlbumsFromCache(t *testing.T) {
	var albumListCalls int
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/getAlbumList2"):
			albumListCalls++
			w.Write([]byte(albumListJSON(3, 0)))
		case strings.HasSuffix(r.URL.Path, "/getAlbum"):
			w.Write([]byte(songListJSON(r.URL.Query().Get("id"))))
		}
	})
	lib := &SubsonicLibrary{client: newTestClient(t, handler)}

	if _, err := lib.GetAllSongs(); err != nil {
		t.Fatalf("GetAllSongs: %v", err)
	}
	callsAfterScan := albumListCalls

	albums, err := lib.GetAlbums()
	if err != nil {
		t.Fatalf("GetAlbums: %v", err)
	}
	if len(albums) != 3 {
		t.Fatalf("got %d albums, want 3", len(albums))
	}
	for i, al := range albums {
		if al.ID != fmt.Sprintf("al%d", i) ||
			al.Name != fmt.Sprintf("Album %d", i) ||
			al.Artist != "A" || al.SongCount != 1 ||
			al.CoverArt != fmt.Sprintf("cv%d", i) {
			t.Fatalf("album %d mismatch: %+v", i, al)
		}
	}
	// A cache hit must not touch the network.
	if albumListCalls != callsAfterScan {
		t.Fatalf("GetAlbums hit the network: %d calls, want %d", albumListCalls, callsAfterScan)
	}
}

func TestGetAlbumsFetchesWhenCold(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, "/getAlbumList2") {
			w.Write([]byte(songListJSON(r.URL.Query().Get("id"))))
			return
		}
		offset, _ := strconv.Atoi(r.URL.Query().Get("offset"))
		if offset == 0 {
			w.Write([]byte(albumListJSON(50, 0))) // full batch: keep paging
			return
		}
		w.Write([]byte(albumListJSON(1, 50))) // short batch: end pagination
	})
	lib := &SubsonicLibrary{client: newTestClient(t, handler)}

	albums, err := lib.GetAlbums()
	if err != nil {
		t.Fatalf("GetAlbums: %v", err)
	}
	if len(albums) != 51 {
		t.Fatalf("got %d albums, want 51 (50 + 1 across two pages)", len(albums))
	}
}

func TestGetAlbumsReturnsCopy(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/getAlbumList2") {
			w.Write([]byte(albumListJSON(3, 0)))
			return
		}
		w.Write([]byte(songListJSON(r.URL.Query().Get("id"))))
	})
	lib := &SubsonicLibrary{client: newTestClient(t, handler)}

	first, err := lib.GetAlbums()
	if err != nil {
		t.Fatalf("GetAlbums: %v", err)
	}
	first[0].Name = "mutated"

	second, err := lib.GetAlbums()
	if err != nil {
		t.Fatalf("GetAlbums: %v", err)
	}
	if second[0].Name != "Album 0" {
		t.Fatalf("cache aliased the caller's mutation: %q", second[0].Name)
	}
}

func TestGetAlbumsError(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	})
	lib := &SubsonicLibrary{client: newTestClient(t, handler)}

	_, err := lib.GetAlbums()
	if err == nil {
		t.Fatal("expected error from failing handler")
	}
	if !strings.Contains(err.Error(), "getAlbumList2") {
		t.Fatalf("error should wrap getAlbumList2: %v", err)
	}
}

func TestGetAlbum(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, "/getAlbum") {
			t.Errorf("unexpected endpoint %s", r.URL.Path)
		}
		if got := r.URL.Query().Get("id"); got != "al1" {
			t.Errorf("album id = %q, want al1", got)
		}
		w.Write([]byte(`{"subsonic-response":{"status":"ok","version":"1.16.1","album":{"song":[
			{"id":"s1","title":"One","artist":"A","album":"Al","duration":10,"track":1},
			{"id":"s2","title":"Two","artist":"A","album":"Al","duration":20,"track":2}
		]}}}`))
	})
	lib := &SubsonicLibrary{client: newTestClient(t, handler)}

	songs, err := lib.GetAlbum("al1")
	if err != nil {
		t.Fatalf("GetAlbum: %v", err)
	}
	// Album order must survive untouched: the UI plays an album top to
	// bottom, in the server's order.
	if len(songs) != 2 || songs[0].ID != "s1" || songs[1].ID != "s2" {
		t.Fatalf("album songs mismatch: %+v", songs)
	}
	if songs[0].Duration != 10 || songs[1].Track != 2 {
		t.Fatalf("song fields not mapped: %+v", songs[0])
	}
}

func TestGetAlbumError(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(notFoundJSON))
	})
	lib := &SubsonicLibrary{client: newTestClient(t, handler)}

	_, err := lib.GetAlbum("nope")
	if err == nil {
		t.Fatal("missing album must return an error")
	}
	if !strings.Contains(err.Error(), "getAlbum") {
		t.Fatalf("error should wrap getAlbum: %v", err)
	}
}

func TestConvertToDomainSong(t *testing.T) {
	played := time.Now()
	song := subsonic.Song{
		ID: "1", Title: "T", Album: "A", Artist: "Ar", Duration: 200,
		Track: 3, CoverArt: "cv", Size: 1024, ContentType: "audio/mpeg",
		Suffix: "mp3", BitRate: 320, Path: "/m/x.mp3", PlayCount: 7,
		Created: played, AlbumID: "a1", ArtistID: "r1",
		Played: played, ChannelCount: 2, SampleRate: 44100,
	}
	got := convertToDomainSong(song)
	if got.ID != "1" || got.Title != "T" || got.Duration != 200 || got.PlayCount != 7 {
		t.Fatalf("mapping mismatch: %+v", got)
	}
	if got.Played == nil || !got.Played.Equal(played) {
		t.Fatal("Played not mapped")
	}

	zero := convertToDomainSong(subsonic.Song{ID: "2"})
	if zero.Played != nil {
		t.Fatal("zero Played should stay nil, not a pointer to zero time")
	}
}
