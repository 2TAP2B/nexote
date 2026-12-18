package engine

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
)

// The app's start-up prefetch (frontend api.ts) asks for everything its last
// start read in one request: separately, the reads would queue behind the
// WebView's six connections per host, a few dozen of them in waves.
const (
	batchPath     = "/api/local/batch"
	maxBatchPaths = 200
	batchWorkers  = 8
)

type batchResult struct {
	Path   string `json:"path"`
	Status int    `json:"status"`
	Body   string `json:"body"`
}

// serveBatch answers POST {paths} with {results: [{path, status, body}]}, each
// path read as a GET through route with the caller's headers (cookie and
// all), so it gets exactly the answer a GET of its own would. Only API paths;
// never the event stream or the batch itself.
func serveBatch(w http.ResponseWriter, r *http.Request, route http.HandlerFunc) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var in struct {
		Paths []string `json:"paths"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 128<<10)).Decode(&in); err != nil || len(in.Paths) > maxBatchPaths {
		http.Error(w, "bad batch", http.StatusBadRequest)
		return
	}
	results := make([]batchResult, len(in.Paths))
	work := make(chan int)
	var wg sync.WaitGroup
	for range batchWorkers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range work {
				results[i] = batchRead(r, in.Paths[i], route)
			}
		}()
	}
	for i := range in.Paths {
		work <- i
	}
	close(work)
	wg.Wait()
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"results": results})
}

func batchRead(r *http.Request, path string, route http.HandlerFunc) batchResult {
	u, err := url.ParseRequestURI(path)
	if err != nil || !strings.HasPrefix(u.Path, "/api/") || strings.HasPrefix(u.Path, "/api/events") || u.Path == batchPath {
		return batchResult{Path: path, Status: http.StatusBadRequest}
	}
	req := r.Clone(r.Context())
	req.Method = http.MethodGet
	req.URL = u
	req.RequestURI = path
	req.Body = http.NoBody
	req.ContentLength = 0
	rec := httptest.NewRecorder()
	route(rec, req)
	return batchResult{Path: path, Status: rec.Code, Body: rec.Body.String()}
}
