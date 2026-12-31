import test from "node:test";
import assert from "node:assert/strict";
import { repoName, joinPath, cloneText, foldersState } from "../../internal/web/static/js/setup-start-logic.js";

test("the folder's name comes from the repository's address", () => {
  for (const [typed, want] of [["owner/repo", "repo"], ["https://github.com/owner/my.app.git", "my.app"], ["https://gitlab.com/g/sub/app/", "app"],
    ["git@github.com:owner/repo.git", "repo"], ["ssh://git@host:22/o/r", "r"], ["", ""], ["https://github.com", ""], ["https://", ""], ["repo", ""], ["o/..", ""]]) {
    assert.equal(repoName(typed), want, typed);
  }
});

test("a path keeps its computer's separator", () => {
  assert.equal(joinPath("/Users/me/HobStack/", "app"), "/Users/me/HobStack/app");
  assert.equal(joinPath("C:\\Users\\me", "app"), "C:\\Users\\me\\app");
});

test("git's progress in words", () => {
  assert.equal(cloneText("Receiving objects:  45% (9/20), 1.2 MiB | 2 MiB/s"), "Downloading the repository… 45%");
  assert.equal(cloneText("remote: Counting objects: 100% (5/5)"), "The server prepares the repository…");
  assert.equal(cloneText("Resolving deltas: 10% (1/10)"), "Unpacking the files…");
  assert.equal(cloneText(""), "Connecting…");
});

test("the description is needed only when every folder is empty", () => {
  const empty = { exists: true, empty: true }, code = { exists: true, empty: false };
  assert.equal(foldersState([]).empty, false);
  assert.equal(foldersState([empty]).empty, true);
  assert.equal(foldersState([empty, code]).empty, false);
  assert.equal(foldersState([empty, null]).empty, false);
  assert.equal(foldersState([{ exists: false, empty: false }]).empty, false);
});
