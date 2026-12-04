package awx

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
)

// PageSize is used for every list call (R6).
const PageSize = 200

type page struct {
	Count   int               `json:"count"`
	Next    *string           `json:"next"`
	Results []json.RawMessage `json:"results"`
}

// ErrStop can be returned from a Paginate callback to stop without error.
var ErrStop = errors.New("stop pagination")

// Paginate walks every page of a list endpoint, decoding each result into T.
func Paginate[T any](ctx context.Context, c *Client, p string, q url.Values, fn func(raw json.RawMessage, item T) error) error {
	qq := url.Values{}
	for k, v := range q {
		qq[k] = v
	}
	if qq.Get("page_size") == "" {
		qq.Set("page_size", "200")
	}
	next, query := p, qq
	for next != "" {
		var pg page
		if _, err := c.GetJSON(ctx, next, query, &pg); err != nil {
			return err
		}
		for _, raw := range pg.Results {
			var item T
			if err := json.Unmarshal(raw, &item); err != nil {
				return err
			}
			if err := fn(raw, item); err != nil {
				if errors.Is(err, ErrStop) {
					return nil
				}
				return err
			}
		}
		next, query = "", nil
		if pg.Next != nil && *pg.Next != "" {
			next = *pg.Next
			if next[0] != '/' && !hasScheme(next) {
				// relative "next" (rare): resolve against the API path
				next = c.APIPath() + next
			}
		}
	}
	return nil
}

func hasScheme(s string) bool {
	u, err := url.Parse(s)
	return err == nil && u.Scheme != ""
}
