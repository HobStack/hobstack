package web

import (
	"encoding/json"
	"strings"
	"testing"

	"hobstack/internal/remote"
)

func TestMachinesAPI(t *testing.T) {
	e := setup(t)
	if code, _ := e.do(t, "GET", "/api/machines", nil); code != 503 {
		t.Fatalf("without SetMachines: %d", code)
	}
	m := remote.New(t.TempDir())
	t.Cleanup(m.Close)
	e.srv.SetMachines(m)

	code, raw := e.do(t, "POST", "/api/machines", map[string]any{"name": "", "target": "-oProxyCommand=x"})
	if code != 400 || !strings.Contains(string(raw), "Name") {
		t.Fatalf("%d %s", code, raw)
	}
	code, raw = e.do(t, "POST", "/api/machines", map[string]any{"name": "Box", "target": "me@box", "auto": false})
	if code != 201 {
		t.Fatalf("%d %s", code, raw)
	}
	var st remote.Status
	json.Unmarshal(raw, &st)
	if st.State != remote.StateOff || st.RemotePort != 7777 || st.LocalPort < remote.FirstLocalPort {
		t.Fatalf("%+v", st)
	}
	_, raw = e.do(t, "GET", "/api/machines", nil)
	if !strings.Contains(string(raw), `"name":"Box"`) || !strings.Contains(string(raw), `"sshFound"`) {
		t.Fatal(string(raw))
	}
	if code, _ := e.do(t, "POST", "/api/machines/nope/connect", nil); code != 404 {
		t.Fatalf("unknown machine: %d", code)
	}
	if code, _ := e.do(t, "POST", "/api/machines/"+st.ID+"/fly", nil); code != 404 {
		t.Fatalf("unknown action: %d", code)
	}
	if code, _ := e.do(t, "DELETE", "/api/machines/"+st.ID, nil); code != 204 {
		t.Fatalf("delete: %d", code)
	}
	if _, raw := e.do(t, "GET", "/api/info", nil); !strings.Contains(string(raw), `"version"`) {
		t.Fatal(string(raw))
	}
}
