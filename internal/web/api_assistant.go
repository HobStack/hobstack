package web

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"hobstack/internal/appprefs"
	"hobstack/internal/assistant"
	"hobstack/internal/models"
	"hobstack/internal/store"
)

// maxAssistantText: the longest message the user can send to the assistant.
const maxAssistantText = 8000

// assistantMessagesShown: how many messages GET /api/assistant and GET /api/assistant/messages return at once.
const assistantMessagesShown = 20

// SetAssistant enables the assistant routes.
func (s *Server) SetAssistant(m *assistant.Manager) { s.assistant = m }

func (s *Server) assistantRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/assistant", s.getAssistant)
	s.assistantLibraryRoutes(mux) // api_assistant_library.go
	mux.HandleFunc("GET /api/assistant/messages", s.olderAssistantMessages)
	mux.HandleFunc("POST /api/assistant/messages", s.postAssistantMessage)
	mux.HandleFunc("GET /api/assistant/files/{file}", s.assistantFile)
	mux.HandleFunc("POST /api/assistant/files/{file}/open", s.assistantFile)
	mux.HandleFunc("POST /api/assistant/files/{file}/reveal", s.assistantFile)
	mux.HandleFunc("POST /api/assistant/paths", s.checkPaths) // api_paths.go
	mux.HandleFunc("POST /api/assistant/reveal", s.revealPath)
	mux.HandleFunc("POST /api/assistant/stop", s.stopAssistant)
	mux.HandleFunc("POST /api/assistant/new-chat", s.assistantNewChat)
	mux.HandleFunc("PUT /api/assistant/settings", s.putAssistantSettings)
	mux.HandleFunc("DELETE /api/assistant/follows/{id}", s.stopFollow)
	mux.HandleFunc("GET /api/agents/{id}/work", s.messageWork)
	mux.HandleFunc("PUT /api/assistant/avatar", s.setAssistantAvatar) // api_assistant_avatar.go
	mux.HandleFunc("DELETE /api/assistant/avatar", s.deleteAssistantAvatar)
	mux.HandleFunc("GET /api/assistant/avatar/{file}", s.getAssistantAvatar)
	// the change cards (phase 2): the user's Apply / Drop on a Proposed one, Undo on an applied one
	mux.HandleFunc("POST /api/assistant/batches/{id}/apply", s.assistantApply)
	mux.HandleFunc("POST /api/assistant/batches/{id}/drop", s.assistantBatch((*assistant.Manager).Drop))
	mux.HandleFunc("POST /api/assistant/batches/{id}/never", s.assistantBatch((*assistant.Manager).Never)) // a suggestion: not again
	mux.HandleFunc("POST /api/assistant/batches/{id}/answer", s.assistantAnswer)
	mux.HandleFunc("POST /api/assistant/ideas/look", s.assistantLook)
	mux.HandleFunc("GET /api/assistant/facts", s.assistantFacts)
	mux.HandleFunc("POST /api/assistant/facts", s.saveAssistantFact)
	mux.HandleFunc("PUT /api/assistant/facts/{id}", s.saveAssistantFact)
	mux.HandleFunc("DELETE /api/assistant/facts/{id}", s.deleteAssistantFact)
	mux.HandleFunc("POST /api/assistant/batches/{id}/undo", s.assistantBatch((*assistant.Manager).Undo))
}

