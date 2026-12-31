// live-logic.js: what an agent does now, in words a person reads: one short sentence per tool call, never the tool's name or
// the command. "" = nothing worth saying (the sentence on screen stays). No DOM; tested in scripts/jstest/live.test.mjs.

const TEAM = {
  report_done: "Writing the report", create_task: "Handing out a task", start_task: "Starting a task", take_task: "Taking on a task",
  accept_task: "Accepting the work", send_back: "Asking for changes", list_tasks: "Looking at the tasks", get_task: "Looking at a task",
  review_approve: "Approving the work", review_reject: "Asking for changes", ask_user: "Writing a question for you", notify_user: "Letting you know", remind_user: "Setting a reminder", cancel_reminder: "Cancelling a reminder", run_long_command: "Starting a long command", stop_long_command: "Stopping a long command",
  comment_task: "Writing a comment", attach_files: "Attaching files", delete_files: "Deleting its own files",
  tick_left_for_user: "Updating what is left for you", need_command: "Asking for a command it needs", ask_permission: "Asking for your OK",
  remember: "Saving it to the project's memory", recall: "Checking the project's memory", search_memory: "Checking the project's memory",
  forget: "Tidying the project's memory", add_agent: "Adding an agent", remove_agent: "Removing an agent",
  list_linked_projects: "Looking at the linked projects", ask_project: "Asking another project", reply_to_project: "Answering another project",
  request_project_work: "Asking another project for work", install_mcp: "Asking for a new MCP server", propose_mod: "Proposing a mod", install_theme: "Installing a theme",
  report_tool_problem: "Reporting a problem with a tool", order_tool: "Having a tool made",
  propose_library_item: "Proposing something for the Library", propose_setup: "Putting the proposal together", propose_agent: "Putting the proposal together",
  save_diagram: "Drawing a diagram", brainstorm_answer: "Writing its answer", brainstorm_react: "Writing its reaction",
  // the assistant's own
  get_overview: "Looking over your projects", get_project: "Looking at a project", api_get: "Looking through HobStack", read_help: "Checking the guide", search_help: "Checking the guide",
  read_app_log: "Reading HobStack's log", open_page: "Opening a page", draft_bug_report: "Writing a bug report", get_agent_chat: "Reading a chat", follow_work: "Keeping an eye on the work", stop_following: "Letting go of a task",
  message_agent: "Writing to a lead", answer_question: "Answering a question", decide_task: "Deciding on a task", move_task: "Moving a task", stop_task: "Stopping a task", resume_task: "Starting a task again", delete_task: "Deleting a task",
  create_project: "Creating a project", delete_project: "Deleting a project", update_project: "Changing a project", start_team: "Starting a team", stop_team: "Stopping a team", update_agent: "Changing an agent",
  set_library_item: "Changing the project's Library", install_skill: "Adding a skill", set_stages: "Changing the columns", add_folder: "Adding a folder", update_folder: "Changing a folder", remove_folder: "Removing a folder",
  get_habits: "Looking for what repeats", suggest_idea: "Writing a suggestion", ask_question: "Writing a question for you", decide_suggestion: "Settling a suggestion", remember_fact: "Noting how you like it", forget_fact: "Correcting what it knows",
  start_debate: "Starting a debate", do_action: "Making the change",
  brainstorm_signoff: "Signing the verdict", brainstorm_verdict: "Writing the verdict",
};

// COMMANDS: what a command with no description is about, by its first words; the first that fits
const COMMANDS = [
  [/\b(phpunit|pest|jest|vitest|pytest|playwright|cypress)\b|\b(go|cargo|npm|pnpm|yarn|bun|composer|artisan|make|mvn|dotnet|deno|node)\b[^|;&]*\btest\b/, "Running the tests"],
  [/\b(npm|pnpm|yarn|bun|composer|pip3?|gem|cargo|brew|apt|apt-get)\s+(install|i|ci|add|require|update)\b|\bgo\s+(get|mod)\b/, "Installing packages"],
  [/\b(eslint|prettier|pint|phpstan|gofmt|tsc|ruff|lint)\b|\bgo\s+vet\b/, "Checking the code"],
  [/\b(go|npm|pnpm|yarn|bun|cargo|make|vite|docker)\b[^|;&]*\bbuild\b/, "Building the project"],
  [/^git\s+commit\b/, "Committing the changes"], [/^git\s+push\b/, "Pushing the changes"],
  [/^git\s+(status|diff|show)\b/, "Looking at the changes"], [/^git\s+(log|blame)\b/, "Looking through the history"], [/^git\b/, "Working with git"],
  [/^(docker|docker-compose|podman)\b/, "Working with Docker"], [/\bmigrate\b/, "Updating the database"], [/^(mysql|psql|sqlite3|redis-cli)\b/, "Looking in the database"],
  [/^(cat|head|tail|less|sed\s+-n|wc|jq)\b/, "Reading files"], [/^(ls|tree|pwd|du|stat|file)\b/, "Looking through the folders"],
  [/^(grep|rg|ag|find|fd|ack)\b/, "Searching the project"], [/^(curl|wget|http)\b/, "Checking an address"],
  [/^(rm|mv|cp|mkdir|touch)\b/, "Tidying files"],
];

