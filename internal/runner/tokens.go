package runner

import (
	"bufio"
	"bytes"
	"encoding/json"
	"os"
)

// usage: the tokens from the "result" event (cache read counts too, as in consumption)
type usage struct {
	Input         int64 `json:"input_tokens"`
	CacheCreation int64 `json:"cache_creation_input_tokens"`
	CacheRead     int64 `json:"cache_read_input_tokens"`
	Output        int64 `json:"output_tokens"`
}

func (u usage) total() int64 { return u.Input + u.CacheCreation + u.CacheRead + u.Output }

// LogTokens reads the tokens from the last "result" of a run log (logs/runs/<id>.jsonl).
// ok = false if the log is missing or has no result.
func LogTokens(path string) (int64, bool) {
	f, err := os.Open(path)
	if err != nil {
		return 0, false
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64*1024), 64*1024*1024) // lines with tool results can be large
	var n int64
	found := false
	for sc.Scan() {
		line := sc.Bytes()
		if !bytes.Contains(line, []byte(`"type":"result"`)) {
			continue
		}
		var ev struct {
			Usage usage `json:"usage"`
		}
		if json.Unmarshal(line, &ev) == nil {
			n, found = ev.Usage.total(), true
		}
	}
	return n, found
}
