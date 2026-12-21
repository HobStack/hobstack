package remote

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"
)

// MaxRemoteBody: the most a remote answer may weigh (a project list with many teams stays well under it).
const MaxRemoteBody = 8 << 20

var fetchClient = &http.Client{Timeout: 8 * time.Second}

// Fetch GETs an /api/ path from a connected machine's HobStack, through its tunnel.
func (m *Manager) Fetch(ctx context.Context, id, path string) (json.RawMessage, error) {
	if !strings.HasPrefix(path, "/api/") {
		return nil, fmt.Errorf("only /api/ paths")
	}
	st, err := m.Get(id)
	if err != nil {
		return nil, err
	}
	if st.State != StateConnected {
		return nil, fmt.Errorf("%s is not connected", st.Name)
	}
	req, err := http.NewRequestWithContext(ctx, "GET", fmt.Sprintf("http://127.0.0.1:%d%s", st.LocalPort, path), nil)
	if err != nil {
		return nil, err
	}
	resp, err := fetchClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%s did not answer: %w", st.Name, err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, MaxRemoteBody+1))
	if err != nil {
		return nil, err
	}
	if len(body) > MaxRemoteBody {
		return nil, fmt.Errorf("%s sent too much", st.Name)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s answered %d", st.Name, resp.StatusCode)
	}
	if !json.Valid(body) {
		return nil, fmt.Errorf("%s sent something that is not JSON", st.Name)
	}
	return body, nil
}

// Listing: one machine's answer to the same path, for the views that gather every machine.
type Listing struct {
	Machine Status          `json:"machine"`
	Data    json.RawMessage `json:"data,omitempty"` // nil = not connected or failed (see Error)
	Error   string          `json:"error,omitempty"`
}

// FetchAll asks every machine for path in parallel. Machines that are not connected come back with no data,
// so the UI can say why their projects are missing.
func (m *Manager) FetchAll(ctx context.Context, path string) []Listing {
	machines := m.List()
	out := make([]Listing, len(machines))
	var wg sync.WaitGroup
	for i, st := range machines {
		out[i].Machine = st
		if st.State != StateConnected {
			continue
		}
		wg.Add(1)
		go func(i int, id string) {
			defer wg.Done()
			data, err := m.Fetch(ctx, id, path)
			if err != nil {
				out[i].Error = err.Error()
				return
			}
			out[i].Data = data
		}(i, st.ID)
	}
	wg.Wait()
	return out
}

// ErrPath: a path the proxy does not forward.
var ErrPath = errors.New("this path is not forwarded to other machines")

// proxyable: only the remote's /api/, never its machines (no chains through a third computer) nor its event streams
// (they never end; the remote UI opened in a tab reads them itself).
func proxyable(path string) bool {
	p, _, _ := strings.Cut(path, "?")
	return strings.HasPrefix(p, "/api/") && !strings.Contains(p, "..") &&
		p != "/api/machines" && !strings.HasPrefix(p, "/api/machines/") &&
		p != "/api/events" && !strings.HasSuffix(p, "/events")
}

// Proxy sends one JSON request to a connected machine's HobStack and returns its answer as is (status and body).
// The remote server's own checks apply (it gets Host 127.0.0.1 and Content-Type application/json, like its own UI).
func (m *Manager) Proxy(ctx context.Context, id, method, path string, body []byte) (int, []byte, error) {
	if !proxyable(path) {
		return 0, nil, ErrPath
	}
	st, err := m.Get(id)
	if err != nil {
		return 0, nil, err
	}
	if st.State != StateConnected {
		return 0, nil, fmt.Errorf("%s is not connected", st.Name)
	}
	var rd io.Reader
	if body != nil {
		rd = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, fmt.Sprintf("http://127.0.0.1:%d%s", st.LocalPort, path), rd)
	if err != nil {
		return 0, nil, err
	}
	if method != http.MethodGet {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := fetchClient.Do(req)
	if err != nil {
		return 0, nil, fmt.Errorf("%s did not answer: %w", st.Name, err)
	}
	defer resp.Body.Close()
	out, err := io.ReadAll(io.LimitReader(resp.Body, MaxRemoteBody+1))
	if err != nil {
		return 0, nil, err
	}
	if len(out) > MaxRemoteBody {
		return 0, nil, fmt.Errorf("%s sent too much", st.Name)
	}
	return resp.StatusCode, out, nil
}
