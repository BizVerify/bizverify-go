package bizverify

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
)

func TestPaginationSinglePage(t *testing.T) {
	client, _ := setupTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, fixtureSearchResp)
	})
	iter := newSearchIterator(context.Background(), client.client, SearchParams{EntityName: "Acme"})
	count := 0
	for iter.Next() {
		_ = iter.Value()
		count++
	}
	if iter.Err() != nil {
		t.Fatal(iter.Err())
	}
	if count != 1 {
		t.Errorf("expected 1, got %d", count)
	}
	if iter.TotalResults() != 1 {
		t.Errorf("expected total 1, got %d", iter.TotalResults())
	}
}

func TestPaginationEmpty(t *testing.T) {
	client, _ := setupTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, map[string]interface{}{
			"results": []interface{}{}, "total": float64(0), "limit": float64(50), "offset": float64(0),
			"jurisdictions_searched": []interface{}{}, "jurisdictions_failed": []interface{}{},
			"credits_charged": float64(0),
		})
	})
	iter := newSearchIterator(context.Background(), client.client, SearchParams{EntityName: "Nothing"})
	if iter.Next() {
		t.Error("expected no results")
	}
	if iter.Err() != nil {
		t.Fatal(iter.Err())
	}
}

func TestPaginationAdvancesInNext(t *testing.T) {
	names := []string{"A", "B", "C"}
	newIter := func() *SearchIterator {
		client, _ := setupTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			var body struct {
				Offset int `json:"offset"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			page := []interface{}{}
			for i := body.Offset; i < len(names) && i < body.Offset+2; i++ { // two results per page
				page = append(page, map[string]interface{}{"entity_name": names[i], "jurisdiction": "us-fl"})
			}
			writeJSON(w, 200, map[string]interface{}{"results": page, "total": len(names)})
		})
		return newSearchIterator(context.Background(), client.client, SearchParams{EntityName: "Acme"})
	}

	// Counting without reading the values ends.
	iter, count := newIter(), 0
	for iter.Next() {
		if count++; count > len(names) {
			t.Fatal("Next does not advance")
		}
	}
	if count != len(names) || iter.Err() != nil {
		t.Errorf("expected %d results, got %d (%v)", len(names), count, iter.Err())
	}

	// Value can be read more than once.
	iter = newIter()
	if iter.Value().EntityName != "" {
		t.Error("expected a zero value before the first Next")
	}
	for _, want := range names {
		if !iter.Next() || iter.Value().EntityName != want || iter.Value().EntityName != want {
			t.Fatalf("expected %s twice, got %+v (%v)", want, iter.Value(), iter.Err())
		}
	}
	if iter.Next() {
		t.Error("expected the end")
	}
}
