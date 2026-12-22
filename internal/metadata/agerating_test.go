package metadata

import (
	"context"
	"errors"
	"testing"
	"time"
)

func binding(imdb, qid string) map[string]struct {
	Value string `json:"value"`
} {
	return map[string]struct {
		Value string `json:"value"`
	}{
		"imdb": {Value: imdb},
		"val":  {Value: "http://www.wikidata.org/entity/" + qid},
	}
}

func TestAgesFromBindingsTakesStrictestKnownRating(t *testing.T) {
	var res sparqlResult
	res.Results.Bindings = append(res.Results.Bindings,
		binding("tt2294629", "Q20644794"), // Frozen: FSK 0
		binding("tt2294629", "Q28732982"), // JMK 6
		binding("tt2294629", "Q18665334"), // MPA PG: guidance only, no age
		binding("tt0063350", "Q20644794"), // FSK 0 ...
		binding("tt0063350", "Q4557532"),  // ... but BBFC 18
		binding("tt2861424", "Q99999999"), // a value without a known age
	)
	got := agesFromBindings(res)
	if got["tt2294629"] != 6 {
		t.Errorf("Frozen: got %d, want 6", got["tt2294629"])
	}
	if got["tt0063350"] != 18 {
		t.Errorf("strictest rating must count: got %d, want 18", got["tt0063350"])
	}
	if _, ok := got["tt2861424"]; ok {
		t.Errorf("an unknown rating value must not give an age")
	}
}

func TestMinimumAgesCachesAndFailsClosed(t *testing.T) {
	calls := 0
	ageFetch = func(_ context.Context, ids []string) (map[string]int, error) {
		calls++
		return map[string]int{"tt0114709": 0}, nil
	}
	t.Cleanup(func() { ageFetch = fetchWikidataAges; clear(ageCache) })

	got := MinimumAges(context.Background(), []string{"tt0114709", "tt7678620", "not-an-id"})
	if got["tt0114709"] != 0 || got["tt7678620"] != UnknownAge {
		t.Fatalf("got %v", got)
	}
	if _, ok := got["not-an-id"]; ok {
		t.Fatalf("invalid identifier must be skipped")
	}
	MinimumAges(context.Background(), []string{"tt0114709", "tt7678620"})
	if calls != 1 {
		t.Fatalf("second call should come from the cache, fetched %d times", calls)
	}

	if e := ageCache["tt7678620"]; time.Until(e.expires) > ageUnknownTTL {
		t.Fatalf("a title without a rating must be asked again within %v", ageUnknownTTL)
	}

	clear(ageCache)
	ageFetch = func(context.Context, []string) (map[string]int, error) { return nil, errors.New("down") }
	if got := MinimumAges(context.Background(), []string{"tt0114709"}); got["tt0114709"] != UnknownAge {
		t.Fatalf("a failed lookup must give UnknownAge, got %v", got)
	}
}
