# Chat, code views and the code explorer

How it works and why, moved from CLAUDE.md. Read before changing this area; keep it up to date.

Done (colored code and modified files, spec in docs/superpowers/specs/2026-10-09-foreman-code-view-design.md):
highlight.js 11.9.0 (common ES build, 36 languages, static/vendor/highlight, BSD-3) through static/js/highlight.js (languageFor,
highlightInto, highlightLine; no coloring over 5000 lines / 500 KB) in markdown, diffs (changes.js: diffBlock) and
previews. The Modified tab on a task (GET /api/tasks/{id}/modified, with the sub-tasks) and the file modal (file-view.js,
GET /api/tasks/{id}/file?path=&task=): the file as it is now on disk, only paths from task_changes, through os.OpenRoot, max 1 MB,
binary = NUL in the first 8 KB; the added/modified/deleted marks from store.FileMarkers (the fragments applied in order;
exact=false without line numbers / truncated / Write without fragments). Opened from Modified, "View file" from Changes and the
+/- file names in reports; Esc closes only the file modal.

Done (files only at the top): the "Changes" summary above the tabs is the only list of files (GET /modified, with the
sub-tasks; the first 3, "N more files" expands them) and opens the file modal directly; the Changes and Modified tabs
are gone, the commands run are in the Commands tab (only when there are any). The file modal has on the left the list of modified
files (grouped by folders, the up/down arrows move between them), File/Diff stays when the file changes.

Done (code explorer, spec in docs/superpowers/specs/2026-10-12-hobstack-code-explorer-design.md): Cmd/Ctrl+P or the
"Code explorer" item in the project's Open menu opens code-explorer.js (read-only): tree by folders (lazy drawing, state in
localStorage "hobstack-code-<pid>"), search by name, colored code. GET /api/projects/{id}/tree (the list from @, with
truncated/error) and /code-file?folder=&path= (only paths from the list, cache invalidated once, readIn + isBinary). Click / Shift+click
on numbers selects lines: Copy reference (path:42-50, the folder prefix with several folders), Ask <agent> puts
"@path:42-50 " in chat (prefillChat; the path as for @). Cmd+C with no selected text = the reference, Cmd+Shift+C = the path.
The shortcuts use modKey (Cmd on macOS, Ctrl elsewhere). A deleted file disappears from the list (cache invalidated on 404,
git ls-files --deleted subtracted); a submodule / special file comes with notRegular (readIn refuses what is not a regular file).
Search in a file in the explorer (Cmd/Ctrl+F or Find): "N of M", Enter / Shift+Enter, Aa, max 2000 results; the matches
are marked with <mark> in the already colored text nodes (wrapRange), Cmd/Ctrl+Enter selects the result's line (Copy
reference / Ask); it resumes when the file changes, Esc closes only the search.
Preview in the explorer: images (png, jpg, gif, webp, avif, bmp, ico) and SVGs are seen directly (SVG with the explorer's Code button), HTML
pages only at the Preview button, in an isolated iframe. GET /api/projects/{id}/raw/{folder}/{path...} (the path in the URL, so the page finds its relative CSS / JS / pictures;
only files from the folder's list, os.OpenRoot, max 50 MB, CSP sandbox without
allow-same-origin: opaque origin, it does not touch the HobStack API).
Markdown files (.md / .markdown) get a Preview button too (the choice is kept: "md" in "hobstack-code-<pid>"): md-doc.js draws
them as a document with el() only (raw HTML never becomes HTML; HTML blocks keep their text and <img>), from md-doc-logic.js parseDoc
(tested: headings, tables, nested / task lists, quotes, code, front matter, reference links; the chat keeps its minimal md.js). Relative
images load through /raw (only files from the list), links to other files of the folder open them in the explorer (#anchor scrolls to the
heading, GitHub-style ids), external links open in the browser, links to files outside the list stay dotted text.

Done (@ in chat): in the chat with an agent, @ opens the list of the project's code files (package internal/codefiles:
git ls-files with .gitignore, otherwise a walk without node_modules/vendor/dist/build/hidden folders; max 20000 per folder,
cache 30 s; GET /api/projects/{id}/code-files?q=&agent=); choosing writes @path (relative to the agent's folder, absolute
in the others), the agent reads the file by itself. UI: static/js/mentions.js.
@ also works in the comment on a task: ?task= puts first the files modified by the task and by sub-tasks (label
"changed", the most recent first, no duplicates), with paths relative to the folder of the agent that receives the comment.

Done (pasted images): Cmd+V with an image in chat (it already existed), in the New task form (adds to Files) and anywhere in the task
modal (uploads to Files, like Upload; not on deleted tasks); static/js/paste.js (onPasteFiles: text pastes normally, the
generic name "image.png" becomes screenshot-HHMMSSmmm.png; fileThumb / releaseThumb: thumbnails on a blob URL in chips and in the list).