// stopFollow: DELETE /api/assistant/follows/{id}; 404 when it is not followed (any more).
func (s *Server) stopFollow(w http.ResponseWriter, r *http.Request) {
	if !s.assistantReady(w) {
		return
	}
	id, err := pathID(r)
	if err == nil {
		err = s.assistant.StopFollowing(id)
	}
	if err != nil {
		fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// messageWork: GET /api/agents/{id}/work?messages=1,2: how the messages to the agent stand, and the tasks they led to. The
// HobStack of another computer asks, for its assistant (assistant/far.go).
func (s *Server) messageWork(w http.ResponseWriter, r *http.Request) {
	if !s.assistantReady(w) {
		return
	}
	id, err := pathID(r)
	if err != nil {
		fail(w, err)
		return
	}
	var ids []int64
	for _, v := range strings.FieldsFunc(r.URL.Query().Get("messages"), func(c rune) bool { return c == ',' }) {
		n, err := strconv.ParseInt(v, 10, 64)
		if err != nil || len(ids) == 500 {
			fail(w, badRequest("messages must be at most 500 message ids"))
			return
		}
		ids = append(ids, n)
	}
	out, err := s.assistant.MessageWork(id, ids)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// assistantBatch: Apply / Drop / Undo on a change card -> the card's new view. 409 when it was already decided;
// 400 with the reason when Undo is refused (changed since) or Apply failed before anything was saved.
func (s *Server) assistantBatch(action func(*assistant.Manager, int64) (assistant.BatchView, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !s.assistantReady(w) {
			return
		}
		id, err := pathID(r)
		if err != nil {
			fail(w, err)
			return
		}
		v, err := action(s.assistant, id)
		switch {
		case errors.Is(err, assistant.ErrBatchState):
			writeErr(w, http.StatusConflict, err.Error())
		case errors.Is(err, store.ErrNotFound):
			fail(w, err)
		case err != nil:
			fail(w, badRequest(err.Error()))
		default:
			writeJSON(w, http.StatusOK, v)
		}
	}
}

// assistantApply: Apply on a change card; the body may carry {keys: {NAME: value}} for an MCP server that needs keys
// (typed on the card, passed to the install, never saved with the batch).
func (s *Server) assistantApply(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Keys map[string]string `json:"keys"`
		Page assistant.Page    `json:"page"` // where the user is: the assistant may go on from there
	}
	if r.ContentLength != 0 {
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&in); err != nil {
			fail(w, badRequest("invalid body"))
			return
		}
	}
	s.assistantBatch(func(m *assistant.Manager, id int64) (assistant.BatchView, error) {
		return m.ApplyFrom(id, in.Keys, in.Page)
	})(w, r)
}

// assistantReady answers 503 and returns false when SetAssistant was not called.
func (s *Server) assistantReady(w http.ResponseWriter) bool {
	if s.assistant == nil {
		writeErr(w, http.StatusServiceUnavailable, "the assistant is not available")
		return false
	}
	return true
}

// assistantPrefs: the saved assistant block (the zero value when nothing was chosen yet).
func (s *Server) assistantPrefs() appprefs.Assistant {
	if s.app == nil {
		return appprefs.Assistant{}
	}
	if a := appprefs.Load(s.app.root).Assistant; a != nil {
		return *a
	}
	return appprefs.Assistant{}
}

// getAssistant: GET /api/assistant -> {status, mode, prefs, spend, messages (the last ones), more, batches, follows, suggestions}.
func (s *Server) getAssistant(w http.ResponseWriter, r *http.Request) {
	if !s.assistantReady(w) {
		return
	}
	state, err := s.st.AssistantState()
	if err != nil {
		fail(w, err)
		return
	}
	msgs, more, err := s.st.AssistantPage(state.ChatFrom, 0, assistantMessagesShown)
	if err != nil {
		fail(w, err)
		return
	}
	prefs := s.assistantPrefs()
	st := s.assistant.Status()
	writeJSON(w, http.StatusOK, map[string]any{
		"status":         st,
		"mode":           st.Mode,
		"prefs":          prefs,
		"defaultPersona": appprefs.DefaultPersona, // what the Persona form shows until the user writes their own
		"spend": map[string]any{
			"month": state.SpendMonth, "monthUsd": state.SpendMonthUSD, "totalUsd": state.SpendTotalUSD,
		},
		"messages":    msgs,
		"more":        more,                      // older ones: GET /api/assistant/messages?before=
		"batches":     s.assistant.Batches(msgs), // the change cards the rows show
		"follows":     s.assistant.Follows(),
		"suggestions": s.assistant.Suggestions(), // all that wait, for the work column
	})
}

// olderAssistantMessages: GET /api/assistant/messages?before=<id> -> {messages, more, batches}: the ones before it in this chat.
func (s *Server) olderAssistantMessages(w http.ResponseWriter, r *http.Request) {
	if !s.assistantReady(w) {
		return
	}
	before, err := strconv.ParseInt(r.URL.Query().Get("before"), 10, 64)
	if err != nil || before < 1 {
		writeErr(w, http.StatusBadRequest, "before must be a message id")
		return
	}
	state, err := s.st.AssistantState()
	if err != nil {
		fail(w, err)
		return
	}
	msgs, more, err := s.st.AssistantPage(state.ChatFrom, before, assistantMessagesShown)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"messages": msgs, "more": more, "batches": s.assistant.Batches(msgs)})
}

