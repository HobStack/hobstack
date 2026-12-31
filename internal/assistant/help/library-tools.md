# Library: tools
Tools are small scripts agents run in a project; agents usually propose them and you publish the good ones to reuse elsewhere.

Open: Library → Tools (`#/library/tools`). Per project: project Settings → Tools (`#/p/{project}/edit?tab=tools`; the tab shows
only when the project has tools). One tool's page: `#/library/item/{item}`.

## How tools arrive
- An agent proposes a tool; it appears as a card in the agent's chat ("Share to Tool library?") and under
  "Proposed · needs you" on the Library page, with the command it runs and its code.
- Each tool brings its own test (`test.sh`). HobStack runs it before you see the card; a tool that fails goes back to the agent.
  The card says "Its test passed and nothing risky was found." or what to know first (commands your rules ask about or block, the
  network, a file that cannot be read, why it was not tested).
- **Review** the code first. Then **Publish** (on in its own project), **Publish for all projects**, **Keep in <project>** (not shared: it stays installed only in this project) or **Decline**.
- **+ New tool** adds one by hand (the "New tool / skill / server" form, **Create and publish**).

- The assistant can have a tool made by itself: when a project's agents ran the same commands 5 times or more, it gives the
  project's lead the task, at most one a day. You decide on the finished tool. Turn its suggestions off to stop this.

## Tools that repair themselves
- When a tool fails or lacks something, the agent makes a new version. If its test passes and it asks for nothing more than
  the one in use, it is published at once in every project that uses it (a line in the agent's chat and on the task says so).
- If it asks for more (a key, another website, a command your rules stop), it waits in Needs you as "New version of a tool":
  **Review** shows what changes, then **Publish** or **Decline**. Until then everyone keeps the version in use.
- Tool's page → **Versions** → **Use again** goes back to an older version in every project that follows the tool.

## A project that is a tool
Project Settings → General → **This project is a tool** (`#/p/{project}/edit`): for a tool too big for one script. Its team
publishes it to the Library and publishes the new versions; problems other projects have with it reach its lead as tasks, with no
approval and no link between the projects. Only its own team changes it. Works while its team is started.

## A tool's page
Usage (How agents call it, Recent use, Installed in), Code, Versions, Default for all projects, Global keys, Unpublish.
A published version is fixed; a new one goes to the projects that take the latest. In a project's Settings an item
shows "Latest vN" or "Pinned vN", with "Update to vN" when a newer version exists.

## Common problems
- "Tools with secrets are off on Windows.": a tool that needs secrets cannot run on Windows.
- The test failed on Publish: read the error, ask the agent to fix the tool, or Publish without test if you trust it.
