package ui

import (
	"testing"

	"github.com/yhkl-dev/NaviCLI/domain"
)

func TestGetCurrentPageData(t *testing.T) {
	a := &App{pageSize: 20}
	a.totalSongs = make([]domain.Song, 45)

	// Normal page: page 3 of 45 songs (page size 20) holds the last 5.
	a.currentPage = 3
	if got := a.getCurrentPageData(); len(got) != 5 {
		t.Fatalf("page 3: got %d songs, want 5", len(got))
	}

	// Page 0 is reachable via goToLastPage before the library has loaded
	// (totalPages starts at 0). It must clamp to the first page instead of
	// panicking on a negative slice index.
	a.currentPage = 0
	if got := a.getCurrentPageData(); len(got) != 20 {
		t.Fatalf("page 0: got %d songs, want 20", len(got))
	}

	a.currentPage = -3
	if got := a.getCurrentPageData(); len(got) != 20 {
		t.Fatalf("page -3: got %d songs, want 20", len(got))
	}

	// A page beyond the data yields an empty slice, not a panic.
	a.totalSongs = make([]domain.Song, 5)
	a.currentPage = 9
	if got := a.getCurrentPageData(); len(got) != 0 {
		t.Fatalf("page past end: got %d songs, want 0", len(got))
	}
}