// postAssistantMessage: POST /api/assistant/messages {text, page, about} (or a form: text, page as JSON, about, files) -> {message: the saved row, status}. The status is
// read after Send, so a run that could not start answers working false with its error (the "status" event went
// out before this answer, and the page must not overwrite it with a guess).
func (s *Server) postAssistantMessage(w http.ResponseWriter, r *http.Request) {
	if !s.assistantReady(w) {
		return
	}
	var in struct {
		Text  string         `json:"text"`
		Page  assistant.Page `json:"page"`
		About int64          `json:"about"` // the suggestion it replies to
	}
	var uploads []*multipart.FileHeader
	if strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/form-data") {
		var err error
		if uploads, err = s.readUploads(w, r); err != nil {
			fail(w, err)
			return
		}
		in.Text = r.FormValue("text")
		if err := json.Unmarshal([]byte(r.FormValue("page")), &in.Page); err != nil {
			fail(w, badRequest("invalid page"))
			return
		}
		in.About, _ = strconv.ParseInt(r.FormValue("about"), 10, 64)
	} else if err := decode(r, &in); err != nil {
		fail(w, err)
		return
	}
	text := strings.TrimSpace(in.Text)
	if text == "" && len(uploads) == 0 {
		fail(w, badRequest("write a message"))
		return
	}
	if utf8.RuneCountInString(text) > maxAssistantText {
		fail(w, badRequest("the message is too long (8000 characters at most)"))
		return
	}
	files, err := saveAssistantFiles(s.assistant.FilesDir(), uploads)
	if err != nil {
		fail(w, err)
		return
	}
	msg, err := s.assistant.SendAbout(text, in.Page, in.About, files...)
	if err != nil {
		removeAssistantFiles(s.assistant.FilesDir(), files)
	}
	if errors.Is(err, assistant.ErrClosed) {
		writeErr(w, http.StatusServiceUnavailable, err.Error())
		return
	} else if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"message": msg, "status": s.assistant.Status()})
}

// saveAssistantFiles copies the attached files to dir; when one fails, those before it are deleted.
func saveAssistantFiles(dir string, uploads []*multipart.FileHeader) ([]store.AssistantFile, error) {
	var out []store.AssistantFile
	if len(uploads) > 0 {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return nil, err
		}
	}
	for _, fh := range uploads {
		name := store.CleanFileName(fh.Filename)
		f := store.AssistantFile{Name: name, Stored: store.StoredName(name), Mime: uploadMime(fh, name)}
		var err error
		if f.Size, err = copyUpload(fh, filepath.Join(dir, f.Stored)); err != nil {
			removeAssistantFiles(dir, out)
			return nil, err
		}
		out = append(out, f)
	}
	return out, nil
}

func removeAssistantFiles(dir string, files []store.AssistantFile) {
	for _, f := range files {
		os.Remove(filepath.Join(dir, f.Stored))
	}
}

// assistantFile: GET /api/assistant/files/{file}, POST .../open and .../reveal; only a file a message has.
func (s *Server) assistantFile(w http.ResponseWriter, r *http.Request) {
	if !s.assistantReady(w) {
		return
	}
	a, err := s.st.AssistantFile(r.PathValue("file"))
	if err != nil {
		fail(w, err)
		return
	}
	path := filepath.Join(s.assistant.FilesDir(), filepath.Base(a.Stored))
	if r.Method == http.MethodPost {
		s.openLocal(w, r, a.Name, "", path)
		return
	}
	f, err := os.Open(path)
	if err != nil {
		writeErr(w, http.StatusNotFound, "the file is missing from disk")
		return
	}
	defer f.Close()
	serveStored(w, r, f, a.Name, a.Mime, time.Time{}, r.URL.Query().Get("download") == "1")
}

