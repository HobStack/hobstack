#!/bin/sh
# fake grok for tests: plays back a recorded run (grok 2.0.31), or fails the way grok does when nobody is signed in.
case "$FAKE_GROK" in
signedout)
  echo "Error: Not signed in. To authenticate without a browser, run:" >&2
  echo "  grok login --device-code" >&2
  exit 1
  ;;
show)
  # what the run received: the turn, the environment and the config file
  cp "$GROK_HOME/config.toml" "$SHOW_DIR/config.toml"
  cat > "$SHOW_DIR/turn"
  echo "$GROK_AUTH_PATH|$CLAUDE_CODE_OAUTH_TOKEN|$HOBSTACK_AGENT" > "$SHOW_DIR/env"
  echo '{"type":"result","subtype":"success","is_error":false,"result":"ok","stop_reason":"end_turn","session_id":"g1"}'
  ;;
*)
  cat > /dev/null
  cat "$FAKE_GROK"
  ;;
esac
