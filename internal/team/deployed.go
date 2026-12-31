package team

import (
	"fmt"
	"log"
	"net/http"
	"regexp"
	"strings"
	"time"

	"hobstack/internal/hooks"
	"hobstack/internal/store"
)

// After a hook put the project in production: the first time, the user is asked for the address where the work can be
// tried live (once per project, in the root lead's name; also with Full autonomy, where the agents themselves may not
// ask). It is kept in the project's memory, so every agent knows it. After each later deploy HobStack opens the address
// itself, and the root lead only hears of it when it does not answer as it should.

// deployAddressKey: the memory entry with the address.
const deployAddressKey = "deploy.address"

// deployWaits: how long after a deploy the address is opened; it is a problem only when every try finds one (containers
// need a moment to come up). A variable for the tests.
var deployWaits = []time.Duration{5 * time.Second, 20 * time.Second, 45 * time.Second}

// Deployed: a hook that puts the project in production went through (hooks.Notifier). It does not wait.
func (n *HookNotifier) Deployed(projectID int64, hook string) {
	go func() {
		if err := n.t.afterDeploy(n, projectID, hook); err != nil {
			log.Printf("project %d: after the deploy %s: %v", projectID, hook, err)
		}
	}()
}

func (t *Team) afterDeploy(n *HookNotifier, projectID int64, hook string) error {
	address := t.deployAddress(projectID)
	if address == "" {
		return t.askDeployAddress(projectID, hook)
	}
	problem := ""
	for _, wait := range deployWaits {
		time.Sleep(wait)
		if problem = openAddress(address); problem == "" {
			return nil
		}
	}
	return n.NoteToRoot(projectID, fmt.Sprintf("The deploy %q went through, but %s does not work now: %s (tried %d times). "+
		"Find out why (the logs, what the deploy changed), then tell the user what is broken and the fix you propose. Change nothing in production by yourself.",
		hook, address, problem, len(deployWaits)))
}

// openAddress opens the address and says what is wrong with the answer ("" = it works; a page that asks to sign in does too).
func openAddress(address string) string {
	client := http.Client{Timeout: 15 * time.Second}
	res, err := client.Get(address)
	if err != nil {
		return err.Error()
	}
	res.Body.Close()
	if res.StatusCode >= 500 || res.StatusCode == http.StatusNotFound {
		return "it answers " + res.Status
	}
	return ""
}

var (
	webAddressRe = regexp.MustCompile("(?i)https?://[^\\s<>\"'`)\\]]+")
	bareHostRe   = regexp.MustCompile("(?i)(?:^|[\\s(\"'`])((?:[a-z0-9](?:[a-z0-9-]*[a-z0-9])?\\.)+[a-z]{2,}(?::\\d+)?(?:/[^\\s<>\"'`)\\]]*)?)")
)

// addressIn: the first web address of a text; a plain "shop.example.com" counts too. "" = none.
func addressIn(text string) string {
	address := webAddressRe.FindString(text)
	if address == "" {
		if m := bareHostRe.FindStringSubmatchIndex(text); m != nil && !strings.HasPrefix(text[m[3]:], "@") { // not the start of an email
			address = "https://" + text[m[2]:m[3]]
		}
	}
	return strings.TrimRight(address, ".,;:!?")
}

// deployAddress: the project's production address, from its memory ("" = not known).
func (t *Team) deployAddress(projectID int64) string {
	m, err := t.st.GetMemoryByKey(projectID, deployAddressKey)
	if err != nil || m.DeletedAt != nil || m.Expired(time.Now()) {
		return ""
	}
	return addressIn(m.Body + "\n" + m.Summary) // the text first: a long address is cut in the summary
}

// askDeployAddress asks the user where the work can be tried live, once per project (dismissed = not asked again).
func (t *Team) askDeployAddress(projectID int64, hook string) error {
	t.work.Lock()
	defer t.work.Unlock()
	seed := fmt.Sprintf("deploy-address:%d", projectID)
	if asked, err := t.st.SeedDone(seed); err != nil || asked {
		return err
	}
	root, ok, err := t.rootOf(projectID)
	if err != nil || !ok {
		return err
	}
	q := store.Question{ProjectID: projectID, AgentID: root.ID, RunID: store.DeployQuestionRun,
		Text: fmt.Sprintf("At what address can the live version be tested?\n\n%q just put the project in production. "+
			"I'll test it there now, and HobStack opens the address after every deploy to see that it works.", hook)}
	if err := t.st.AddQuestion(&q); err != nil {
		return err
	}
	if err := t.st.MarkSeed(seed); err != nil {
		return err
	}
	t.note(projectID, root.ID, clip("Asked you: "+q.Text), true)
	t.emit(projectID, "question", q)
	return nil
}