func (s *Server) stopAssistant(w http.ResponseWriter, r *http.Request) {
	if !s.assistantReady(w) {
		return
	}
	if err := s.assistant.Stop(); err != nil {
		fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// assistantNewChat: POST /api/assistant/new-chat; 409 while a run works.
func (s *Server) assistantNewChat(w http.ResponseWriter, r *http.Request) {
	if !s.assistantReady(w) {
		return
	}
	if err := s.assistant.NewChat(); errors.Is(err, assistant.ErrWorking) {
		writeErr(w, http.StatusConflict, err.Error())
		return
	} else if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// putAssistantSettings: PUT /api/assistant/settings {mode?, model?, effort?, accountId?, hidden?, contextLimit?, name?, persona?, followOff?, ideasOff?, ideasMax?}. Only the
// given fields change; every other field of app.json stays as it was.
func (s *Server) putAssistantSettings(w http.ResponseWriter, r *http.Request) {
	if !s.assistantReady(w) {
		return
	}
	if s.app == nil {
		writeErr(w, http.StatusServiceUnavailable, "not available")
		return
	}
	var in struct {
		Mode      *string `json:"mode"`
		Model     *string `json:"model"`
		Effort    *string `json:"effort"`
		AccountID *int64  `json:"accountId"`
		Hidden    *bool   `json:"hidden"`
		FollowOff *bool   `json:"followOff"`
		IdeasOff  *bool   `json:"ideasOff"`
		IdeasMax  *int    `json:"ideasMax"` // suggestions a day, 0 = the default
		Bubble    *string `json:"bubble"`   // "" | "ai" | "off"
		// -1 = never, 0 = the default (150K), else 10000..1000000 tokens
		ContextLimit *int64 `json:"contextLimit"`
		// the persona; "" = the default (the picture has its own routes, api_assistant_avatar.go)
		Name    *string `json:"name"`
		Persona *string `json:"persona"`
	}
	if err := decode(r, &in); err != nil {
		fail(w, err)
		return
	}
	if in.Mode != nil {
		if err := (&appprefs.Assistant{Mode: *in.Mode}).Clean(); err != nil {
			fail(w, badRequest(err.Error()))
			return
		}
	}
	if in.Bubble != nil {
		if err := (&appprefs.Assistant{Bubble: *in.Bubble}).Clean(); err != nil {
			fail(w, badRequest(err.Error()))
			return
		}
	}
	if in.IdeasMax != nil {
		if err := (&appprefs.Assistant{IdeasMax: *in.IdeasMax}).Clean(); err != nil {
			fail(w, badRequest(err.Error()))
			return
		}
	}
	if in.ContextLimit != nil {
		if err := (&appprefs.Assistant{ContextLimit: *in.ContextLimit}).Clean(); err != nil {
			fail(w, badRequest(err.Error()))
			return
		}
	}
	var persona appprefs.Assistant // the checked name and text
	if in.Name != nil {
		persona.Name = *in.Name
	}
	if in.Persona != nil {
		persona.Persona = *in.Persona
	}
	if err := persona.Clean(); err != nil {
		fail(w, badRequest(err.Error()))
		return
	}
	if in.Model != nil && *in.Model != "" && !models.Valid(*in.Model) {
		fail(w, badRequest("unknown model"))
		return
	}
	if in.Effort != nil && *in.Effort != "" && !models.ValidEffort(*in.Effort) {
		fail(w, badRequest("unknown effort"))
		return
	}
	if in.AccountID != nil && *in.AccountID != 0 {
		if _, err := s.st.Account(*in.AccountID); err != nil {
			fail(w, badRequest("that Claude account does not exist"))
			return
		}
	}
	var out appprefs.Assistant
	err := appprefs.Update(s.app.root, func(p *appprefs.Prefs) {
		a := appprefs.Assistant{}
		if p.Assistant != nil {
			a = *p.Assistant
		}
		if in.Bubble != nil {
			a.Bubble = *in.Bubble
		}
		if in.Mode != nil {
			a.Mode = *in.Mode
		}
		if in.Model != nil {
			a.Model = *in.Model
		}
		if in.Effort != nil {
			a.Effort = *in.Effort
		}
		if in.AccountID != nil {
			a.AccountID = *in.AccountID
		}
		if in.Hidden != nil {
			a.Hidden = *in.Hidden
		}
		if in.FollowOff != nil {
			a.FollowOff = *in.FollowOff
		}
		if in.IdeasOff != nil {
			a.IdeasOff = *in.IdeasOff
		}
		if in.IdeasMax != nil {
			a.IdeasMax = *in.IdeasMax
		}
		if in.ContextLimit != nil {
			a.ContextLimit = *in.ContextLimit
		}
		if in.Name != nil {
			a.Name = persona.Name
		}
		if in.Persona != nil {
			a.Persona = persona.Persona
		}
		p.Assistant = &a
		out = a
	})
	if err != nil {
		fail(w, err)
		return
	}
	s.assistant.SettingsChanged(out) // the other open pages follow (mode, the floating button)
	writeJSON(w, http.StatusOK, out)
}

// InternalGet runs a GET on the app's own routes without the network (the assistant's api_get tool). It gives up
// after 10 s, so a streaming route can never hold a tool call.
func (s *Server) InternalGet(path string) (int, []byte) {
	return s.InternalDo(http.MethodGet, path, nil)
}

// InternalDo runs a request on the app's own routes without the network, through the same guard and handlers as the
// UI (the assistant's changes: Apply and Undo go through exactly the checks and side effects of the pages). body is
// sent as JSON (nil = no body). It gives up after 10 s.
// AssistantName: how the history names the assistant on what it did for the user ("Created by you (via Raphael)")
const AssistantName = appprefs.DefaultAssistantName

// viaKey marks a request InternalDo makes for the assistant (a context value: a browser cannot set it).
type viaKey struct{}

// viaOf: AssistantName on a request the assistant made through InternalDo, "" otherwise
func viaOf(r *http.Request) string {
	v, _ := r.Context().Value(viaKey{}).(string)
	return v
}

func (s *Server) InternalDo(method, path string, body any) (int, []byte) {
	if s.handler == nil {
		return http.StatusServiceUnavailable, []byte(`{"error":"not ready"}`)
	}
	// installs probe an MCP server (30 s) or fetch a skill from GitHub: the longest of the routes it calls
	ctx, cancel := context.WithTimeout(context.WithValue(context.Background(), viaKey{}, AssistantName), 2*time.Minute)
	defer cancel()
	var rd io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return http.StatusBadRequest, []byte(`{"error":"bad body"}`)
		}
		rd = bytes.NewReader(data)
	}
	req, err := http.NewRequestWithContext(ctx, method, path, rd)
	if err != nil {
		return http.StatusBadRequest, []byte(`{"error":"bad path"}`)
	}
	req.Host = "127.0.0.1"
	if method != http.MethodGet {
		req.Header.Set("Content-Type", "application/json")
	}
	mark := s.markVia(method, path)
	rec := httptest.NewRecorder()
	s.handler.ServeHTTP(rec, req)
	if rec.Code < 300 {
		mark()
	}
	return rec.Code, rec.Body.Bytes()
}

var viaPathRe = regexp.MustCompile(`^/api/(tasks|questions)/(\d+)(/|$)`)

// markVia: call before a request the assistant makes on a task or a question; the func it returns, called after it
// succeeded, marks the steps it added to the task's history "(via Raphael)".
func (s *Server) markVia(method, path string) func() {
	m := viaPathRe.FindStringSubmatch(path)
	if method == http.MethodGet || m == nil {
		return func() {}
	}
	id, _ := strconv.ParseInt(m[2], 10, 64)
	taskOf := func() int64 {
		if m[1] == "tasks" {
			return id
		}
		if q, err := s.st.GetQuestion(id); err == nil && q.TaskID != nil {
			return *q.TaskID
		}
		return 0 // a question asked in chat: its answer makes the task
	}
	var last int64
	if task := taskOf(); task != 0 {
		last, _ = s.st.LastTaskEventID(task)
	}
	return func() {
		task := taskOf()
		if task == 0 {
			return
		}
		if err := s.st.MarkTaskEventsVia(task, last, "You", AssistantName); err != nil {
			log.Printf("history of task %d: %v", task, err)
		}
	}
}