Done (readable chat): the user's messages stay plain text, but the ``` blocks become colored code (md.userText); a user message over 12 lines / 1200 characters and
the agents' code blocks over 18 lines are shown collapsed (md.collapsible,
the .fold* classes: 10 / 14 lines, "Show all · N lines"). The input field grows with the text up to min(45vh, 360px).

Done (several pasted files): Firefox gives the page only the first file copied from Finder / Explorer (verified with Firefox 157;
Chrome gives them all). On a paste with files, paste.js (fromSystem) asks the server for the files in the system clipboard
(package internal/clipfiles: JXA / NSPasteboard on macOS, PowerShell Get-Clipboard -Format FileDropList on Windows,
wl-paste / xclip text/uri-list elsewhere; max 50) through POST /api/clipboard/files and /api/clipboard/file (only POST with JSON;
the content only for a path that is in the clipboard right now, a regular file, max 50 MB). They are taken from there only if there are
more than the browser gave and among them is the browser's first file; otherwise (screenshot, error) the browser's
stay. Works in chat, New task and the task modal.

Done (clean chat): the team's notifications (KindEvent: approvals, reports, send-backs) appear in chat only as a
short row (up to the first ": ", max 200; workspace.js eventNode), with T-N clickable to the task; the whole text stays in
Conversation on the task. The markdown code blocks (diffs too) and the user's messages have the Copy button (md.js codeBlock). A ``` block is drawn as a diff only when labelled diff / patch, or unlabelled with an @@ hunk or both "+ " and "- " lines (md-block-logic.js isDiffBlock, tested): a list in a block stays text.

Done (visual files, spec in docs/superpowers/specs/2026-11-08-hobstack-visual-files-design.md): at the end of a run on a
task, the images / SVGs / PDFs created in the run are attached by themselves (team.attachVisuals, max 10 x 10 MB); the MCP tool
attach_files (all agents; on a task = task_files, in chat = an agent message with attachments); no duplicates for an
unchanged file; the rule howVisuals. task_files.source / attachments.source (migration 035); Open / Show in Finder (Explorer) on
the files in Files and in chat (POST .../open|reveal, the original while it exists, otherwise the copy; Open only safe types); SVG with preview as <img>.
Pictures in chat open in a modal (image-viewer.js: the arrows move between the pictures in chat, Esc / click on the background closes,
Open / Show in Finder / Download), not in another tab.
Paths in chat messages (paths.js: in text and `code`, not in ``` blocks) become a link if they exist in the project: POST
/api/projects/{id}/paths verifies them (absolute only in the project's folders and its files; relative to the agent's folder,
then to the others; a relative path in the project's files, or a bare name of a file attached to a task (the newest
<task>/<16 hex>-<name>, web.attachedFile); a name / a tail that matches a single file from the list; :line ignored), click = POST /reveal
(the file selected in Finder / Explorer, a folder opens; a file outside the code list of a CanOpen type has "open" in the /paths
response, and its click sends {open: true}: it opens with its app, Cmd/Ctrl+click still reveals). A file from the code list (the /paths response has folder + file, web.codeRef)
opens in the code explorer at the line from the path (Checkout.tsx:42 selected and centered; openCodeExplorer start / goTo);
Cmd/Ctrl+click stays Show in Finder; folders and files outside the list still go to Finder. Ranges (:64-68) are recognized and
selected. Paths are also searched in the linked projects, after the project's own (resolveIn, linkedFolders); a file from
there has "project" in the response and opens that project's explorer, with the agents from here for Ask (absolute path).

Done (replies in the agent chat): Reply on an agent's message (hover / focus; workspace.js startReply) puts a bar above the field (Replying to <agent> + the excerpt, × / Esc drops it); POST /api/agents/{id}/messages takes replyTo (JSON, or a multipart field with files). team.UserReply checks it is a KindMsg of the same agent's chat (else ErrReplyTarget, 400) and saves messages.reply_to + reply_quote (migration 065; store.QuoteOf, max 600 characters, cut at a word); the turn shows "User, replying to this earlier message of the chat:" with the excerpt as > lines, then the text (team.texts). The reply draws the quote above its bubble (.msg-quote, click = scroll to the original with a highlight, or a toast when it is not loaded). UserMessage = UserReply with 0.

Done (skills from chat, spec in docs/superpowers/specs/2026-11-28-hobstack-chat-skills-design.md): in the chat with an agent,
`/` as the first character opens the list of the skills turned on in the project (GET /api/projects/{id}/skills, from library.Build.Skills:
exactly what goes into the plugin; held 30 s in workspace.js). Choosing writes "/<name> ". When the run starts, team.requestedSkills
looks for "/<name>" (and /hobstack-library:<name>) at the start of the messages written by the user (runOpts.Asks = team.userAsks from the
run's notes; the agents' notes do not ask for skills; with a new session on the task also the chat request that started the task) and
adds library.RequestedLine (loads the skill with Skill and follows it for that message); an unknown /x stays text. mentions.js
has a shared picker (attachPicker) for @ and / (attachSkills, slashAt, filterSkills: starts with, then contains).
