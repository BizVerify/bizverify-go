package bizverify

import "context"

const defaultPageSize = 50

// SearchIterator provides paginated access to search results using the Scanner pattern.
type SearchIterator struct {
	client    *httpClient
	params    SearchParams
	ctx       context.Context
	buffer    []SearchResult
	bufferIdx int // the next result to return
	current   SearchResult
	offset    int
	total     int
	done      bool
	err       error
	fetched   bool
}

func newSearchIterator(ctx context.Context, c *httpClient, params SearchParams) *SearchIterator {
	return &SearchIterator{
		client: c,
		params: params,
		ctx:    ctx,
	}
}

// Next advances the iterator to the next result, which Value then returns. It returns false when iteration is
// complete or on error.
func (it *SearchIterator) Next() bool {
	if it.done || it.err != nil {
		return false
	}

	if it.bufferIdx < len(it.buffer) {
		it.advance()
		return true
	}

	if it.fetched && it.offset >= it.total {
		it.done = true
		return false
	}

	limit := defaultPageSize
	p := it.params
	p.Limit = &limit
	p.Offset = &it.offset

	var resp SearchResponse
	err := it.client.request(it.ctx, requestOptions{
		method: "POST",
		path:   "/v1/search",
		body:   p,
		auth:   authAPIKey,
	}, &resp)
	if err != nil {
		it.err = err
		return false
	}

	it.fetched = true
	it.total = resp.Total
	it.buffer = resp.Results
	it.bufferIdx = 0
	it.offset += len(resp.Results)

	if len(resp.Results) == 0 {
		it.done = true
		return false
	}

	it.advance()
	return true
}

func (it *SearchIterator) advance() {
	it.current = it.buffer[it.bufferIdx]
	it.bufferIdx++
}

// Value returns the result that the last call to Next advanced to. It does not advance the iterator, so it can be
// called any number of times, or not at all. Before the first call to Next it returns a zero SearchResult.
func (it *SearchIterator) Value() SearchResult {
	return it.current
}

// Err returns the error encountered during iteration, if any.
func (it *SearchIterator) Err() error {
	return it.err
}

// TotalResults returns the total number of results available.
func (it *SearchIterator) TotalResults() int {
	return it.total
}
