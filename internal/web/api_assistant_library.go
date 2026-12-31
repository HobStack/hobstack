package web

import (
	"errors"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"

	"hobstack/internal/assistant"
	"hobstack/internal/library"
	"hobstack/internal/store"
)

// The assistant's own skills and MCP servers (its settings, the tab "Skills & MCP"): what it borrows from Library and what is
// only its own (LibraryItem.AssistantOnly). library/assistant.go says what a run gets out of it.

type ownItemView struct {
	ID          int64          `json:"id"`
	Kind        string         `json:"kind"`
	Name        string         `json:"name"`
	Description string         `json:"description"`
	Own         bool           `json:"own"` // only the assistant's; false = borrowed from Library
	On          bool           `json:"on"`
	Secrets     []secretView   `json:"secrets"`
	SignIn      *ownSignInView `json:"signIn"`   // null = the server needs none
	ReadOnly    bool           `json:"readOnly"` // its changing tools cannot be allowed (Jira)
	Tools       []ownToolView  `json:"tools"`
	ToolsError  string         `json:"toolsError"`
	Checked     bool           `json:"checked"` // its tools were read, or could not be
}

type ownToolView struct {
	store.AssistantTool
	Allowed bool `json:"allowed"`
}

type ownSignInView struct {
	Connected bool   `json:"connected"`
	Own       bool   `json:"own"`     // its own sign-in; false = its Claude account's
	Account   string `json:"account"` // the name of that account
}

func (s *Server) assistantLibraryRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/assistant/library", s.listAssistantLibrary)
	mux.HandleFunc("PUT /api/assistant/library/{item}", s.putAssistantLibrary)
	mux.HandleFunc("DELETE /api/assistant/library/{item}", s.deleteAssistantItem)
	mux.HandleFunc("POST /api/assistant/library/{item}/check", s.checkAssistantItem)
	mux.HandleFunc("POST /api/assistant/library/{item}/oauth/start", s.startAssistantOAuth)
	mux.HandleFunc("DELETE /api/assistant/library/{item}/oauth", s.endAssistantOAuth)
}

func (s *Server) ownItemView(it store.LibraryItem, a store.AssistantItem) (ownItemView, error) {
	v := ownItemView{ID: it.ID, Kind: it.Kind, Name: it.Name, Description: it.Description, Own: it.AssistantOnly, On: a.On,
		Secrets: []secretView{}, Tools: []ownToolView{}, ToolsError: a.ToolsError, Checked: a.CheckedAt != nil,
		ReadOnly: it.Kind == store.KindMCP && library.AlwaysReadOnly(it)}
	own, err := s.st.AssistantSecrets(it.ID)
	if err != nil {
		return v, err
	}
	global, err := s.st.DefaultSecrets(it.ID)
	if err != nil {
		return v, err
	}
	for _, n := range it.Secrets {
		v.Secrets = append(v.Secrets, secretView{Name: n, Set: own[n] != "", Global: own[n] == "" && global[n] != ""})
	}
	for _, t := range a.Tools {
		v.Tools = append(v.Tools, ownToolView{AssistantTool: t, Allowed: !t.Reads && !v.ReadOnly && slices.Contains(a.Allowed, t.Name)})
	}
	if isRemoteMCP(it) && it.Auth == store.AuthOAuth && len(it.Secrets) == 0 {
		account := s.assistantPrefs().AccountID
		k, on, err := s.st.EffectiveAssistantOAuth(it.ID, account)
		if err != nil {
			return v, err
		}
		v.SignIn = &ownSignInView{Connected: on, Own: k.Scope == store.ScopeAssistant, Account: s.accountName(account)}
	}
	return v, nil
}

// assistantItem: what is saved about an item (the zero value = never turned on)
func (s *Server) assistantItem(id int64) (store.AssistantItem, error) {
	rows, err := s.st.AssistantLibrary()
	if err != nil {
		return store.AssistantItem{}, err
	}
	for _, a := range rows {
		if a.ItemID == id {
			return a, nil
		}
	}
	return store.AssistantItem{ItemID: id}, nil
}

