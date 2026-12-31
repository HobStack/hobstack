# Avatars

The agents' and the assistant's avatars: shapes, colors, faces, motion. Read before changing this area; keep it up to date.

Done (agent avatars): agents.avatar (migration 073; "" = the letter) = "bot:<shape>:<body #rrggbb>:<eyes #rrggbb>", set only by PUT
/api/agents/{id}/avatar {avatar} (api_agent_avatar.go; SSE "agent"; UpdateAgent never touches it); the assistant's avatar is one too, until the user chooses (persona-logic.js DEFAULT_AVATAR, a white flower), or a picture (PUT
/api/assistant/avatar as JSON, else the multipart picture). The shapes: assets/agents-icons/NN-name.svg -> `node scripts/agent-icons.mjs` -> the sprite
static/agent-shapes.svg (symbols bot-<name>, body currentColor, eyes --bot-eyes; the server checks shapes against it) + SHAPES in bot-logic.js (tested
equal). bot.js botMark puts the sprite in the page once; ui.js agentAvatar(agent, size) draws the avatar or the letter: use it wherever an agent
object is at hand (places with only a name, like Memory or Library "Made by", keep the letter). avatar-picker.js pickAvatar / pickAgentAvatar =
the window, opened from the chat's head, the agent's settings and Assistant settings → Persona. A lead's tab shows its avatar, else the project's mark.

Done (own avatar shapes): (1) the root leads of a new project get an avatar in the creation transaction (store/avatar_shapes.go leadAvatars from CreateProject /
CreateProjectWithTeam; avatars.ForLead: a shape and a color the other agents have the least); existing agents are left alone. (2) The user's own shapes: table avatar_shapes
(migration 074; id my-<12 hex of the content's sha256>, max 100), package internal/avatars (Builtin, Shape, Clean = the only validator: path characters, 6 numbers, #rrggbb, limits;
raw SVG never reaches the server), an avatar names one as "bot:my-...:<body>:<eyes>". Upload SVG… (or a drop on the window): svg-import.js reads the file in a DOMParser document
(shapes, use, transforms, simple <style> rules, a mask's black shapes = eyes; pictures, text, effects are named as left out), shape-logic.js (pure, tested) guesses what each part is
(body / eyes / detail / out), fits it in 100 x 100 and finds the eyes; shape-editor.js marks the parts by click or draws plain eyes (height, apart, size). bot.js putShape makes the four
symbols (bot- / eyes- / happy- / shut-) of an own shape with setAttribute only; loadShapes again on the app event "avatar_shapes". API GET / POST /api/avatar-shapes, DELETE /{id} (409 while
an agent or Kai wears it). On a remote machine's tab an own shape falls back to the project's mark. (3) Describe it… / Change it…: internal/avatardraw (modeled on draft: sonnet, every
built-in tool denied, one tool draw_avatars, Caller.AvatarDrawID, 4 min, one at a time, in memory, Kai's Claude account, cost not in Total cost); POST /api/avatar-drawings {ask, from?},
GET /{id}, POST /{id}/stop, app event "avatar_drawing"; shape-draw.js shows the variants, the chosen one goes through the same editor.

Done (live avatars): bot-live.js liveMark(bot, cls, {place, id, style}) draws an avatar that moves, bot-motion.js (pure, tested) says how. It stands still
unless something happens: idle (nothing moves), under the cursor (hover on its tab / button: the head straightens, the body goes and turns after it, a moment later and softer, and the eyes slide further; how far they go is each shape's own: bot.js eyeRoom reads it from the drawing, bot-logic.js roomOf; blinks; also wakes a paused one),
thinking (a chat run), working (a run on a task), needs (one hop, then the head stays tilted, with the surprised face and an amber "!" at its top left, .bot-bang), paused (shut eyes), the moments done (^ ^)
and error (a shake), hover, click. Used on the tabs, the root lead's chip, the button over a chat, Kai's page / panel / button and the avatar window (agentAvatar(a, size, place), personaMark(cls,
place)); lists and messages keep the still botMark. setBotState(id "a<agent id>" | "kai", state, last run) moves every drawing of one owner; the motion is kept by place + owner, so a redraw goes on.
One loop for all: pace: no frames at all when nothing moves, every frame while reading / thinking (30 a second looked jerky), none with the window hidden or prefers-reduced-motion (still, the paused face stays). The state: team.Doing (memberBrief
doing / lastRun in GET /api/projects) and the app event "doing" at a run's start / end (team.emitDoing); leadState: its own run first, a root lead
also works while anyone of its project's team runs, then what waits on the user (root leads only), then paused.
A body too close to the page color gets a line around (bot-logic faint, .bot-edge). The sprite has per shape bot- / eyes- / happy- / shut- / wow-<name> (scripts/agent-icons.mjs places the drawn faces on the eyes; wowPath in bot-logic.js). Sizes: rail 50 px in a 62 x 60 tab, side 42 px, top 28 px.

Done (the assistant's unread face): assistant_state.seen_id (migration 076; store.AssistantUnread / AssistantSeen): a page that reports its chat open and focused (viewing.js -> Manager.Seen) marks it read, and Status.unread
makes the avatar's state "news" everywhere (one hop, then the face hey-<name>: happy eyes, open smile, the head to the other side). Without an avatar (picture, star) a dot.

Done (moods of the live avatars): five clicks within 2.5 s make one mad for 5 s wherever it is drawn (bot-motion.js clickMotion / isMad, face mad-, a redder body; bot-live.js stops the clicks on its place, the keyboard still works; on the desktop
the page tells the native button "mad" / "calm"). Only the desktop icon: the cursor on it = a hop and happy eyes (touched); dragged around once (0.85 of a turn) within 4 s or shaken (5 turns back within 1.5 s) (hsFloatButton.drag -> spinBy) = dizzy (dizzy-). None with prefers-reduced-motion. Nothing jumps:
stepMotion blends from the last pose over 380 ms when what it does changes, and the faces fade into each other (.bot-face.off in app.css).

Done (signs on the live avatars): one at a time, the most urgent (bot-motion.js leadState / assistantState, FACE, SIGN): "!" needs, "?" asks (only questions wait: waitKind), the plaster hurt (lastRun failed; part of the sprite's hurt- face, as the raised brow of ask-),
the bulb idea (the assistant: an unread suggest_idea card, AssistantNudge.idea / question), "z z" paused (also when only the usage limit waits). bot-live.js SIGNS draws them, still, muted; none while it is mad, dizzy or just done. On the desktop icon keepIn (bot-motion.js, tested) moves a sign back inside the small window, which would cut it when the head leans; a new sign needs its SIGN_BOX.

Done (avatars each stand their own way): bot-logic.js restOf(bot): tilt 14-24 degrees to either side and the eyes aside, from shape + body color, the same in still and live drawings (motion.rest; LEAN only without one).
