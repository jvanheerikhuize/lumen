package metadata

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"
)

// Age ratings from Wikidata, asked by IMDb identifier, free and without a key (FCT-0024).

// UnknownAge means Wikidata holds no age-bearing rating for the title, or could not be asked.
const UnknownAge = -1

const (
	wikidataSPARQL    = "https://query.wikidata.org/sparql"
	ageRatingTTL      = 24 * time.Hour
	ageUnknownTTL     = time.Hour
	ageRatingRetry    = 10 * time.Minute
	ageRatingMaxCache = 5000
	ageRatingBatch    = 60
)

// ratingProps are the Wikidata properties whose values carry an age: FSK, Kijkwijzer, JMK, BAMID, MPA, BBFC
// and Netflix. Values that only advise guidance (MPA PG, BBFC PG) carry no age and are skipped. RARS (Russia,
// P2637) is left out: it rates Shrek 18+ where every other system says all ages or 6 (FCT-0024).
var ratingProps = []string{"P1981", "P2684", "P3650", "P9086", "P1657", "P2629", "P8652"}

// ratingAges maps a rating value (Wikidata item) to the lowest age it admits.
var ratingAges = map[string]int{
	// FSK (Germany)
	"Q20644794": 0, "Q20644795": 6, "Q20644796": 12, "Q20644797": 16, "Q20644798": 18,
	// Kijkwijzer (Netherlands); AL has two items
	"Q23649980": 0, "Q23649981": 0, "Q23649982": 9, "Q23649983": 12, "Q83154238": 14, "Q23649984": 16, "Q83154241": 18,
	// JMK (Austria)
	"Q28732981": 0, "Q28732982": 6, "Q28732983": 8, "Q28732984": 10, "Q28732985": 12, "Q28732986": 14, "Q28732987": 16,
	// BAMID (Belgium)
	"Q104839736": 0, "Q104839741": 6, "Q104839743": 12, "Q104839742": 15, "Q104839735": 18,
	// MPA (United States): G, PG-13, R, NC-17, X
	"Q18665330": 0, "Q18665339": 13, "Q18665344": 17, "Q18665349": 18, "Q47274658": 18,
	// BBFC (United Kingdom): U, Uc, 12, 12A, 15, 15A, 18, R18, X, H
	"Q23301853": 0, "Q117744832": 0, "Q23301856": 12, "Q23301855": 12, "Q4550895": 15, "Q134777959": 15,
	"Q4557532": 18, "Q7274429": 18, "Q47542339": 18, "Q47542338": 16,
	// Netflix maturity rating: ALL, 7+, 10+, 13+, 16+, 18+
	"Q99385189": 0, "Q99385195": 7, "Q125153542": 10, "Q99385198": 13, "Q99385767": 16, "Q99385768": 18,
}

var imdbIDRe = regexp.MustCompile(`^tt\d{5,10}$`)

type ageEntry struct {
	age     int
	expires time.Time
}

var (
	ageMu    sync.Mutex
	ageCache = make(map[string]ageEntry)
	// ageFetch asks Wikidata; tests replace it.
	ageFetch = fetchWikidataAges
)

// MinimumAges returns, per IMDb identifier, the highest age any known rating system sets for the title,
// or UnknownAge. The strictest system counts: a title rated 0 in one country and 12 in another gets 12.
// A rating is cached for a day, the absence of one for an hour (a query that succeeds can still miss a title
// that is rated), and a failed lookup is tried again after ten minutes.
func MinimumAges(ctx context.Context, imdbIDs []string) map[string]int {
	out := make(map[string]int, len(imdbIDs))
	var missing []string
	now := time.Now()
	ageMu.Lock()
	for _, id := range imdbIDs {
		if !imdbIDRe.MatchString(id) {
			continue
		}
		if _, done := out[id]; done {
			continue
		}
		if e, ok := ageCache[id]; ok && now.Before(e.expires) {
			out[id] = e.age
			continue
		}
		out[id] = UnknownAge
		missing = append(missing, id)
	}
	ageMu.Unlock()

	var wg sync.WaitGroup
	var outMu sync.Mutex
	slots := make(chan struct{}, 4)
	for start := 0; start < len(missing); start += ageRatingBatch {
		batch := missing[start:min(start+ageRatingBatch, len(missing))]
		wg.Go(func() {
			slots <- struct{}{}
			defer func() { <-slots }()
			ages, err := ageFetch(ctx, batch)
			if err != nil {
				log.Printf("[kids] wikidata age ratings for %d titles: %v", len(batch), err)
			}
			ageMu.Lock()
			if len(ageCache)+len(batch) > ageRatingMaxCache {
				clear(ageCache)
			}
			for _, id := range batch {
				age, ok := ages[id]
				ttl := ageRatingTTL
				switch {
				case err != nil:
					age, ttl = UnknownAge, ageRatingRetry
				case !ok:
					age, ttl = UnknownAge, ageUnknownTTL
				}
				ageCache[id] = ageEntry{age: age, expires: time.Now().Add(ttl)}
			}
			ageMu.Unlock()
			outMu.Lock()
			for _, id := range batch {
				if age, ok := ages[id]; ok {
					out[id] = age
				}
			}
			outMu.Unlock()
		})
	}
	wg.Wait()
	return out
}

type sparqlResult struct {
	Results struct {
		Bindings []map[string]struct {
			Value string `json:"value"`
		} `json:"bindings"`
	} `json:"results"`
}

func fetchWikidataAges(ctx context.Context, imdbIDs []string) (map[string]int, error) {
	var values, props strings.Builder
	for _, id := range imdbIDs {
		fmt.Fprintf(&values, "%q ", id)
	}
	for _, p := range ratingProps {
		fmt.Fprintf(&props, "wdt:%s ", p)
	}
	query := fmt.Sprintf("SELECT ?imdb ?val WHERE { VALUES ?imdb { %s} VALUES ?p { %s} ?item wdt:P345 ?imdb . ?item ?p ?val . }",
		values.String(), props.String())

	reqCtx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, wikidataSPARQL,
		strings.NewReader(url.Values{"query": {query}}.Encode()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/sparql-results+json")
	req.Header.Set("User-Agent", "Lumen/1.0 (https://github.com/jvanheerikhuize/lumen)")
	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("wikidata: HTTP %d", resp.StatusCode)
	}
	var res sparqlResult
	if err := json.NewDecoder(resp.Body).Decode(&res); err != nil {
		return nil, err
	}
	return agesFromBindings(res), nil
}

func agesFromBindings(res sparqlResult) map[string]int {
	out := make(map[string]int)
	for _, b := range res.Results.Bindings {
		id := b["imdb"].Value
		val := b["val"].Value
		age, ok := ratingAges[val[strings.LastIndex(val, "/")+1:]]
		if !ok {
			continue
		}
		if prev, seen := out[id]; !seen || age > prev {
			out[id] = age
		}
	}
	return out
}
