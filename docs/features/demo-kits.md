# Demo kits and screenshots

How it works and why, moved from CLAUDE.md. Read before changing this area; keep it up to date.

Done (pictures in README): the board (hero, under the description) and the section "## Screenshots" (task, team, chat, projects) from
docs/images/*.png. The pictures come from the landing page (hobstack-landing/app/src/assets/hs-*.png), shrunk with sips to 1600 px
width (~1.6 MB all); they are design captures with demo data ("Meridian Auto"), not from the real app.

Done (promo demo kit, W-73 from Probe Videos): agentdash/.demo/ (gitignored) is an isolated demo instance. run.sh starts it with
HOME=.demo/home on port 7788, a fake claude in fakebin/ that streams stream-json and calls the app's own MCP, and HTTP(S)_PROXY on the closed
127.0.0.1:9, so there's no network. seed/ fills an empty DB through internal/store (`run.sh reset|stop|status`). promo-kit/ has brand.md
(palette, fonts, taglines, do-not list), flows.md (exact labels with file:line), 23 screenshots at 2x, 7 MP4s and the logos. Nothing
changed in internal/ or cmd/; the only repo change is the /.demo/ line in .gitignore.

Done (linked-projects demo shots, W-191 and W-192 from Hobstack Landing): .demo/linked/ is a second isolated demo (own HOME, port 7789, built
from tag v1.7.1): Storefront linked with Mobile App, Payments API and Marketing Site. Its README has the steps to recreate the three PNGs in
screenshots/linked-projects-v2/ (W-192, richer tasks); the W-191 set in screenshots/linked-projects/ is kept, but the kit no longer makes it.
The task window names the linked project and W-N; the linked T-N shows only in the board tag.

Done (landing demo clips, W-193 from Hobstack Landing): .demo/clips/ is a copy of that kit built from tag v1.7.2 on port 7790; one seed state
per clip, and the fake claude makes real MCP calls (start_task, create_task, request_project_work). It records 7 loops (MP4, WebM, poster,
GIF for 1/3/5) and 3 stills into screenshots/demo-clips/ (README there). Frames are 2x Page.captureScreenshot shots; the cursor is an overlay.

Done (demo names, W-194 from Hobstack Landing): the landing stills, theme previews and clips use real project names (Storefront = Fernly,
Payments API = Sorrel, Mobile App = Tansy, Marketing Site = Yarrow, ...). Output in screenshots/demo-clips/fernly/, in the landing repo's folders
(README there). Kits, both v1.7.2: .demo/clips/run-fernly.sh (clips, port 7790) and .demo/fernly/ (stills and themes, port 7791).

Done (1.8 landing stills, W-195 from Hobstack Landing): 7 hs-v18-*.png (machines, add machine, remote projects, remote tab, bell, task
comment at 2564x1524; menu bar crop at 1022x598) in screenshots/demo-clips/fernly-18/src/assets/, README with the exact UI labels and the
differences. Kit .demo/v18/kit/ builds tag v1.8.4: local instance 7793, "studio-mac" = a second instance on 7792 behind a fake ssh (fakebin)
that rewrites the real host name and home paths. The SSH box under Machines reads the real Mac, so it stays out of frame. The menu bar
shot needs the user's real screen (run.sh menubar starts one demo instance with its own H); ask the user before doing it again.
W-196 added hs-v18-projects-remote-b.png (3 local + 3 studio-mac projects) from seed layout `LAYOUT=b sh run.sh start`; v1.8.4 lists
local projects first and remote rows can't be starred, so fewer local projects (not an edited image) lift the remote rows.
W-197 added hs-v18-machines-2.png and hs-v18-projects-2machines.png with two remote machines: `LAYOUT=c sh run.sh start` adds a third
instance "office-pc" (port 7794, dev@office.local); the fake ssh accepts only the two demo targets. The host names wrap at the hyphen in
machines-2 because a smaller zoom would bring the real-Mac SSH box into the frame.
W-198 added hs-v18-usage-limit.png (bell) and hs-v18-usage-limit-board.png: `sh run.sh limit` seeds accounts Work and Personal, and the
fake claude fails Sorrel's run with the real limit message, so the app's own limitHit makes the card. "USAGE LIMIT" shows only on the board.

Done (story shots, W-203 from Hobstack Landing): screenshots/demo-clips/hobstack-story/ has the Hooks pages of the demo projects HobStack,
HobStack Landing and HobStack Bot, one After push rule each, plus crops (README there). Kit .demo/story/kit/ builds tag v1.8.5, port 7796.
The rules are staged, not copied from the real projects. The task-in-Review shot was dropped by the user: the change it describes (project
statuses by events instead of a call every 5 seconds) was not found in the code or the git history.
