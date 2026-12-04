package fake

import (
	"net/http"
	"strconv"
)

type fault struct {
	status     int
	retryAfter int
	drop       bool
}

// apply writes the fault; it returns true when the request is fully handled.
func (f fault) apply(w http.ResponseWriter) bool {
	if f.drop {
		// Promise a body, send a fragment, then abort the connection.
		w.Header().Set("Content-Length", "100000")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"count": 1, "results": [`))
		if fl, ok := w.(http.Flusher); ok {
			fl.Flush()
		}
		panic(http.ErrAbortHandler)
	}
	if f.retryAfter > 0 {
		w.Header().Set("Retry-After", strconv.Itoa(f.retryAfter))
	}
	w.WriteHeader(f.status)
	return true
}

// popFault must be called with s.mu held.
func (s *Server) popFault(path string) (fault, bool) {
	q := s.faults[path]
	if len(q) == 0 {
		return fault{}, false
	}
	s.faults[path] = q[1:]
	return q[0], true
}

func (s *Server) addFault(rel string, f fault, n int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p := s.opt.Prefix + rel
	for range n {
		s.faults[p] = append(s.faults[p], f)
	}
}

// FailNext makes the next n requests to rel answer with status.
func (s *Server) FailNext(rel string, status, n int) { s.addFault(rel, fault{status: status}, n) }

// RetryAfter makes the next request to rel answer 503 with Retry-After: seconds.
func (s *Server) RetryAfter(rel string, seconds int) {
	s.addFault(rel, fault{status: http.StatusServiceUnavailable, retryAfter: seconds}, 1)
}

// DropConnection makes the next n requests to rel break mid-body.
func (s *Server) DropConnection(rel string, n int) { s.addFault(rel, fault{drop: true}, n) }

// ClearFaults removes all pending faults.
func (s *Server) ClearFaults() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.faults = map[string][]fault{}
}