const base = (path) => String(path || "").split(/[\\/]/).filter(Boolean).pop() || "";
const clip = (text, n) => ([...text].length > n ? [...text].slice(0, n).join("").trimEnd() + "…" : text);

export function actionText(name, input = {}) {
  const i = input || {}, file = base(i.file_path || i.notebook_path);
  switch (name) {
    case "Read": return file ? `${/\.(png|jpe?g|gif|webp|avif|svg)$/i.test(file) ? "Looking at" : "Reading"} ${file}` : "Reading a file";
    case "Edit": case "MultiEdit": case "NotebookEdit": return file ? `Changing ${file}` : "Changing a file";
    case "Write": return file ? `Writing ${file}` : "Writing a file";
    case "Grep": case "Glob": case "LS": return "Searching the project";
    case "WebSearch": return "Searching the web";
    case "WebFetch": return webText(i.url);
    case "Skill": return "Loading a skill";
    case "Bash": return commandText(i);
    case "ToolSearch": case "BashOutput": case "KillShell": return "";
  }
  const mcp = /^mcp__(.+?)__(.+)$/.exec(name || "");
  if (!mcp) return "Working on it";
  if (mcp[1] !== "team") return `Using ${words(mcp[1])}`;
  return TEAM[mcp[2]] || (/hook/.test(mcp[2]) ? "Looking at the project's hooks" : /recurring/.test(mcp[2]) ? "Looking at the recurring tasks" : "Working on it");
}

// doingText: what the assistant does, from its status; "" = nothing worth saying (the sentence on screen stays)
export function doingText(status) {
  const d = status?.doing;
  if (!d) return "";
  const about = ABOUT[/^mcp__team__(.+)$/.exec(d.name || "")?.[1]];
  return d.about && about ? about(clip(d.about, 50)) : actionText(d.name, d.input);
}

// ABOUT: the same with what it is about, when the server knows it (assistant/aside.go aboutOf): a project's, an agent's or a task's name
const at = (what) => `Looking at ${what}`;
const ABOUT = {
  get_project: at, api_get: at, get_task: at, get_agent_chat: (who) => `Reading the chat with ${who}`, message_agent: (who) => `Writing to ${who}`,
  create_task: (p) => `Handing out a task in ${p}`, start_team: (p) => `Starting the team of ${p}`, stop_team: (p) => `Stopping the team of ${p}`,
  update_project: (p) => `Changing ${p}`, update_agent: (who) => `Changing ${who}`, start_debate: (p) => `Starting a debate in ${p}`,
  comment_task: (t) => `Commenting on ${t}`, decide_task: (t) => `Deciding on ${t}`, move_task: (t) => `Moving ${t}`, stop_task: (t) => `Stopping ${t}`, resume_task: (t) => `Starting ${t} again`,
};

// a server's name: "hobstack-library" -> "hobstack library"
const words = (name) => clip(name.replace(/^plugin_/, "").replace(/[_-]+/g, " ").trim(), 40);

function webText(url) {
  try { return `Reading ${new URL(url).hostname.replace(/^www\./, "")}`; } catch { return "Reading a web page"; }
}

// commandText: what Claude itself says the command is for, else a guess by its kind
function commandText({ command, description }) {
  const said = String(description || "").replace(/\s+/g, " ").replace(/\.$/, "").trim();
  if (said) return clip(said[0].toUpperCase() + said.slice(1), 110);
  let c = String(command || "").trim();
  for (let was = ""; was !== c;) { // what comes before the command itself: cd somewhere, NAME=value
    was = c;
    c = c.replace(/^cd\s+("[^"]*"|'[^']*'|\S+)\s*(&&|;|\n)\s*/, "").replace(/^[A-Za-z_]\w*=("[^"]*"|'[^']*'|[^\s;"']*)\s*(&&|;|\n)?\s*/, "");
  }
  return COMMANDS.find(([re]) => re.test(c.split("\n")[0]))?.[1] || "Running a command";
}

// lastAction: the sentence for a message's tool calls, "" = none
export function lastAction(content) {
  return (content || []).filter((b) => b.type === "tool_use").map((b) => actionText(b.name, b.input)).filter(Boolean).pop() || "";
}

// what is only for HobStack at the end of an answer: the quick answers, the bubble's lines
const FOR_HOBSTACK = /\s*<(replies|bubble)>[\s\S]*?(<\/\1>|$)/gi;

// lastSaid: what the agent wrote in it, "" = nothing
export function lastSaid(content) {
  return (content || []).filter((b) => b.type === "text" && b.text.trim()).map((b) => b.text.replace(FOR_HOBSTACK, "").trim()).filter(Boolean).pop() || "";
}
