# Kai's persona Implementation Plan (part 2 of 4)

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task-by-task.

**Goal:** the user gives the assistant a name, an avatar and a personality.

**Architecture:** name and text live in app.json `assistant`, the image in `<data>/assistant-avatar`. The system prompt is
built from the prefs; a run keeps the hash of the prompt it started with. In the UI one module (persona.js) holds the name
and the avatar, and everything that names Kai reads it.

**Tech Stack:** Go (stdlib), vanilla JS modules, `node --test`.

**Spec:** docs/superpowers/specs/2026-12-27-hobstack-kai-general-assistant-design.md, Part 2

## Global Constraints
- Name 1 to 40 characters on one line (default Kai); text up to 4000; empty = today's prompt, byte for byte.
- The rules come after the persona and win; the mode, the tools and what always asks stay enforced by the server.
- The route stays `#/kai` and the history stays "via Kai". English, no new dependencies, tests before code, no push.

## Review Focus
- A persona saved while an answer is running: the next message starts a fresh session (Task 1).
- HTML, emoji and diacritics in the name (Tasks 1, 4). A 40-character name in every layout (Task 4).
- Unsaved text survives another setting's change and a failed save (Task 3).
- Two open tabs show the new name at once (Task 4).

### Tasks
- [ ] 1. `appprefs.Assistant` name / persona / avatar with checks; `promptFor(prefs)`; each run keeps its hash.
- [ ] 2. PUT / DELETE / GET `/api/assistant/avatar`, sharing the image checks with the project avatars.
- [ ] 3. Settings → Assistant → Persona: avatar, name, text with counter, examples, Save, Reset to Kai.
- [ ] 4. The name and the avatar everywhere Kai is named, live in every tab.
- [ ] 5. Guide, docs/themes.md, every test and build, browser check, review.