// listAssistantLibrary: GET /api/assistant/library, every skill and MCP server it can have: its own, then the published
// ones of Library.
func (s *Server) listAssistantLibrary(w http.ResponseWriter, r *http.Request) {
	if !s.libraryOK(w) {
		return
	}
	own, err := s.st.AssistantOwnItems()
	if err != nil {
		fail(w, err)
		return
	}
	shared, err := s.st.ListLibraryItems("")
	if err != nil {
		fail(w, err)
		return
	}
	rows, err := s.st.AssistantLibrary()
	if err != nil {
		fail(w, err)
		return
	}
	saved := map[int64]store.AssistantItem{}
	for _, a := range rows {
		saved[a.ItemID] = a
	}
	out := []ownItemView{}
	for _, it := range slices.Concat(own, shared) {
		if it.Kind == store.KindTool || it.Status != store.ItemPublished {
			continue // a tool is run with Bash, which the assistant does not have
		}
		v, err := s.ownItemView(it, saved[it.ID])
		if err != nil {
			fail(w, err)
			return
		}
		out = append(out, v)
	}
	writeJSON(w, http.StatusOK, out)
}

// usableItem reads {item}: a published skill or MCP server; it writes the error itself.
func (s *Server) usableItem(w http.ResponseWriter, r *http.Request) (store.LibraryItem, bool) {
	if !s.libraryOK(w) {
		return store.LibraryItem{}, false
	}
	id, err := idValue(r.PathValue("item"))
	if err != nil {
		fail(w, err)
		return store.LibraryItem{}, false
	}
	it, err := s.st.GetLibraryItem(id)
	if err != nil {
		fail(w, err)
		return it, false
	}
	if it.Kind == store.KindTool || it.Status != store.ItemPublished {
		writeErr(w, http.StatusConflict, "only published skills and MCP servers can be given to the assistant")
		return it, false
	}
	return it, true
}

func (s *Server) writeOwnItem(w http.ResponseWriter, it store.LibraryItem) {
	a, err := s.assistantItem(it.ID)
	if err != nil {
		fail(w, err)
		return
	}
	v, err := s.ownItemView(it, a)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, v)
}

// assistantLibraryChanged tells the open pages (assistant.js "library").
func (s *Server) assistantLibraryChanged() {
	s.hub.PublishApp("assistant", assistant.Event{Kind: "library"})
}

// readOwnTools asks the server for its tools in the background (an npx may download it first).
func (s *Server) readOwnTools(it store.LibraryItem) {
	if it.Kind != store.KindMCP {
		return
	}
	account := s.assistantPrefs().AccountID
	go func() {
		if err := s.lib.ReadAssistantTools(it.ID, account); err != nil {
			log.Printf("the assistant's server %s: %v", it.Name, err)
		}
		s.assistantLibraryChanged()
	}()
}

// putAssistantLibrary: PUT /api/assistant/library/{item} {on?, allowed?: the changing tools it may use, the whole list,
// secrets?: {NAME: value}, clear?: [NAME]}.
func (s *Server) putAssistantLibrary(w http.ResponseWriter, r *http.Request) {
	it, ok := s.usableItem(w, r)
	if !ok {
		return
	}
	var in struct {
		On      *bool             `json:"on"`
		Allowed *[]string         `json:"allowed"`
		Secrets map[string]string `json:"secrets"`
		Clear   []string          `json:"clear"`
	}
	if err := decode(r, &in); err != nil {
		fail(w, err)
		return
	}
	if err := checkSecretValues(isRemoteMCP(it), it.Secrets, in.Secrets, in.Clear); err != nil {
		fail(w, err)
		return
	}
	a, err := s.assistantItem(it.ID)
	if err != nil {
		fail(w, err)
		return
	}
	if in.Allowed != nil {
		if library.AlwaysReadOnly(it) && len(*in.Allowed) > 0 {
			fail(w, badRequest("the assistant only reads Jira"))
			return
		}
		for _, name := range *in.Allowed {
			if !slices.ContainsFunc(a.Tools, func(t store.AssistantTool) bool { return t.Name == name && !t.Reads }) {
				fail(w, badRequest(it.Name+" has no tool "+name+" that changes something"))
				return
			}
		}
	}
	on := a.On
	if in.On != nil {
		on = *in.On
	}
	if err := s.st.SetAssistantItem(it.ID, on); err != nil {
		fail(w, err)
		return
	}
	if in.Allowed != nil {
		if err := s.st.SetAssistantAllowed(it.ID, *in.Allowed); err != nil {
			fail(w, err)
			return
		}
	}
	for name, val := range in.Secrets {
		if val == "" { // a field left empty changes nothing
			continue
		}
		if err := s.st.SetAssistantSecret(it.ID, name, val); err != nil {
			fail(w, err)
			return
		}
	}
	for _, name := range in.Clear {
		if err := s.st.SetAssistantSecret(it.ID, name, ""); err != nil {
			fail(w, err)
			return
		}
	}
	if on && (!a.On || len(in.Secrets) > 0) {
		s.readOwnTools(it)
	}
	s.assistantLibraryChanged()
	s.writeOwnItem(w, it)
}

