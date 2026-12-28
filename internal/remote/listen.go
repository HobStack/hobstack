package remote

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"
)

// streamSilence: the other HobStack pings every 15 s; a stream with nothing for this long is dead (as in the pages).
const streamSilence = 45 * time.Second

var streamClient = &http.Client{} // no timeout: the stream stays open; Listen ends a silent one itself

// Listen reads the app stream of a connected machine's HobStack and calls onProject for every project that changed there,
// until the stream ends or ctx does. opened: called once it is open, so nothing that happens from then on is missed.
func (m *Manager) Listen(ctx context.Context, id string, opened func(), onProject func(projectID int64)) error {
	st, err := m.Get(id)
	if err != nil {
		return err
	}
	if st.State != StateConnected {
		return fmt.Errorf("%s is not connected", st.Name)
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	silence := time.AfterFunc(streamSilence, cancel)
	defer silence.Stop()
	req, err := http.NewRequestWithContext(ctx, "GET", fmt.Sprintf("http://127.0.0.1:%d/api/events", st.LocalPort), nil)
	if err != nil {
		return err
	}
	resp, err := streamClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%s answered %d", st.Name, resp.StatusCode)
	}
	lines := bufio.NewScanner(resp.Body)
	lines.Buffer(make([]byte, 64<<10), MaxRemoteBody)
	for first := true; lines.Scan(); {
		silence.Reset(streamSilence)
		if first { // ": connected", written after it subscribed
			first = false
			opened()
		}
		data, ok := strings.CutPrefix(lines.Text(), "data: ")
		if !ok || !strings.Contains(data, `"projects"`) {
			continue
		}
		var ev struct {
			Type string `json:"type"`
			Data struct {
				ProjectID int64 `json:"projectId"`
			} `json:"data"`
		}
		if json.Unmarshal([]byte(data), &ev) == nil && ev.Type == "projects" && ev.Data.ProjectID != 0 {
			onProject(ev.Data.ProjectID)
		}
	}
	return lines.Err()
}
