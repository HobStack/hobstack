package library

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"

	"hobstack/internal/store"
)

const (
	mcpProtocol  = "2025-06-18"
	maxToolPages = 20
	maxMCPAnswer = 8 << 20
	initParams   = `{"protocolVersion":"` + mcpProtocol + `","capabilities":{},"clientInfo":{"name":"hobstack","version":"1"}}`
)

// toolList is the result of tools/list.
type toolList struct {
	Tools []struct {
		Name        string `json:"name"`
		Description string `json:"description"`
		Annotations struct {
			ReadOnly bool `json:"readOnlyHint"` // missing = it may change something (the protocol's default)
		} `json:"annotations"`
	} `json:"tools"`
	NextCursor string `json:"nextCursor"`
}

func (t toolList) items() []store.AssistantTool {
	out := []store.AssistantTool{}
	for _, x := range t.Tools {
		desc := strings.Join(strings.Fields(x.Description), " ")
		if r := []rune(desc); len(r) > 200 {
			desc = string(r[:199]) + "…"
		}
		out = append(out, store.AssistantTool{Name: x.Name, Description: desc, Reads: x.Annotations.ReadOnly})
	}
	return out
}

type mcpAnswer struct {
	ID     json.Number     `json:"id"`
	Result json.RawMessage `json:"result"`
	Error  *struct {
		Message string `json:"message"`
	} `json:"error"`
}

// listRemoteTools asks a remote MCP server (streamable HTTP) for its tools.
func listRemoteTools(ctx context.Context, address string, headers map[string]string) ([]store.AssistantTool, error) {
	// the keys go only where they were meant to: a redirect to another place is refused
	client := &http.Client{CheckRedirect: func(r *http.Request, via []*http.Request) error {
		if r.URL.Host != via[0].URL.Host || r.URL.Scheme != via[0].URL.Scheme || len(via) > 5 {
			return errors.New("the server sends to another address")
		}
		return nil
	}}
	session := ""
	call := func(id int, method, params string) (json.RawMessage, error) {
		body := `{"jsonrpc":"2.0","method":"` + method + `"`
		if id > 0 {
			body += fmt.Sprintf(`,"id":%d`, id)
		}
		if params != "" {
			body += `,"params":` + params
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, address, bytes.NewReader([]byte(body+"}")))
		if err != nil {
			return nil, errors.New("the server's address is not valid")
		}
		for k, v := range headers {
			req.Header.Set(k, v)
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json, text/event-stream")
		if session != "" {
			req.Header.Set("Mcp-Session-Id", session)
		}
		if method != "initialize" {
			req.Header.Set("MCP-Protocol-Version", mcpProtocol)
		}
		res, err := client.Do(req)
		if err != nil {
			var ue *url.Error // its text has the address, which for a signed-in server holds the proxy's secret
			if errors.As(err, &ue) {
				err = ue.Err
			}
			return nil, fmt.Errorf("the server cannot be reached: %w", err)
		}
		defer res.Body.Close()
		if res.StatusCode == http.StatusUnauthorized {
			return nil, errors.New("the server asks for a sign-in or a key")
		}
		if res.StatusCode >= 300 {
			return nil, fmt.Errorf("the server answered %s", res.Status)
		}
		if s := res.Header.Get("Mcp-Session-Id"); s != "" {
			session = s
		}
		if id == 0 {
			return nil, nil
		}
		return readAnswer(res, id)
	}
	if _, err := call(1, "initialize", initParams); err != nil {
		return nil, err
	}
	if _, err := call(0, "notifications/initialized", ""); err != nil {
		return nil, err
	}
	out := []store.AssistantTool{}
	params := ""
	for page := 0; page < maxToolPages; page++ {
		raw, err := call(2+page, "tools/list", params)
		if err != nil {
			return nil, err
		}
		var list toolList
		if err := json.Unmarshal(raw, &list); err != nil {
			return nil, errors.New("the server's list of tools cannot be read")
		}
		out = append(out, list.items()...)
		if list.NextCursor == "" {
			break
		}
		b, _ := json.Marshal(map[string]string{"cursor": list.NextCursor})
		params = string(b)
	}
	return out, nil
}

// readAnswer reads the answer to request id, sent as JSON or as an event stream.
func readAnswer(res *http.Response, id int) (json.RawMessage, error) {
	take := func(b []byte) (json.RawMessage, bool, error) {
		var a mcpAnswer
		if json.Unmarshal(b, &a) != nil || a.ID.String() != fmt.Sprint(id) {
			return nil, false, nil
		}
		if a.Error != nil {
			return nil, true, errors.New("the server answered: " + a.Error.Message)
		}
		return a.Result, true, nil
	}
	none := errors.New("the server gave no answer")
	body := io.LimitReader(res.Body, maxMCPAnswer)
	if !strings.HasPrefix(res.Header.Get("Content-Type"), "text/event-stream") {
		b, err := io.ReadAll(body)
		if err != nil {
			return nil, err
		}
		if raw, ok, err := take(b); ok {
			return raw, err
		}
		return nil, none
	}
	sc := bufio.NewScanner(body)
	sc.Buffer(nil, maxMCPAnswer)
	var data []string
	for sc.Scan() {
		if line := sc.Text(); line != "" {
			if d, ok := strings.CutPrefix(line, "data:"); ok {
				data = append(data, strings.TrimPrefix(d, " "))
			}
			continue
		}
		if raw, ok, err := take([]byte(strings.Join(data, "\n"))); ok {
			return raw, err
		}
		data = nil
	}
	if raw, ok, err := take([]byte(strings.Join(data, "\n"))); ok {
		return raw, err
	}
	return nil, none
}
