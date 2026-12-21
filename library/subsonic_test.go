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
		fmt.Fprintf(&b, `{"id":"al%d","name":"Album %d","artist":"A","songCount":1}`, idx, idx)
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