// checkAssistantItem: POST /api/assistant/library/{item}/check reads the server's tools now.
func (s *Server) checkAssistantItem(w http.ResponseWriter, r *http.Request) {
	it, ok := s.usableItem(w, r)
	if !ok {
		return
	}
	if a, err := s.assistantItem(it.ID); err != nil {
		fail(w, err)
		return
	} else if !a.On || it.Kind != store.KindMCP {
		writeErr(w, http.StatusConflict, "only a server that is on can be checked")
		return
	}
	if err := s.lib.ReadAssistantTools(it.ID, s.assistantPrefs().AccountID); err != nil {
		log.Printf("the assistant's server %s: %v", it.Name, err) // the view says why
	}
	s.assistantLibraryChanged()
	s.writeOwnItem(w, it)
}

// giveToAssistant makes a freshly installed item only the assistant's, turned on, with the values of its keys.
func (s *Server) giveToAssistant(it store.LibraryItem, secrets map[string]string) error {
	if err := s.st.SetAssistantOnly(it.ID); err != nil {
		return err
	}
	if err := s.st.SetAssistantItem(it.ID, true); err != nil {
		return err
	}
	for name, val := range secrets {
		if err := s.st.SetAssistantSecret(it.ID, name, val); err != nil {
			return err
		}
	}
	return nil
}

// deleteAssistantItem: DELETE /api/assistant/library/{item} removes an item of its own, with its files, keys and sign-in.
func (s *Server) deleteAssistantItem(w http.ResponseWriter, r *http.Request) {
	it, ok := s.usableItem(w, r)
	if !ok {
		return
	}
	if !it.AssistantOnly {
		writeErr(w, http.StatusConflict, "it is in the Library, for projects too: turn it off instead")
		return
	}
	if err := s.st.DeleteLibraryItem(it.ID); err != nil {
		fail(w, err)
		return
	}
	s.lib.DiscardProposal(it.ID)
	if err := os.RemoveAll(filepath.Join(s.lib.Root, "items", strconv.FormatInt(it.ID, 10))); err != nil {
		log.Printf("the assistant's %s: its files: %v", it.Name, err)
	}
	s.assistantLibraryChanged()
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) ownOAuthItem(w http.ResponseWriter, r *http.Request) (store.LibraryItem, bool) {
	if s.oauth == nil {
		writeErr(w, http.StatusServiceUnavailable, "MCP sign-in is not available")
		return store.LibraryItem{}, false
	}
	it, ok := s.usableItem(w, r)
	if ok && !isRemoteMCP(it) {
		fail(w, badRequest("Only remote MCP servers can sign in."))
		return it, false
	}
	return it, ok
}

// startAssistantOAuth: POST .../oauth/start -> {url}: a sign-in that is only the assistant's.
func (s *Server) startAssistantOAuth(w http.ResponseWriter, r *http.Request) {
	it, ok := s.ownOAuthItem(w, r)
	if !ok {
		return
	}
	s.writeOAuthStart(w, r, store.AssistantConn(it.ID))
}

// endAssistantOAuth: DELETE .../oauth signs its own connection out.
func (s *Server) endAssistantOAuth(w http.ResponseWriter, r *http.Request) {
	it, ok := s.ownOAuthItem(w, r)
	if !ok {
		return
	}
	s.oauth.Invalidate(store.AssistantConn(it.ID), "Disconnected by you.")
	s.writeOwnItem(w, it)
}

// ownSignInChanged: a sign-in the assistant may use was made or lost; after one was made, its tools are read.
func (s *Server) ownSignInChanged(k store.MCPOAuthKey, connected bool) {
	if s.lib == nil || k.Scope == store.ScopeProject {
		return
	}
	a, err := s.assistantItem(k.ItemID)
	if err != nil || !a.On {
		return
	}
	if used, _, err := s.st.EffectiveAssistantOAuth(k.ItemID, s.assistantPrefs().AccountID); connected && err == nil && used == k {
		if it, err := s.st.GetLibraryItem(k.ItemID); err == nil {
			s.readOwnTools(it)
		} else if !errors.Is(err, store.ErrNotFound) {
			log.Printf("the assistant's server %d: %v", k.ItemID, err)
		}
	}
	s.assistantLibraryChanged()
}
