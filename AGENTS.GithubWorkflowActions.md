# GitHub workflow action updates

This file tracks the work of updating the GitHub Actions used by the workflows in `.github/workflows`, one small step at a time. Each step
updates one action from the table to its latest stable version, in every workflow that uses it, or one group of them when they cannot be
updated separately. The rest of a workflow only changes when an update requires it, and all checks must pass before the next update starts.

## Rules

* Work through the "Workflow actions" table from the top.
* Update one action at a time, and update every use of it in all the workflows to the same version. Rows with the same value in the Group
  column are the exception, and are updated together. Only add a group after showing that the actions do not work at different versions.
* Keep the way that the workflows name versions: the major version tag, such as `@v7`. Use the full version tag only when the action does not
  publish a major version tag. Do not use a branch, a prerelease, or a tag that does not exist.
* Read the release notes of every major version between the old and the new one. Look for inputs and outputs that were removed or renamed,
  defaults that changed, and new requirements for permissions or the runner.
* Only change the inputs, permissions or other steps of a workflow when the new version requires it. Do not reformat the workflows, fix
  unrelated problems, or disable or remove a job, step or check to make an update pass.
* Only the versions of actions are part of this work. The versions that are passed to an action, such as `go-version`, container images, and
  the Go dependencies (see `AGENTS.DependencyUpdates.md`) are not.
* Do not create a tag or a release to test `release.yml`.

## Workflow actions

The 15 actions that the workflows use. "Starting version" and "Latest" were read on 2027-01-01, so check for a newer version before each
update. "Latest" is the newest release, and the tag to use is its major version unless the Notes say otherwise.

* **Updated**: empty when there is still work to do, `✓` when the action is updated or was already at the latest version, and `x` when it
  cannot be updated. The Notes must then explain why, and the workflows must be unchanged.
* **Notes**: the versions before and after, anything else in a workflow that had to change and why, and what was checked.
* **Judge Result**: `✓` when the judge accepts the update and `✗` when it rejects it. A row with `✗` has to be done again.
* **Judge Notes**: what the judge found, and what has to be fixed after a rejection.

| Action | Workflows | Starting version | Latest | Group | Updated | Notes | Judge Result | Judge Notes |
|---|---|---|---|---|---|---|---|---|
| `actions/checkout` | `build.yml` (3), `codeql-analysis.yml`, `release.yml` | v3 | v7.0.1 |  |  |  |  |  |
| `actions/setup-go` | `build.yml` (2), `release.yml` | v5 in `build.yml`, v3 in `release.yml` | v7.1.0 |  |  |  |  |  |
| `actions/setup-python` | `build.yml` | v4 | v7.1.0 |  |  |  |  |  |
| `actions/setup-node` | `build.yml` | v3 | v7.2.0 |  |  |  |  |  |
| `actions/upload-artifact` | `build.yml` (2) | v4 | v7.0.2 |  |  |  |  |  |
| `actions/download-artifact` | `build.yml` | v4 | v8.0.2 |  |  |  |  |  |
| `dawidd6/action-download-artifact` | `build.yml` | v2 | v28 |  |  |  |  |  |
| `hashicorp/setup-terraform` | `build.yml` | v3 | v4.0.1 |  |  |  |  |  |
| `hashicorp-forge/go-test-split-action` | `build.yml` | v1 | v2.0.4 |  |  | There is no `v2` tag, so use `v2.0.4`. The `v1` in use is a branch, not a tag. |  |  |
| `dorny/test-reporter` | `build.yml` | v1 | v3.3.3 |  |  |  |  |  |
| `github/codeql-action/init` | `codeql-analysis.yml` | v2 | v4.39.7 | codeql |  |  |  |  |
| `github/codeql-action/autobuild` | `codeql-analysis.yml` | v2 | v4.39.7 | codeql |  |  |  |  |
| `github/codeql-action/analyze` | `codeql-analysis.yml` | v2 | v4.39.7 | codeql |  |  |  |  |
| `crazy-max/ghaction-import-gpg` | `release.yml` | v6 | v7.1.0 |  |  |  |  |  |
| `goreleaser/goreleaser-action` | `release.yml` | v6 | v7.3.0 |  |  |  |  |  |

## Commands

Print the next action to update. The `workid` of a group is its first row that is not finished.

```bash
python3 - <<'PY'
import json, re
rows, inside = [], False
for line in open("AGENTS.GithubWorkflowActions.md", encoding="utf-8"):
    if line.startswith("## "):
        inside = line.strip() == "## Workflow actions"
    if inside and line.startswith("| `"):
        cells = [c.strip() for c in re.split(r"(?<!\\)\|", line.strip())[1:-1]]
        rows.append({"name": cells[0].strip("`"), "updated": cells[5], "judge": cells[7]})
todo = [r for r in rows if r["updated"] not in ("✓", "✅", "x") or r["judge"] in ("✗", "❌", "x")]
print(json.dumps({"proceed": bool(todo), "remaining": len(todo), "total": len(rows),
                  "workid": todo[0]["name"] if todo else ""}))
PY
```

List every use of an action, to compare with the table and to find all the places to update:

```bash
grep -rnoE 'uses: *[^ #]+' .github/workflows
```

List the newest version tags of an action. Use only the owner and the repository, such as `github/codeql-action`:

```bash
git ls-remote --tags --refs https://github.com/<owner>/<repo> | sed 's|.*refs/tags/||' | grep -E '^v[0-9.]+$' | sort -V | tail -15
```

Read the inputs, outputs and runtime of an action at a version, and its release notes. An action in a subdirectory, such as
`github/codeql-action/init`, has its `action.yml` there. Without a token, `api.github.com` allows 60 requests an hour:

```bash
curl -s -H 'Accept: application/vnd.github.raw' "https://api.github.com/repos/<owner>/<repo>/contents/<subdirectory/>action.yml?ref=<tag>"
curl -s "https://api.github.com/repos/<owner>/<repo>/releases/tags/<full version tag>"
```

Check the workflows, and show what changed:

```bash
GOFLAGS=-buildvcs=false go run github.com/rhysd/actionlint/cmd/actionlint@latest -no-color -shellcheck= -pyflakes= .github/workflows/*.yml
git diff HEAD -- .github
```

## Agent notes

Agents save what they learn here, for the agents that come after them. Add a heading for each subject, keep it short, and correct or
remove notes that are no longer true.

### Measured before the first update (2027-01-01)

* `actionlint` already fails. Every error it reports is `the runner of "<action>" action is too old to run on GitHub Actions`, and goes away
  when that action is updated. Any other error comes from an update.
* `actionlint` only knows the inputs of some actions and versions, so a clean result does not prove that the inputs are valid. Compare the
  `with` block of each use with the `action.yml` of the new version.
* The workflows can not be run locally. A push to GitHub runs `build.yml`, and a push to `main` runs `codeql-analysis.yml`. `release.yml` only runs
  for a version tag, so updates to it can only be checked by reading.
* The three `github/codeql-action` actions are a group because they come from one repository and share state during a run, so they have to
  be at the same version.
* `dawidd6/action-download-artifact` releases major versions often, so read all of its release notes from v3 to the latest.
