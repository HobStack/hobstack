# Projects, folders and the wizard

How it works and why, moved from CLAUDE.md. Read before changing this area; keep it up to date.

Done (wizard, spec in docs/superpowers/specs/2026-09-30-foreman-setup-wizard-design.md): "New project" (the AI wizard; since
2026-12-16 the only way Projects offers to create one: the hand-filled form #/new still opens from its address, unlinked):
a Claude analyst (read-only) reads the folder and proposes the project and the team through the MCP tool propose_setup;
the user edits the proposal and creates everything in one transaction. Package: internal/setup.
The analysis runs in the background (sessions only in memory): it appears on Projects as a card (Analyzing / Ready / Failed), reopened through #/setup/<id>.

Done (folders, spec in docs/superpowers/specs/2026-09-30-foreman-multi-folder-design.md): a project has one or more
folders (table project_folders; the first is the default). Each agent works and writes in its own folder (agents.folder_id,
NULL = the first), reads the rest through --add-dir. The wizard proposes teams and context per folder.

Done (wizard per folder, spec in docs/superpowers/specs/2026-09-30-foreman-folder-setup-design.md): "Set up agents with AI"
on a folder of an existing project; the analyst proposes the folder's context and new agents under an existing agent,
added with store.AddAgents.

Done (chat in the wizard, spec in docs/superpowers/specs/2026-09-30-foreman-wizard-chat-design.md): at step 3, the panel
"HobStack" resumes the analyst's session (--resume) and changes the proposal on request, with Undo.

Done (AI draft for a new agent, spec in docs/superpowers/specs/2026-10-08-foreman-agent-draft-design.md): the package
internal/draft, a short read-only run with the propose_agent tool; the New agent page fills in the untouched fields.
The cost does not count in Total cost.

Done (project categories): projects.category (migration 027, free text, max 40; "work" takes the spelling of an
existing category). On Projects: filters All / <category> / Uncategorized (the choice in localStorage "hobstack-category") and
grouping the table by categories; the search also searches in the category. The Category field (category.js, categoryInput) has the list of
existing categories with the number of projects, open on focus, plus "Create "X""; it is in the project form and at step 3
of the wizard (POST /api/projects/setup takes category). Step 3 of the wizard (new project only) also has "Linked projects" (setup.js linksPicker): the
chosen category's projects as toggles plus "Link another project…" for the rest (setup-links-logic.js linkChoices, tested; form.links survives
rebuilds of step 3); POST /api/projects/setup takes links [ids] (max 50, each checked before anything is created, duplicates dropped) and links
them after the project exists (a failed link is logged). With a category, the "Link a project" list in the project form shows only projects from the
same category (existing links stay; it is rebuilt when you change the field). The category label on the row (visible when you filter or search; click
= filter) and in the project header (click = Projects filtered).

Done (shell for code agents): the wizard (setup.safeTools = write, shell, git) proposes shell to agents that write or test
code, so they can run their tests and the build; web stays only with the user (and in the wizard's chat). The new agent from the
canvas starts with write + shell, like the New agent form.

Done (folder used by another project): GET /api/folder-overlap?path=&project= (web/folder_overlap.go, tested: the other
projects whose folder is the same, holds the path or sits in it; ~ expanded, relative paths ignored) and folder-overlap.js
overlapNote(input, exceptId): an amber note under a folder path in the wizard's step 1 and the project form's Folders
("This folder is already in the project <link>", "inside a folder of", "holds a folder of"), re-checked as you type /
Browse. Only a warning: two projects on one folder can be on purpose.

Done (tabs in Instructions, shown as "Settings" in the UI since the hooks work: the button on the project's top bar, the breadcrumb, the tab title and the hints say Settings; code and docs still call it Instructions): the page #/p/<id>/edit has the tabs General (Brief, Folders) | Team (How the team works, Agent
sessions) | Linked projects | Commands | Skills | MCP servers | Tools (Tools only when the project has tools), centered, no side column;
General and Team in two columns from 1200 px, the other tabs one column (max 880 px). The first four are panes of the one form (Save sends them all; an invalid field shows its tab first), the Library ones
show the number turned on; ?tab=team|links|commands|skills|mcp|tools in the address (changed through replaceState, the panes stay in
the page, so unsaved fields are not lost). libraryInstalls(pid, kind, onRows).

Done (New project asks where it starts): step 1 of the wizard is setup-start.js (setup-start-logic.js tested): A folder on this computer | A git repository | From scratch, nothing chosen at first, then only what that needs;
model and account under Options. The description is required only when there is nothing to read (setup.EmptyDir: no files or only .git; GET /api/setup/folder?path= -> {exists, empty}), else it is an optional note. Git: POST /api/setup/clone
{url, dir} (devstate.RepoURL: https / http / ssh / git / git@host: and owner/repo = GitHub, never local paths or ext::; devstate.Clone into <dir>.cloning-<hex>, renamed at the end, an existing folder with files refused, the user's own git access, no
password prompts) answers one JSON object per line ({progress} ..., then {path, empty} or {error, command, git}: devstate.CloneError says what to do, on which computer, with the command that signs git in); closing the request cancels it. Create goes to #/p/<id>/chat, where the root lead's first message (web.leadHello, only with
setupId, so not for projects the assistant makes) asks what to start with; no run is started for it. The folder mode (agents for a folder of a project) keeps its own step 1.
The chat beside the proposal (step 3, hobstack-chat.js) is the assistant's: its name, picture and personality (setup.Manager.Persona, set by web.SetSetup; chatTurn puts them in the turn, so the analyst's session and its system
prompt stay), a conversation of its own, not the one of #/kai; the Ask Kai button hides while it is on the page.

Done (git from the start): a new project's empty folders become repositories (web.startGit, on only through SetStartRepos in main; devstate.StartRepo: init.defaultBranch or main, .gitignore, "First commit"; not inside another repository, a folder with files is left alone;
setup.EmptyDir counts .git + .gitignore as empty). A repository with no remote (GitState.hasRemote) has the address form in the Git panel: POST /git/{folder}/connect {url, commit} (commit of the changed files, remote add origin, pushWithHooks; a push not made takes the remote out
again; devstate.ConnectError says why). Worktrees: devstate/worktrees.go, "N worktrees" in the bar and a tab in the Git panel (branch, folder, changed files, last commit; read only).
