package library

import "github.com/yhkl-dev/NaviCLI/domain"

type Library interface {
	GetAllSongs() ([]domain.Song, error)
	SearchSongs(query string, limit int) ([]domain.Song, error)
	GetPlaylists() ([]domain.Playlist, error)
	GetPlaylist(id string) ([]domain.Song, error)
	GetAlbums() ([]domain.Album, error)
	GetAlbum(id string) ([]domain.Song, error)
	GetPlayURL(songID string) string
	GetCoverArtURL(coverArtID string) string
	LoadSongsCached() ([]domain.Song, bool)
	SaveSongsCache(songs []domain.Song)
	Ping() error
}
