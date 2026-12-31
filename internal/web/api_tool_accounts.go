package web

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"strings"

	"hobstack/internal/models"
	"hobstack/internal/store"
)

// More accounts of Grok and Codex (Settings → AI providers): each is a separate login, saved by the tool in the account's
// folder. Claude Code's are in api_accounts.go.

// tool: the provider in the path, with the command installed if needed.
func (s *Server) tool(w http.ResponseWriter, r *http.Request, installed bool) *cliTool {
	if !s.providersAvailable(w) {
		return nil
	}
	t := s.tools[r.PathValue("provider")]
	if t == nil {
		writeErr(w, http.StatusNotFound, "unknown provider")
		return nil
	}
	if installed && t.find(t.home) == "" {
		fail(w, badRequest("Install "+t.name+" first"))
		return nil
	}
	return t
}

func (s *Server) listToolAccounts(w http.ResponseWriter, r *http.Request) {
	t := s.tool(w, r, false)
	if t == nil {
		return
	}
	list, err := s.st.ToolAccounts(t.id)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

// createToolAccount saves the account and opens its login in a terminal.
func (s *Server) createToolAccount(w http.ResponseWriter, r *http.Request) {
	t := s.tool(w, r, true)
	if t == nil {
		return
	}
	var in struct {
		Name string `json:"name"`
	}
	if err := decode(r, &in); err != nil {
		fail(w, err)
		return
	}
	name := strings.TrimSpace(in.Name)
	if err := validAccountName(name); err != nil {
		fail(w, err)
		return
	}
	a, err := s.st.AddToolAccount(t.id, name)
	if errors.Is(err, store.ErrConflict) {
		writeErr(w, http.StatusConflict, "an account named "+name+" already exists")
		return
	}
	if err != nil {
		fail(w, err)
		return
	}
	if err := t.openLogin(a); err != nil {
		log.Printf("%s login: %v", t.id, err) // the account is there; its row has Log in
	}
	writeJSON(w, http.StatusCreated, a)
}

func (t *cliTool) openLogin(a store.ToolAccount) error {
	if err := os.MkdirAll(a.Dir, 0o700); err != nil {
		return err
	}
	return t.login(t.find(t.home), t.loginEnv+"="+a.Dir, "login")
}

func (t *cliTool) accountSignedIn(ctx context.Context, a store.ToolAccount) bool {
	if _, err := os.Stat(a.Dir); err != nil { // its login never opened
		return false
	}
	_, err := t.list(ctx, t.find(t.home), t.home, a.Dir)
	return err == nil
}

func (s *Server) toolAccount(w http.ResponseWriter, r *http.Request, installed bool) (*cliTool, store.ToolAccount) {
	t := s.tool(w, r, installed)
	if t == nil {
		return nil, store.ToolAccount{}
	}
	id, err := pathID(r)
	if err != nil {
		fail(w, err)
		return nil, store.ToolAccount{}
	}
	a, err := s.st.ToolAccount(t.id, id)
	if err != nil {
		fail(w, err)
		return nil, store.ToolAccount{}
	}
	return t, a
}

func (s *Server) loginToolAccount(w http.ResponseWriter, r *http.Request) {
	t, a := s.toolAccount(w, r, true)
	if t == nil {
		return
	}
	if err := t.openLogin(a); err != nil {
		fail(w, badRequest(err.Error()))
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// checkToolAccount asks the tool whether the account is signed in (free: it only lists the models).
func (s *Server) checkToolAccount(w http.ResponseWriter, r *http.Request) {
	if t, a := s.toolAccount(w, r, true); t != nil {
		writeJSON(w, http.StatusOK, map[string]any{"signedIn": t.accountSignedIn(r.Context(), a)})
	}
}

func (s *Server) deleteToolAccount(w http.ResponseWriter, r *http.Request) {
	t, a := s.toolAccount(w, r, false)
	if t == nil {
		return
	}
	if err := s.st.DeleteToolAccount(t.id, a.ID); err != nil {
		fail(w, err)
		return
	}
	if err := os.RemoveAll(a.Dir); err != nil {
		log.Printf("deleting the sign-in of %s account %d: %v", t.id, a.ID, err)
	}
	w.WriteHeader(http.StatusNoContent)
}

// toolAccounts checks accounts chosen in the UI: they must exist; Default (0) is left out.
func (s *Server) toolAccounts(in store.ToolAccounts) (store.ToolAccounts, error) {
	out := store.ToolAccounts{}
	for provider, id := range in {
		if id == 0 {
			continue
		}
		if _, err := s.st.ToolAccount(provider, id); errors.Is(err, store.ErrNotFound) {
			return nil, badRequest("unknown " + models.ProviderName(provider) + " account; reload the page")
		} else if err != nil {
			return nil, err
		}
		out[provider] = id
	}
	return out, nil
}
