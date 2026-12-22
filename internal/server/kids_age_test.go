package server

import (
	"context"
	"testing"

	"github.com/jvanheerikhuize/lumen/internal/metadata"
	"github.com/jvanheerikhuize/lumen/internal/types"
)

func TestFilterKidsAdmitsTitlesRatedUpToSix(t *testing.T) {
	ages := map[string]int{
		"tt0114709": 0,  // Toy Story
		"tt2294629": 6,  // Frozen
		"tt0063350": 16, // Night of the Living Dead
		"tt0000009": 0,  // rated for all ages but tagged Horror
	}
	asked := map[string]bool{}
	ageLookup = func(_ context.Context, ids []string) map[string]int {
		out := map[string]int{}
		for _, id := range ids {
			asked[id] = true
			if a, ok := ages[id]; ok {
				out[id] = a
			} else {
				out[id] = metadata.UnknownAge
			}
		}
		return out
	}
	t.Cleanup(func() { ageLookup = metadata.MinimumAges })

	cartoon := []string{"Animation", "Adventure", "Comedy"}
	items := []types.MediaItem{
		{Title: "Toy Story", ImdbID: "tt0114709", Genres: cartoon},
		{Title: "Frozen", ImdbID: "tt2294629", Genres: cartoon},
		{Title: "Rick and Morty", ImdbID: "tt2861424", Genres: cartoon},
		{Title: "Night of the Living Dead", ImdbID: "tt0063350", Genres: []string{"Drama"}},
		{Title: "Odd", ImdbID: "tt0000009", Genres: []string{"Horror"}},
		{Title: "Paddington", ImdbID: "tt1109624", Genres: []string{"Family", "Comedy"}},
	}
	got := filterKids(context.Background(), items)
	var titles []string
	for _, it := range got {
		titles = append(titles, it.Title)
	}
	want := []string{"Toy Story", "Frozen", "Paddington"}
	if len(titles) != len(want) {
		t.Fatalf("got %v, want %v", titles, want)
	}
	for i := range want {
		if titles[i] != want[i] {
			t.Fatalf("got %v, want %v", titles, want)
		}
	}
	if asked["tt1109624"] || asked["tt0000009"] {
		t.Errorf("titles decided by genre alone must not be looked up: %v", asked)
	}
	if !kidsAllowed(context.Background(), items[0]) || kidsAllowed(context.Background(), items[2]) {
		t.Errorf("kidsAllowed must follow filterKids")
	}
}
