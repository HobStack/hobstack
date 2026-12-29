package web

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"hobstack/internal/devstate"
	wizard "hobstack/internal/setup"
	"hobstack/internal/store"
)

// setupFolder: GET /api/setup/folder?path= -> {exists, empty}: New project asks what to build only for an empty folder.
func (s *Server) setupFolder(w http.ResponseWriter, r *http.Request) {
	path, err := expandHome(strings.TrimSpace(r.URL.Query().Get("path")))
	if err != nil {
		fail(w, err)
		return
	}
	info, statErr := os.Stat(path)
	exists := filepath.IsAbs(path) && statErr == nil && info.IsDir()
	writeJSON(w, http.StatusOK, map[string]bool{"exists": exists, "empty": exists && wizard.EmptyDir(path)})
}

// cloneBeat: a line at least this often, so no browser gives up on a slow clone
const cloneBeat = 10 * time.Second

// setupClone: POST /api/setup/clone {url, dir} brings a git repository to this computer, for New project. The answer is one
// JSON object per line while git works: {progress}, then {path, empty} or {error, command, git} (command = what helps in a terminal). Closing the request cancels the clone.
func (s *Server) setupClone(w http.ResponseWriter, r *http.Request) {
	var in struct {
		URL string `json:"url"`
		Dir string `json:"dir"` // the repository's own folder; "" = <workspaces>/<name>
	}
	if err := decode(r, &in); err != nil {
		fail(w, err)
		return
	}
	url, name, err := devstate.RepoURL(in.URL)
	if err != nil {
		fail(w, badRequest(err.Error()))
		return
	}
	dir, err := expandHome(strings.TrimSpace(in.Dir))
	if err != nil {
		fail(w, err)
		return
	}
	if dir == "" {
		dir = filepath.Join(s.dirs.Workspaces, name)
	}
	if !filepath.IsAbs(dir) {
		fail(w, badRequest("the folder must be an absolute path: "+dir))
		return
	}
	dir = filepath.Clean(dir)

	w.Header().Set("Content-Type", "application/x-ndjson")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	var mu sync.Mutex
	say := func(v any) {
		mu.Lock()
		defer mu.Unlock()
		json.NewEncoder(w).Encode(v)
		if f, ok := w.(http.Flusher); ok {
			f.Flush()
		}
	}
	say(map[string]string{"progress": ""})
	stop, done := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(done)
		t := time.NewTicker(cloneBeat)
		defer t.Stop()
		for {
			select {
			case <-stop:
				return
			case <-t.C:
				say(map[string]string{"progress": ""})
			}
		}
	}()
	last := ""
	err = devstate.Clone(r.Context(), url, dir, func(line string) {
		if line != last {
			last = line
			say(map[string]string{"progress": line})
		}
	})
	close(stop)
	<-done // nothing writes after the handler returned
	if errors.Is(err, context.Canceled) {
		return
	}
	if err != nil {
		out := map[string]string{"error": err.Error()}
		var ce *devstate.CloneError
		if errors.As(err, &ce) {
			out["command"], out["git"] = ce.Command, ce.Git
		}
		say(out)
		return
	}
	say(map[string]any{"path": dir, "empty": wizard.EmptyDir(dir)})
}

// SetStartRepos: a new project's empty folders become git repositories (on in the app, off in tests).
func (s *Server) SetStartRepos(on bool) { s.startRepos = on }

// startGit makes the new project's empty folders git repositories, ready for a remote (the Git panel connects one). A folder
// with files in it is the user's: untouched. A failure is only logged, the project works without git.
func (s *Server) startGit(p store.Project) {
	if !s.startRepos {
		return
	}
	for _, f := range p.Folders {
		if !wizard.EmptyDir(f.Path) {
			continue
		}
		if err := devstate.StartRepo(context.Background(), f.Path); err != nil {
			log.Printf("project %d: git in %s: %v", p.ID, f.Path, err)
		}
	}
}

// Lead's first message in a project the wizard made: the talk goes on there.
const (
	helloCode    = "The team is ready, and we know the project from the analysis. What do we start with?"
	helloScratch = "The team is ready, and the project's goal is what you described. What do we build first?"
)

// leadHello puts the root lead's first message in its chat.
func (s *Server) leadHello(p store.Project, team []store.Agent) {
	text := helloScratch
	for _, f := range p.Folders {
		if !wizard.EmptyDir(f.Path) {
			text = helloCode
		}
	}
	for _, a := range team {
		if a.ParentID != nil || a.Detached {
			continue
		}
		if err := s.st.AddMessage(&store.Message{ProjectID: p.ID, AgentID: a.ID, Kind: store.KindMsg, Author: a.Name, Text: text, Delivered: true}); err != nil {
			log.Printf("setup: first message in project %d: %v", p.ID, err)
		}
		return
	}
}
