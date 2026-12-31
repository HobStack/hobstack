# Project memory, code notes and the map

How it works and why, moved from CLAUDE.md. Read before changing this area; keep it up to date.

Done (project memory, spec in docs/superpowers/specs/2026-11-27-hobstack-project-memory-design.md): facts and
decisions with a key (area.topic), a one-line summary (max 140), optional text (max 4000), author, task and history
(project_memory / project_memory_versions, migration 043; store/memory.go, max 200 active per project). The MCP tools
remember / recall / search_memory / forget (team/memory.go) for all agents, and in chat; not for the draft, wizard, brainstorming.
The index (prompt.MemoryIndex: pinned, then recent; max 40 rows / 3000 characters, "N more") goes into the turn next to the Library
lines, not into the system prompt (sessions stay); brainstorming sees it without tools. The rule howMemory in the system prompt.
An entry pinned by the user cannot be changed / deleted by agents (an error that tells them to notify the user); a write on a
deleted key revives it unpinned, and Restore / Undo keep the pin. API /api/projects/{id}/memory, /api/memory/{id}...
(409 on an existing key); the Memory tab (memory.js, #/p/<pid>/memory/<id>: a table Key / Fact / Agent / Task / When with a filter by key area
(the part before the first "."), and an inspector on the right with the selected entry, Edit / Lock / Delete inline and the history;
container queries: below 1080 px of width, e.g. with the agent drawer open, the inspector sits above the table), the SSE event "memory". The active list has inIndex
(prompt.MemoryIndexShown, the same limits as the index); when they do not all fit, the tab shows the warning "The memory index is
full" and the label "When it matches" on the entries left out. Verified with claude
2.1.332: the lead saved a decision from chat by itself, and a new session answered from the index.

Done (code notes, spec in docs/superpowers/specs/2026-12-10-hobstack-code-notes-design.md): project memory also holds code notes, short maps of
how a flow or area of the code works, so agents read less code. Migration 055: project_memory.kind ('rule' = every old entry | 'code'), paths (JSON
[{folder, path}], max 20, a file or a folder), confirmed_at; project_memory_versions.paths; project_memory_runs (store/notes_runs.go). One key space,
the kind is fixed at creation (a write of the other kind is MemoryKindError, 400 through the API; a duplicate key on POST is ErrMemoryExists, 409); code notes are always permanent (the store forces ttl 0); rules keep MaxMemoryEntries 200, code notes MaxCodeNotes 300.
store/code_notes.go resolves paths (absolute, "<folder name>/path" or relative to the writer's folder / the first folder; one folder never strips a
folder-name prefix, with several the prefix wins unless that target is missing and the home-relative path exists), refuses a new path that does not
exist (the ones a note already had stay) and computes staleness: Done tasks with task_changes on the note's paths accepted after confirmed_at, or
missing paths (amber badge, task refs). The MCP tools remember / recall / search_memory take kind and paths (search is ranked by words and
paths; recall shows the paths and the staleness; only a write confirms a note, an unchanged one included, which also moves its task_id so the writer's own task never flags it); the turn (prompt/memory.go) lists the rules index as before plus code
note hints for the task's files, and the rule howCodeNotes (in the system prompt: read the note first, write one after learning a flow) makes each agent start a new Claude session once after the update. internal/codenotes: the init run ("Map the code into memory" /
"Refresh code notes"), modeled on cartograph: read-only sonnet run started only by the user, one per project, 30 min, works with the team stopped,
only remember (code) / forget (code only) / search_memory / recall, author "HobStack", its cost not in Total cost; the last run is saved
(notes_runs). API: kind / paths on POST /api/projects/{id}/memory and PUT /api/memory/{id}, entries with kind, pathLabels (folder names), confirmedAt,
stale {tasks, missingLabels}, POST /api/memory/{id}/confirm, GET /api/projects/{id}/memory/map (-> {status, last}, not inside GET /memory), POST .../memory/map
(409 while running) and .../map/stop; the SSE event memory. UI (memory.js, memory-logic.js, tested): a Rules | Code switch with counts, paths and the stale
badge on rows, in the inspector paths that open the code explorer, Mark as checked, Edit with a folder select per path, the init button, status
with Stop and the last run's summary; the index-full warning applies only to rules.
Code areas (short design in docs/superpowers/specs/2026-12-11-hobstack-notes-coverage-design.md): codenotes.Areas splits the folders'
code files (git ls-files) into areas (the project folder and containers such as app / src / internal / Domains split into subfolders, 300+
files split too, under 3 files left out, tests / vendor / lang / docs skipped, max 80); a code note covers an area when one of its paths is the
area or inside it. The init turn lists the areas with their notes and asks for every area to be covered (biggest uncovered first, one note
per main flow over 60 files). The areas live only in the turn: the UI shows no coverage, only the notes the run wrote. A project just created
(POST /api/projects, the wizard / package create) whose folders have at least one code area starts the init run by itself
(web.autoMapCode, in the background; an empty folder starts nothing).

Done (project map, spec in docs/superpowers/specs/2026-11-29-hobstack-project-map-design.md): the Map tab (#/p/<pid>/map/<key>,
static/js/map.js + static/map.css, both loaded with the tab) shows named Mermaid diagrams of how the project works, with markdown notes.
They are drawn on request by the cartographer (package internal/cartograph, modeled on internal/draft): a read-only run (Read / Glob /
Grep / LS + the MCP tools save_diagram / delete_diagram, Caller.MapRunID), one per project, 10 min timeout, works with the team stopped,
with --add-dir on the project's other folders and the linked projects' folders; the turn lists the folders with ids and the traffic between
the projects (store.LinkTraffic). Modes: full (Generate / Refresh; may delete), one (Refresh this), ask (+ Draw…, or the "What should it draw?" field on the empty page), fix (Fix with AI, with the
browser's parse error). Migration 045: project_diagrams (key, title, mermaid, notes, nodes JSON; max 12 per project) and project_maps
(drawn_at only after a successful full run, the last model and cost, last_error). Staleness per diagram (store.DiagramStaleness): tasks
done now with task_changes whose latest accepted / user_accepted is after the diagram's updated_at; amber from 5. Nodes with a file open the
code explorer (a linked project's file opens that project's explorer). API /api/projects/{id}/map (GET, POST {mode, key, ask, error, model},
/stop, DELETE /diagrams/{key}); the SSE event "map". Mermaid 11.17.2 (MIT) vendored in static/vendor/mermaid, securityLevel strict.
The canvas reaches the bottom of the window (notes under it); on open a small diagram is scaled up to fill it (fitView growOnly; a
large one stays at scale 1) until the user zooms / pans (view.moved); Fit fits it fully; Full screen (setFull) puts the title row +
canvas over the page (z 25, under the modals), refitted, Esc exits.

Done (memory that is read more): a summary over 140 characters from an agent is cut at a word and kept whole at the start of the text (store.ShortenMemorySummary; the user's own writes are still refused). prompt.CodeNotesForTask gives the text of the code notes on the task's files
(changed by its thread, or named in its title / description: pathWords, noteNamed), max 3 and 5000 characters; the others stay lines. When the rules index does not fit, matchingFirst puts the ones that match the task (in chat: the user's messages) right after the locked ones and the agent's lessons.
