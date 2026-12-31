# A terminal in the project page

Status: the prototype was approved by the user on 2026-12-31 ("let's take it to the end"), without an "Open in iTerm" button.

## Why
The user wants to run their own commands (tests, artisan, git) without leaving HobStack, with the shell and the tools they already have installed.

## Goals
- A panel in the project page with the user's own shell, opened in the project's path (its first folder, without asking); several at once; they survive changing the page.
- macOS and Windows.
- An agent cannot use it to get past the command rules.

## Non-goals
- Showing another program's window (iTerm) inside HobStack: macOS does not allow it.
- A button that opens the external terminal (dropped by the user).
- Taking over an agent's session; saved commands per project; a terminal from another machine or a future cloud relay.

## Approaches
1. **xterm.js + a pseudo-terminal in the Go binary (chosen).** Next to the board, the user's shell; costs two Go libraries, xterm.js and a WebSocket.
2. Open the installed terminal in the folder. Small, no dependencies, but it only saves a `cd`. Dropped.

## Decisions
- Only the app's own window can use it, through a key it gives its page. HobStack is used as a program, not as a site. The price: no terminal
  in a browser, so none on Linux until it has a window.
- The automatic update waits for a running command; a manual update and Quit ask.

How it works: docs/features/terminal.md.
