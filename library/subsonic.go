package library

import (
	"fmt"
	"log"
	"sync"
	"sync/atomic"
	"time"

	"github.com/yhkl-dev/NaviCLI/domain"
	"github.com/yhkl-dev/NaviCLI/subsonic"
)

// albumBatchSize is the getAlbumList2 page size, shared by the full library
// scan and the cold-cache album fetch so both paginate identically.
const albumBatchSize = 50

type SubsonicLibrary struct {
	client *subsonic.Client
	cache  *songCache

	albumsMu sync.RWMutex // guards albums
	albums   []domain.Album
}

func NewSubsonicLibrary(client *subsonic.Client) *SubsonicLibrary {
	return &SubsonicLibrary{
		client: client,
		cache:  newSongCache(client.BaseURL, client.Username),
	}
}

// LoadSongsCached returns the song list persisted by the previous run, if
// any. The UI shows it immediately and refreshes from the server in the
// background.
func (s *SubsonicLibrary) LoadSongsCached() ([]domain.Song, bool) {
	songs := s.cache.load()
	return songs, songs != nil
}

// SaveSongsCache persists the song list for the next run.
func (s *SubsonicLibrary) SaveSongsCache(songs []domain.Song) {
	s.cache.save(songs)
}

// GetAllSongs fetches every song in the library: it paginates the album list,
// then fetches each album's tracks concurrently (8 workers) so a few hundred
// albums do not become a few hundred sequential requests.
func (s *SubsonicLibrary) GetAllSongs() ([]domain.Song, error) {
	const concurrency = 8

	var albums []domain.Album
	offset := 0
	for {
		batch, err := s.client.GetAlbumList2("alphabeticalByName", albumBatchSize, offset)
		if err != nil {
			return nil, fmt.Errorf("getAlbumList2: %w", err)
		}
		if len(batch) == 0 {
			break
		}
		for _, a := range batch {
			albums = append(albums, toDomainAlbum(a))
		}
		if len(batch) < albumBatchSize {
			break
		}
		offset += albumBatchSize
	}

	// Cache the album metadata for the Albums tab. Only a complete walk is
	// stored: partial data must not look final.
	s.albumsMu.Lock()
	s.albums = albums
	s.albumsMu.Unlock()

	// Fetch concurrently with results stored by album index, so the merged
	// list always follows the album list order no matter which fetch finishes
	// first: the Default sort mode (and the disk cache) depend on a stable
	// order.
	type albumResult struct {
		songs []domain.Song
		err   error
	}
	results := make([]albumResult, len(albums))
	var next atomic.Int64
	var wg sync.WaitGroup
	for i := 0; i < concurrency; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				idx := int(next.Add(1)) - 1
				if idx >= len(albums) {
					return
				}
				songs, err := s.client.GetAlbum(albums[idx].ID)
				if err != nil {
					results[idx] = albumResult{err: fmt.Errorf("album %s: %w", albums[idx].Name, err)}
					continue
				}
				results[idx] = albumResult{songs: convertToDomainSongs(songs)}
			}
		}()
	}
	wg.Wait()

	allSongs := make([]domain.Song, 0, len(albums)*10)
	for _, r := range results {
		if r.err != nil {
			log.Printf("skip album: %v", r.err)
			continue
		}
		allSongs = append(allSongs, r.songs...)
	}
	return allSongs, nil
}

func (s *SubsonicLibrary) SearchSongs(query string, limit int) ([]domain.Song, error) {
	songs, err := s.client.SearchSongs(query, limit)
	if err != nil {
		return nil, err
	}
	return convertToDomainSongs(songs), nil
}

// GetPlaylists returns the server's playlists in server order.
func (s *SubsonicLibrary) GetPlaylists() ([]domain.Playlist, error) {
	playlists, err := s.client.GetPlaylists()
	if err != nil {
		return nil, err
	}
	out := make([]domain.Playlist, len(playlists))
	for i, p := range playlists {
		out[i] = domain.Playlist{
			ID:        p.ID,
			Name:      p.Name,
			Owner:     p.Owner,
			Public:    p.Public,
			SongCount: p.SongCount,
			Duration:  p.Duration,
		}
	}
	return out, nil
}