// keepDeployAddress saves the address from the user's answer in the project's memory and returns what the lead does
// with it; "" when the answer has none (the lead then reads the answer as any other).
func (t *Team) keepDeployAddress(q store.Question, answer string) string {
	address := addressIn(answer)
	if address == "" {
		return ""
	}
	w := store.MemoryWrite{Key: deployAddressKey, Summary: "Production address, for testing after a deploy: " + address, AuthorName: "You"}
	store.ShortenMemorySummary(&w)
	m, _, _, err := t.st.SetMemory(q.ProjectID, w, true)
	if err != nil {
		log.Printf("project %d: keep the production address: %v", q.ProjectID, err)
		return ""
	}
	t.emit(q.ProjectID, "memory", map[string]int64{"id": m.ID})
	return "\nHobStack saved it in the project's memory (" + deployAddressKey + "). Now test there what the last deploy changed: only look, change nothing in production. " +
		"Then tell the user in a line or two what works and what does not."
}

// hooksTurnMax: at most this many hooks in the turn; list_hooks has them all.
const hooksTurnMax = 12

// hooksTurn: what happens by itself in this project, so an agent does not ask the user for something a hook already does
// (a deploy above all), nor does it a second time. In the turn, so changing a hook keeps the sessions. The hooks on
// Claude Code's own events are left out: they concern single tool calls.
func (t *Team) hooksTurn(p store.Project) string {
	list, err := t.st.ListHooks(p.ID)
	if err != nil {
		log.Printf("project %d: hooks for the turn: %v", p.ID, err)
		return ""
	}
	stages, _ := t.st.ListStages(p.ID)
	var lines []string
	more, deploys := 0, false
	for _, h := range list {
		if !h.Enabled || store.IsClaudeHookEvent(h.Event) {
			continue
		}
		if len(lines) == hooksTurnMax {
			more++
			continue
		}
		line := "- " + hookWhen(h, stages, p.Folders) + ": " + fmt.Sprintf("%q", h.Name)
		if h.Action == store.HookActionInstruction {
			line += " (an instruction HobStack sends to the agent)"
		} else {
			if hooks.Deploys(h.Name, h.Text) {
				line += ", this is the deploy"
				deploys = true
			}
			line += ", runs " + clipRunes(strings.Join(strings.Fields(h.Text), " "), 200)
		}
		lines = append(lines, line)
	}
	if len(lines) == 0 {
		return ""
	}
	if more > 0 {
		lines = append(lines, fmt.Sprintf("- %d more: list_hooks", more))
	}
	text := "Hooks of this project. HobStack runs them by itself, on this computer:\n" + strings.Join(lines, "\n") +
		"\nNever ask the user to do by hand what a hook does, and do not do it a second time yourself; when it matters, say that it happens by itself."
	if deploys {
		text += " So whatever starts the deploy hook (e.g. the push) puts the work in production: do it only when that is wanted."
	}
	return text
}

// hookWhen: when a rule runs, in words.
func hookWhen(h store.Hook, stages []store.Stage, folders []store.Folder) string {
	when := map[string]string{
		store.HookTaskCreated: "When a task is created", store.HookReportSent: "When a report is sent", store.HookSentBack: "When a task is sent back",
		store.HookNeedsYou: "When a task needs the user", store.HookRunFailed: "When a run fails",
		store.HookGitBeforeCommit: "Before a commit", store.HookGitAfterCommit: "After a commit", store.HookGitBeforePush: "Before a push",
		store.HookGitAfterPush: "After a push", store.HookGitRemoteCommits: "When new commits appear on the remote", store.HookGitNewVersion: "When a new tag appears on the remote",
	}[h.Event]
	switch h.Event {
	case store.HookBeforeMove:
		when = "Before a task moves from " + columnText(h.FromCol, stages) + " to " + columnText(h.ToCol, stages)
	case store.HookEnteredColumn:
		when = "When a task enters " + columnText(h.Column, stages)
	}
	if h.Branch != "" {
		when += " (" + h.Branch + ")"
	}
	if h.FolderID != nil {
		for _, f := range folders {
			if f.ID == *h.FolderID {
				when += " in the folder " + f.Name
			}
		}
	}
	return when
}
