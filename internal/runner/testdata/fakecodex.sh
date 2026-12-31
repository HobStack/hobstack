#!/bin/sh
# fake codex for tests: plays back a recorded run (codex 0.180.0) and what the guard wrote during it.
case "$1" in
login) [ -s "$CODEX_HOME/auth.json" ]; exit ;;
debug) echo '{"models":[{"slug":"gpt-6-luna","display_name":"GPT-6-Luna","visibility":"list"},{"slug":"inner","visibility":"hide"}]}'; exit ;;
esac
case "$FAKE_CODEX" in
lost)
  cat > /dev/null
  echo "Error: thread/resume failed: no rollout found" >&2
  exit 1
  ;;
show)
  cp "$CODEX_HOME/config.toml" "$SHOW_DIR/config.toml"
  cat > "$SHOW_DIR/turn"
  echo "$CODEX_API_KEY|$CLAUDE_CODE_OAUTH_TOKEN|$HOBSTACK_AGENT" > "$SHOW_DIR/env"
  echo "$*" > "$SHOW_DIR/args"
  cat "$CODEX_HOME/auth.json" > "$SHOW_DIR/auth"
  echo '{"type":"thread.started","thread_id":"t1"}'
  echo '{"type":"turn.completed","usage":{"input_tokens":10,"output_tokens":2}}'
  ;;
*)
  cat > /dev/null
  [ -z "$FAKE_CALLS" ] || cat "$FAKE_CALLS" >> "$CODEX_HOME/hobstack-calls.jsonl"
  cat "$FAKE_CODEX"
  ;;
esac