// GetPlaylist returns one playlist's tracks, in entry order.
func (s *SubsonicLibrary) GetPlaylist(id string) ([]domain.Song, error) {
	songs, err := s.client.GetPlaylist(id)
	if err != nil {
		return nil, err
	}
	return convertToDomainSongs(songs), nil
}

// GetAlbums returns the full album list in server (alphabetical) order.
// It is served from the in-memory cache populated by GetAllSongs; only when
// the cache is empty does it fetch from the server. Two concurrent calls on
// a cold cache may both fetch; last write wins — same data either way.
func (s *SubsonicLibrary) GetAlbums() ([]domain.Album, error) {
	s.albumsMu.RLock()
	if len(s.albums) > 0 {
		out := append([]domain.Album(nil), s.albums...)
		s.albumsMu.RUnlock()
		return out, nil
	}
	s.albumsMu.RUnlock()

	s.albumsMu.Lock()
	defer s.albumsMu.Unlock()
	// Double-checked: a concurrent GetAllSongs may have filled it.
	if len(s.albums) > 0 {
		return append([]domain.Album(nil), s.albums...), nil
	}
	albums, err := fetchAlbums(s.client)
	if err != nil {
		return nil, err
	}
	s.albums = albums
	return append([]domain.Album(nil), s.albums...), nil
}

// fetchAlbums paginates getAlbumList2 with type "alphabeticalByName" — the
// exact type GetAllSongs uses — so a cold-cache fetch and a scan-populated
// cache return albums in the same order. Same shape as the loop in
// GetAllSongs: stop on a short or empty batch.
func fetchAlbums(client *subsonic.Client) ([]domain.Album, error) {
	var albums []domain.Album
	offset := 0
	for {
		batch, err := client.GetAlbumList2("alphabeticalByName", albumBatchSize, offset)
		if err != nil {
			return nil, fmt.Errorf("getAlbumList2: %w", err)
		}
		if len(batch) == 0 {
			break
		}
		for _, a := range batch {
			albums = append(albums, toDomainAlbum(a))
		}
		if len(batch) < albumBatchSize {
			break
		}
		offset += albumBatchSize
	}
	return albums, nil
}

// GetAlbum returns one album's tracks, in album order.
func (s *SubsonicLibrary) GetAlbum(id string) ([]domain.Song, error) {
	songs, err := s.client.GetAlbum(id)
	if err != nil {
		return nil, fmt.Errorf("getAlbum: %w", err)
	}
	return convertToDomainSongs(songs), nil
}

func (s *SubsonicLibrary) GetPlayURL(songID string) string {
	return s.client.GetPlayURL(songID)
}

func (s *SubsonicLibrary) GetCoverArtURL(coverArtID string) string {
	return s.client.GetCoverArtURL(coverArtID)
}

func (s *SubsonicLibrary) Ping() error {
	return s.client.GetServerInfo()
}

func toDomainAlbum(album subsonic.AlbumID3) domain.Album {
	return domain.Album{
		ID:        album.ID,
		Name:      album.Name,
		Artist:    album.Artist,
		SongCount: album.SongCount,
		CoverArt:  album.CoverArt,
	}
}

func convertToDomainSongs(songs []subsonic.Song) []domain.Song {
	domainSongs := make([]domain.Song, len(songs))
	for i, song := range songs {
		domainSongs[i] = convertToDomainSong(song)
	}
	return domainSongs
}

func convertToDomainSong(song subsonic.Song) domain.Song {
	var played *time.Time
	if !song.Played.IsZero() {
		played = &song.Played
	}

	return domain.Song{
		ID:           song.ID,
		Title:        song.Title,
		Album:        song.Album,
		Artist:       song.Artist,
		Duration:     song.Duration,
		Track:        song.Track,
		CoverArt:     song.CoverArt,
		Size:         song.Size,
		ContentType:  song.ContentType,
		Suffix:       song.Suffix,
		BitRate:      song.BitRate,
		Path:         song.Path,
		PlayCount:    song.PlayCount,
		Created:      song.Created,
		AlbumID:      song.AlbumID,
		ArtistID:     song.ArtistID,
		IsVideo:      song.IsVideo,
		Played:       played,
		ChannelCount: song.ChannelCount,
		SampleRate:   song.SampleRate,
	}
}
