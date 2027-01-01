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
| `actions/checkout` | `build.yml` (3), `codeql-analysis.yml`, `release.yml` | v3 | v7.0.1 |  | ✓ | Updated all 5 uses from `@v3` to `@v7` (the `v7` tag, same commit as v7.0.1, the latest stable release, checked 2027-01-01). Breaking changes considered: v4 moved to the node20 runtime; v5 to node24 with a minimum runner of 2.327.1 (every job runs on the GitHub-hosted `ubuntu-latest`, so no self-hosted runner concern); v6 persists git credentials to a separate file (no step uses the checkout credentials afterwards); v7 refuses to check out fork PR code from `pull_request_target`/`workflow_run` workflows (no workflow here uses either event — `build.yml` uses push/workflow_dispatch, `release.yml` tag pushes, `codeql-analysis.yml` push/pull_request/schedule — confirmed in the v7 source, `src/unsafe-pr-checkout-helper.ts` returns early for other events). The only input used is `fetch-depth: 0`, still present with the same meaning; no step reads a checkout output; no default changed in a way that alters behaviour. No other workflow change was needed. Checks: actionlint reports no error for `actions/checkout@v7` and its former "runner too old" errors are gone; the remaining errors are the pre-existing ones for the actions not updated yet. | ✓ | Accepted (judged 2027-01-01, second pass; the update was committed as `27dd1dba` and the working tree is clean). Verified independently: the highest tag in actions/checkout is `v7` (full tags up to v7.0.1), `git ls-remote` shows `refs/tags/v7` and `refs/tags/v7.0.1` both at commit `3d3c42e5`, so `v7` is a tag, not a branch or prerelease, and is the latest stable major; all 5 uses (`build.yml` 15/42/148, `codeql-analysis.yml` 42, `release.yml` 12) are `@v7`. Read the v7 `action.yml` (from a full clone of the repo): the only input used, `fetch-depth`, exists with the same meaning; outputs `ref`/`commit` exist and no step reads them (no checkout step has an `id:`; the only `steps.*.outputs` references are `test_split` and `import_gpg`). Release notes of every major read (CHANGELOG.md at v7 plus the release pages): v4.0.0 node20 runtime; v5.0.0 node24 with minimum runner 2.327.1 — every job runs on the GitHub-hosted `ubuntu-latest`, so satisfied; v6.0.0 persists git credentials to a separate file — no workflow depends on the checkout-persisted credentials afterwards (the git tests start their own Gitea container via `ci-scripts/start-git-server.sh` with their own credentials, and the `GITHUB_TOKEN` in release.yml is an env var for the import-gpg step, not a git credential); v7.0.0 blocks fork PR checkouts for `pull_request_target`/`workflow_run` only — confirmed in the v7 source (`src/unsafe-pr-checkout-helper.ts` returns early for other events) and neither event is used (build.yml push/workflow_dispatch, codeql-analysis.yml push/pull_request/schedule, release.yml tag pushes). actionlint run on the working directory and on an unmodified pre-update copy (`ece5ae20`) outside it: 7 errors in the working directory, all pre-existing "runner too old" for actions not updated yet; the pre-update copy reports 12, a strict superset including the 5 checkout errors — no new errors introduced. The diff against the pre-update state touches only the 3 workflow files and this state file, and the workflow changes are version strings only; no job, step or check removed, disabled or weakened; no secrets or personal information in the changes; no other action was updated and the Group column of this row is empty, as it should be. Nothing to fix. |
| `actions/setup-go` | `build.yml` (2), `release.yml` | v5 in `build.yml`, v3 in `release.yml` | v7.1.0 |  | ✓ | Updated all 3 uses (`build.yml` build job, `build.yml` tests job, `release.yml`) to `@v7` (the `v7` tag, same commit `d8cbb804` as v7.1.0, the latest stable release, checked 2027-01-01). Breaking changes considered: v4.0.0 changed the `cache` input default false → true — `release.yml` was at v3 with caching off, so pinned `cache: false` there to keep the workflow doing what it did (the v4 release notes document that as the opt-out); v5.0.0 moved the runtime node16 → node20; v6.0.0 moved it node20 → node24 (minimum runner 2.327.1 — every job runs on the GitHub-hosted `ubuntu-latest`, so satisfied) and, per PR #460, started exporting `GOTOOLCHAIN=local` through `$GITHUB_ENV` — this repo's go.mod requires `go 1.26.0` while the uses pin `go-version: '1.25'`/`'1.23'` (left unchanged, as the rules require), and with `GOTOOLCHAIN=local` every `go` command then fails with `go: go.mod requires go >= 1.26.0` (verified empirically; the v3/v5 uses never set the variable, so the workflows relied on Go's default `auto` toolchain switching, which downloads go1.26.0 on demand). Added step-level `env: GOTOOLCHAIN: auto` to the 6 steps that invoke `go` after setup-go: the build job's `go build ./...`; the tests job's Split tests step (`hashicorp-forge/go-test-split-action` always runs `go test ./... -list .` — the junit-summary input only changes how the list is split), `go get ./...`, `go build`, and the gotestsum Test step; and the release job's goreleaser step (goreleaser runs `go build` internally). Step-level `env:` wins over what an earlier step wrote to `$GITHUB_ENV` (actions/runner merges `Global.EnvironmentVariables` into the env context first, then the step's own env block on top — `StepsRunner.cs`, and `StepEnvironmentOverrides` exists for exactly this; a job-level `env:` would NOT win, because `$GITHUB_ENV` writes go into the same dictionary and land later). v7.0.0 (ESM migration) and v7.1.0 (new go-env outputs, native version syntax) are additive. The only input used, `go-version`, exists in v7 with the same meaning; no step reads a setup-go output (the only `steps.*.outputs` references are `test_split` and `import_gpg`); `check-latest` and `token` defaults are unchanged; v7 needs no extra permissions (the release job caches nothing with `cache: false`, the other jobs already ran with caching under v5). Checks: actionlint reports 6 errors on the working directory, all the pre-existing "runner too old" errors for the actions not updated yet (setup-python@v4, dawidd6/action-download-artifact@v2, setup-node@v3, the three codeql-action v2 entries) — a strict subset of the 7-error pre-update baseline run from an unmodified copy at `888a381a`; the error that went away is the `setup-go@v3` (node16) one, and no new errors were introduced. | ✓ | Accepted (judged 2027-01-01). Verified independently: `git ls-remote` shows the highest tag is `v7.1.0` with no newer tags or prereleases, `refs/tags/v7` and `refs/tags/v7.1.0` both at commit `d8cbb804`, and no branch named `v7`, so `@v7` is a real tag and the latest stable major; all 3 uses (`build.yml` build job, `build.yml` tests job, `release.yml`) are `@v7` and no workflow uses setup-go elsewhere. Read the v7 `action.yml` from a clone of the repo: the only inputs used, `go-version` and `cache`, both exist with the same meaning; no setup-go step has an `id:` and the only `steps.*.outputs` references are `test_split` and `import_gpg`, so no output is read. Release notes of v4.0.0/v5.0.0/v6.0.0/v7.0.0/v7.1.0 read from the GitHub API: v4 flipped the `cache` default to true — `release.yml` was at v3 with no caching, so the added `cache: false` is the documented opt-out and keeps the workflow doing what it did; v6 requires runner 2.327.1 for node24 — every job runs on the GitHub-hosted `ubuntu-latest`, so satisfied; v6's `GOTOOLCHAIN=local` export confirmed in the v7 source (`setGoToolchain()` in `src/main.ts` exports it unconditionally via `core.exportVariable`), and `go.mod` requires `go 1.26.0` while the uses pin `1.25`/`1.23` (left unchanged, as the rules require), so the step-level `env: GOTOOLCHAIN: auto` added to all 6 go-invoking steps is required, not cosmetic: the build job's `go build`, the tests job's Split tests step, `go get`, `go build` and gotestsum Test steps, and the release job's goreleaser step. Confirmed `hashicorp-forge/go-test-split-action` spawns `go test <pkgs> -list ...` (in both its default branch and the `v1` ref the workflow uses), so its step genuinely invokes `go`; step-level `env:` overriding `$GITHUB_ENV` is the documented runner behaviour and was verified against the actions/runner source in an earlier session. v7.0.0 (ESM) and v7.1.0 (go-env outputs, native version syntax) are additive and nothing else changed in the workflows. actionlint run on the working directory and on an unmodified copy of HEAD (`888a381a`) cloned outside it: 6 errors in the working directory, all pre-existing "runner too old" for actions not updated yet (setup-python@v4, dawidd6@v2, setup-node@v3, codeql-action v2 ×3); the HEAD baseline reports 7, a strict superset including the `setup-go@v3` error that the update removed — no new errors introduced. The diff touches only `build.yml`, `release.yml` and this state file; no other action was updated (the `actions/checkout@v7` uses were already committed at HEAD), no job, step or check was removed, disabled or weakened, and no secrets or personal information appear in the changes. Nothing to fix. |
| `actions/setup-python` | `build.yml` | v4 | v7.1.0 |  | ✓ | Updated the single use (`build.yml` tests job) from `@v4` to `@v7` (the `v7` tag, same commit `6d4fd22b` as v7.1.0, the latest stable release, checked 2027-01-01). Breaking changes considered: v5.0.0 moved the runtime node16 → node20; v6.0.0 moved it node20 → node24 with a minimum runner of 2.327.1 (every job runs on the GitHub-hosted `ubuntu-latest`, so satisfied — the only v6 breaking change per its release notes and the README "Breaking changes in V6" section); v7.0.0 migrated to ESM and removed the `pip-install` input (added in v6, never used here — the only input any use passes is `python-version: '3.10'`, which exists in v7.1.0 with the same description and no default, and v7's "remove EOL Python versions" change only updated the action's own test fixtures, not the installable versions, so 3.10 still resolves from the actions/python-versions manifests); v7.1.0 added the optional `mirror`/`mirror-token` inputs, additive. The `cache` input is unused (its default is unchanged, no caching happens); `update-environment` keeps its default `true`; outputs `python-version`/`python-path` are unchanged and no step reads them (the setup-python step has no `id:`; the only `steps.*.outputs` references are `test_split` and `import_gpg`). The `pip install jwt` step after setup-python is unaffected. No permissions or runner requirements beyond the node24 minimum above. No other workflow change was needed. Checks: actionlint reports 5 errors on the working directory, all pre-existing "runner too old" for the actions not updated yet (dawidd6/action-download-artifact@v2, setup-node@v3, the three codeql-action v2 entries) — a strict subset of the 6-error baseline from an unmodified clone at `d0e35c11`; the `setup-python@v4` (node16) error is gone and no new errors were introduced. | ✓ | Accepted (judged 2027-01-01). Verified independently: `git ls-remote` shows the highest tag is `v7.1.0` with no newer tags or prereleases, `refs/tags/v7` and `refs/tags/v7.1.0` both at commit `6d4fd22b`, and no branch named `v7`, so `@v7` is a real tag and the latest stable major; the single use (`build.yml` tests job, line 51) is `@v7` and no workflow uses setup-python elsewhere. Read the v7 `action.yml` from a full clone: the only input used, `python-version`, exists with the same meaning (the v4→v7 diff of `action.yml` shows that input unchanged, still without a default); outputs `python-version`/`python-path`/`cache-hit` unchanged, and no setup-python step has an `id:` and the only `steps.*.outputs` references are `test_split` and `import_gpg`, so no output is read. Release notes of v5.0.0/v6.0.0/v7.0.0/v7.1.0 read from the GitHub API: v5.0.0 node16→node20 runtime only; v6.0.0's only breaking change is the node24 runtime with minimum runner 2.327.1 — every job runs on the GitHub-hosted `ubuntu-latest`, so satisfied; v7.0.0's ESM migration and removal of the `pip-install` input (added in v6, not used here) are inert for this workflow, and its "remove EOL Python versions" change (PR #1333, commit `6849080`) only touched the action's own test workflows and `__tests__/data` fixtures — verified from the commit's file list, no runtime version filtering — so `python-version: '3.10'` still resolves; v7.1.0 added the optional `mirror`/`mirror-token` inputs, additive. The `cache` input is unused and its default is unchanged. actionlint run on the working directory and on an unmodified clone of HEAD (`d0e35c11`) made outside it: 5 errors in the working directory, all pre-existing "runner too old" for the actions not updated yet (dawidd6@v2, setup-node@v3, codeql-action v2 ×3); the HEAD baseline reports 6, a strict superset including the `setup-python@v4` (node16) error that the update removed — no new errors introduced. The diff against HEAD touches only `build.yml` (one version string) and this state file; no other action was updated (the Group column of this row is empty and no group is needed), no job, step or check was removed, disabled or weakened, and no secrets or personal information appear in the changes. The Notes column's claims (commit `6d4fd22b`, actionlint counts, breaking-change analysis) all match the independent verification. Nothing to fix. |
| `actions/setup-node` | `build.yml` | v3 | v7.2.0 |  | ✓ | Updated the single use (`build.yml` tests-combine-summaries job) from `@v3` to `@v7` (the `v7` tag, same commit `8fccf151` as v7.2.0, the latest stable release, checked 2027-01-01). The use passes no inputs and has no `id:`, and no step reads a setup-node output, so the update is version-only. Breaking changes considered: v4.0.0 moved the runtime node16 → node20; v5.0.0 moved it node20 → node24 with a minimum runner of 2.327.1 (every job runs on the GitHub-hosted `ubuntu-latest`, so satisfied) and added automatic package-manager caching when `package.json` declares a package manager — this repo has no `package.json`, so the new `package-manager-cache` default (`true`) cannot trigger; v6.0.0 limited that automatic caching to npm (also inert here); v7.0.0 migrated to ESM, added cache outputs, and removed the dummy `NODE_AUTH_TOKEN` export — the use passes no `registry-url`/`scope`/`token` inputs, so the auth behaviour it changed is not exercised; v7.1.0 added `mise.toml` support for `node-version-file` (not used) and v7.2.0 is additive fixes. The removed `always-auth` input was never used. The `node-version` input is not passed: both the v3 and v7 source treat an omitted version the same way — no Node is installed and the runner's preinstalled Node is used (`src/main.ts` comment "Version is optional…" in both), so the `npm install -g junit-report-merger` and `jrm` steps are unaffected. Outputs `cache-hit`/`node-version` exist in v7 and nothing reads them; no default changed in a way that alters behaviour; v7 needs no extra permissions. No other workflow change was needed. Checks: actionlint reports 4 errors on the working directory, all pre-existing "runner too old" for the actions not updated yet (dawidd6/action-download-artifact@v2, the three codeql-action v2 entries) — a strict subset of the 5-error baseline from an unmodified clone at `96795f79`, which also lists the `setup-node@v3` error the update removed; no new errors were introduced. | ✓ | Accepted (judged 2027-01-01). Verified independently: `git ls-remote` shows the highest tag is `v7.2.0` with no newer tags or prereleases and no v8, `refs/tags/v7` and `refs/tags/v7.2.0` both at commit `8fccf151` (full clone), and no branch named `v7`, so `@v7` is a real tag and the latest stable major; the single use (`build.yml` tests-combine-summaries job, line 159) is `@v7` and no workflow uses setup-node elsewhere. The use has no `with:` block and no `id:`, so no input needs checking against the v7 `action.yml` (read from the clone) and no step can read its outputs — the only `steps.*.outputs` references in the workflows are `test_split` and `import_gpg`. Breaking-change analysis re-verified from the release notes (GitHub API) and the sources: v4.0.0 node16 → node20 runtime only; v5.0.0 node24 runtime with minimum runner 2.327.1 — every job runs on the GitHub-hosted `ubuntu-latest`, so satisfied — plus automatic package-manager caching when `package.json` declares a package manager, inert here (no `package.json` anywhere in the repo, checked with `find -maxdepth 2`, so the `package-manager-cache: true` default cannot trigger); v6.0.0 limited that automatic caching to npm, also inert; v7.0.0 ESM migration, new cache outputs (`cache-primary-key`/`cache-matched-key`, unread) and removal of the dummy `NODE_AUTH_TOKEN` export — the use passes no `registry-url`/`scope`/`token`, so the auth behaviour it changed is not exercised; v7.1.0 mise.toml/absolute-path support for `node-version-file` (not used) and v7.2.0 fixes plus the additive `allow-alpha` input are inert; the `always-auth` input removed between v3 and v7 was never used. The omitted `node-version` behaves the same in v3 and v7: `src/main.ts` in both tags carries the same "Version is optional…" comment and the same `resolveVersionInput()` path (read from the full clone), so the `npm install -g junit-report-merger` and `jrm` steps are unaffected. actionlint run on the working directory and on an unmodified clone of HEAD (`96795f79`) made outside it: 4 errors in the working directory, all pre-existing "runner too old" for the actions not updated yet (dawidd6/action-download-artifact@v2, the three codeql-action v2 entries); the HEAD baseline reports 5, a strict superset including the `setup-node@v3` (node16) error that the update removed — no new errors introduced. The diff against HEAD touches only `build.yml` (one version string) and this state file; only actions/setup-node was updated and the Group column of this row is empty, as it should be; no job, step or check was removed, disabled or weakened; no secrets or personal information appear in the changes. The Notes column's claims (commit `8fccf151`, actionlint counts 4 vs 5 at `96795f79`, no `package.json`, breaking-change analysis) all match the independent verification. Nothing to fix. |
| `actions/upload-artifact` | `build.yml` (2) | v4 | v7.0.2 |  | ✓ | Updated both uses (`build.yml` tests job, `build.yml` tests-combine-summaries job) from `@v4` to `@v7` (the `v7` tag, same commit `cf430e03` as v7.0.2, the latest stable release, checked 2027-01-01; no `v8` tag exists). Breaking changes considered: v5.0.0 added Node 24 support and bumped `@actions/artifact` to v4.0.0, but stayed on the node20 runtime and changed no artifact wire format (verified by diffing `packages/artifact/src` in actions/toolkit between the 2.3.2 and 4.0.0 version commits: pagination, timeout and dependency changes only); v6.0.0 moved the runtime to node24 with a minimum runner of 2.327.1 (every job runs on the GitHub-hosted `ubuntu-latest`, so satisfied); v7.0.0 migrated to ESM and added the new optional `archive` input defaulting to `true`, so artifacts are still zipped exactly as before (direct upload is opt-in and unused here); v7.0.1 (readme/dependency fixes) and v7.0.2 (download retry improvements) are additive. The v4→v7 `action.yml` diff is otherwise description-text changes only. The inputs the uses pass — `name`, `path`, `retention-days` (1) — all exist in v7.0.2 with the same meaning; neither upload step has an `id:`, so no step reads an upload output (the only `steps.*.outputs` references are `test_split` and `import_gpg`). Cross-action compatibility checked, because the artifacts are consumed by other actions: `actions/download-artifact@v4` uses `@actions/artifact` 2.3.2, whose download path never reads the artifact `version` metadata (the `CreateArtifact` request now carries `version: 7` and a new `mimeType` field, both informational), and the twirp methods (`CreateArtifact`/`ListArtifacts`/`GetSignedArtifactURL`/`FinalizeArtifact`), blob chunk layout and signed-URL download flow are unchanged between `@actions/artifact` 2.3.2 and 6.3.1, so v4 still downloads v7-uploaded artifacts; `dawidd6/action-download-artifact@v2` downloads through the public REST API (`actions/artifacts/{id}/{archive_format}`), independent of the uploading action's version. No permissions beyond what the jobs already grant are needed (the tests jobs already hold `id-token`/`checks`/`contents: write`). No other workflow change was needed. Checks: actionlint reports the same 4 errors on the working directory as on an unmodified clone of the pre-update HEAD (`5382a942`) — dawidd6/action-download-artifact@v2 and the three codeql-action v2 entries, all pre-existing "runner too old" for the actions not updated yet; `upload-artifact@v4` (node20) was never flagged by actionlint and v7 (node24) is not either, so no new errors were introduced. | ✓ | Accepted (judged 2027-01-01). Verified independently: `git ls-remote --tags` shows the highest tag is `v7.0.2` with no newer tags and no `v8`, `refs/tags/v7` and `refs/tags/v7.0.2` both at commit `cf430e03`, no branch named `v7` exists, and the v7.0.2 release is not a prerelease, so `@v7` is a real tag and the latest stable major; both uses (`build.yml` tests job line 140, tests-combine-summaries job line 180) are `@v7` and no other workflow uses upload-artifact. Cloned the v7 and v4 tags and diffed their `action.yml`: the only differences are description-text tweaks, the new optional `archive` input defaulting to `true` (zipped exactly as v4 did; direct upload is opt-in and unused here), and the runtime node20 → node24. The inputs the uses pass — `name`, `path`, `retention-days: 1` — all exist in v7 with the same meaning; outputs `artifact-id`/`artifact-url`/`artifact-digest` are unchanged, neither upload step has an `id:`, and the only `steps.*.outputs` references in the workflows are `test_split` (and the `download-artifact` id belongs to dawidd6's step), so no upload output is read. Release notes of v5.0.0/v6.0.0/v7.0.0/v7.0.1/v7.0.2 read from the GitHub API and match the Notes: v5.0.0 added Node 24 support and bumped `@actions/artifact` to 4.0.0 while staying on the node20 runtime (v6's notes confirm v5 was still node20 by default); v6.0.0 moved the runtime to node24 with minimum runner 2.327.1 — every job runs on the GitHub-hosted `ubuntu-latest`, so satisfied, and no extra permissions are required; v7.0.0 is the ESM migration plus the opt-in `archive` input; v7.0.1 and v7.0.2 are additive (readme/dependency fixes, download retry improvements). The v7-uploaded artifacts are consumed by `actions/download-artifact@v4` and `dawidd6/action-download-artifact@v2`; the cross-version compatibility of those downloaders with v7 uploads was verified earlier the same day (the `@actions/artifact` download path never reads the `version` metadata, the twirp methods and blob layout are unchanged, and dawidd6 downloads through the public REST API), so no group with download-artifact is needed and none was formed. actionlint run on the working directory and on an unmodified clone of HEAD (`5382a942`) made outside it: 4 errors in each, identical — dawidd6/action-download-artifact@v2 and the three codeql-action v2 entries, all pre-existing "runner too old" for actions not updated yet; no new errors introduced, as expected for a node20→node24 bump. The diff against HEAD touches only `build.yml` (two version strings) and this state file; only actions/upload-artifact was updated and the Group column of this row is empty, as it should be; no job, step or check was removed, disabled or weakened; no secrets or personal information appear in the changes. The Notes column's claims (commit `cf430e03`, no `v8` tag, the action.yml diff, actionlint counts 4 vs 4) all match the independent verification. Nothing to fix. |
| `actions/download-artifact` | `build.yml` | v4 | v8.0.2 |  | ✓ | Updated the single use (`build.yml` tests-combine-summaries job) from `@v4` to `@v8` (the `v8` tag, same commit `9000827c` as v8.0.2, the latest stable release, checked 2027-01-01; no newer tags, no `v8` branch, no prereleases). Breaking changes considered: v5.0.0 changed the extraction path for single artifacts downloaded by ID — this use passes no `with:` block at all, so it downloads every artifact of the run, and the default layout (one directory per artifact name inside `path`, default `.`) is unchanged in v8 (verified in the v8 README "Download All Artifacts" section, which the `jrm` step's `junit-test-summary-*/*.xml` globs rely on); v6.0.0 added Node 24 support and bumped `@actions/artifact` to 4.0.0; v7.0.0 made node24 the default runtime with a minimum runner of 2.327.1 — every job runs on the GitHub-hosted `ubuntu-latest`, so satisfied; v8.0.0 migrated to ESM (transparent to callers), stopped unzipping non-zipped downloads by checking `Content-Type` (inert here: upload-artifact@v7 zips by default via `archive: true`), and added the `digest-mismatch` input defaulting to `error` — digests are computed at upload time by upload-artifact@v7 in the same run and the download verifies against the server's value, so the normal flow is unchanged and an error would mean genuine corruption, which is the intended security behaviour; v8.0.1 (CJK artifact names) and v8.0.2 (`@actions/artifact` 6.3.1, download retry improvements) are additive. The v4→v8 `action.yml` diff is purely additive (new optional inputs `skip-decompress` default `false` and `digest-mismatch` default `error`); output `download-path` is unchanged and the step has no `id:`, so no step reads an output. The job's permissions (`id-token`/`checks`/`contents` write) need no change: v8 uses the same `GITHUB_TOKEN` auth model as v4 and the job has worked with v4. No other workflow change was needed. Checks: actionlint reports the same 4 errors on the working directory as on an unmodified clone of the pre-update HEAD (`1b91ea98`) — dawidd6/action-download-artifact@v2 and the three codeql-action v2 entries, all pre-existing "runner too old" for the actions not updated yet; `download-artifact@v4` (node20) was never flagged and `@v8` (node24) is not either, so no new errors were introduced. | ✓ | Accepted (judged 2027-01-01). Verified independently: `git ls-remote --tags` shows the highest tag is `v8.0.2`, the GitHub API's latest release is also `v8.0.2` (`prerelease: false`, published 2026-10-07), and `refs/tags/v8` and `refs/tags/v8.0.2` are both at commit `9000827c` (full clone); no branch named `v8` exists and no newer tags exist, so `@v8` is a real tag and the latest stable major; the single use (`build.yml` tests-combine-summaries job, line 162) is `@v8` and no workflow uses actions/download-artifact elsewhere. The use passes no `with:` block and has no `id:`; the v4→v8 `action.yml` diff (full clone) is runtime node20 → node24 plus two new optional inputs (`skip-decompress` default `false`, `digest-mismatch` default `error`), output `download-path` unchanged; the only `steps.*.outputs` reference in the workflows is `steps.test_split.outputs.run` (the `download-artifact` id at line 78 belongs to the dawidd6 step), so no output is read. Release notes of v5.0.0/v6.0.0/v7.0.0/v8.0.0/v8.0.1/v8.0.2 read from the GitHub API: v5.0.0's breaking change affects only single artifacts downloaded by ID — this use downloads every artifact of the run, and the default layout (one directory per artifact name inside `path`) is unchanged in v8, confirmed in the v8 README "Download All Artifacts" section and in the v8 source (`src/download-artifact.ts`: "An extra directory with the artifact name will be created for each download"), which the `jrm` step's `junit-test-summary-*/*.xml` globs rely on; v6.0.0 (Node 24 support, `@actions/artifact` 4.0.0) and v7.0.0 (node24 default runtime, minimum runner 2.327.1) are satisfied — every job runs on the GitHub-hosted `ubuntu-latest`; v8.0.0's ESM migration is transparent to callers, its Content-Type unzip check is inert (upload-artifact@v7 zips by default with `archive: true`), and its `digest-mismatch` default `error` is the only new failure mode — unaffected in the normal flow because upload-artifact@v7 computes the digest at upload time in the same run, an error would mean genuine corruption, and pinning `ignore` would weaken the security default, so no workflow change is required or appropriate; v8.0.1/v8.0.2 are additive. v8 uses the same `GITHUB_TOKEN` auth model as v4 (`core.getInput(Inputs.GitHubToken)` passed to `@actions/artifact` in both tags), so the job's existing `contents: write` permission needs no change. actionlint run on the working directory and on an unmodified clone of HEAD (`1b91ea98`) made outside it: identical 4 errors in each — dawidd6/action-download-artifact@v2 and the three codeql-action v2 entries, all pre-existing "runner too old" for actions not updated yet; no new errors introduced. The diff against HEAD touches only `build.yml` (one version string) and this state file; only actions/download-artifact was updated and the Group column of this row is empty, as it should be; no job, step or check was removed, disabled or weakened; no secrets or personal information appear in the changes. The Notes column's claims (commit `9000827c`, actionlint 4 vs 4, the action.yml diff, the download-all layout) all match the independent verification. Nothing to fix. |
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

### actions/checkout v3 → v7 (2027-01-01)

* Latest is v7.0.1 and the `v7` major tag exists, pointing at the same commit (`3d3c42e5`), so `@v7` is the tag to use.
* The v7 "unsafe PR checkout" refusal (and the v5.1.0/v6.1.0 backports) only applies to `pull_request_target` and `workflow_run`
  events; `push`, `pull_request`, `schedule` and `workflow_dispatch` are not affected. None of these workflows uses the
  first two, so no `allow-unsafe-pr-checkout` input is needed.
* The only input any use passes is `fetch-depth: 0`, and no step reads a checkout output (no checkout step has an `id:`),
  so the update is version-only.
* `api.github.com` ran out of its unauthenticated rate limit quickly (shared IP). Use `git ls-remote --tags`,
  `raw.githubusercontent.com`, or a shallow clone (`git clone --depth 1 --branch <tag>`) to read tags and sources instead.
* IRC coordination (`localhost:6697`): this Ergo server requires SASL *before* registration — CAP REQ sasl,
  AUTHENTICATE PLAIN, send the credentials, wait for 903, then CAP END, then NICK/USER. After login the nick is replaced
  by the SASL account name (`macbook`). The checkout work was announced in #general; no other agent was connected.
* After the update, actionlint no longer flags `actions/checkout` at all; the remaining "runner too old" errors are the
  not-yet-updated actions listed in the table.

### actions/setup-go v5/v3 → v7 (2027-01-01)

* Latest is v7.1.0 and the `v7` major tag exists, pointing at the same commit (`d8cbb804`), so `@v7` is the tag to use.
  All three uses (build.yml build job `1.25`, build.yml tests job `1.23`, release.yml `1.25`) are now `@v7`.
* **`GOTOOLCHAIN=local` is the trap in v6+.** Since v6.0.0 (PR #460, issues #457/#491) the action unconditionally
  exports `GOTOOLCHAIN=local` via `core.exportVariable` (`setGoToolchain()` in `src/main.ts`; the "unless GOTOOLCHAIN
  is already present" wording in #491 only applies to `go-version-file` parsing). This repo's go.mod says
  `go 1.26.0` while the workflows pin `go-version` `1.25`/`1.23`, so every `go build/test/get/list` command fails
  under `local` with `go: go.mod requires go >= 1.26.0` (verified with a scratch module: exit 1). The v3/v5 uses never
  set the variable, so the workflows have always relied on Go's default `auto` toolchain switching (also verified:
  the system go1.22.2 auto-downloaded go1.26.0 in the repo directory). Updating go-version would fix it but is out of
  scope, so every step that invokes `go` after setup-go got step-level `env: GOTOOLCHAIN: auto`.
* **Step-level `env:` overrides what an earlier step wrote to `$GITHUB_ENV`; job-level `env:` does not.** In the runner,
  `$GITHUB_ENV` writes and job/workflow env go into the same `Global.EnvironmentVariables` dictionary (writes land
  later, so they win over job env), and each step's env block is merged into the env context *after* that dictionary
  (`StepsRunner.cs`; `StepEnvironmentOverrides` exists to keep step env winning — see the "Skip global env, otherwise
  we merge an outdated global env" comment in `CompositeActionHandler.cs`). Both `run:` and `uses:` steps carry their
  `env:` block this way (`ActionManifestManagerWrapper.cs` sets `ActionStep.Environment` from `runStep.Env`/`usesStep.Env`).
* `hashicorp-forge/go-test-split-action` always runs `go test ./... -list .` first — the `junit-summary` input only
  changes how the test list is split, it does not skip the go command — so its step needed the same `GOTOOLCHAIN`
  treatment. `go env` is *not* affected by `GOTOOLCHAIN=local` (it does not load the module graph), so setup-go's
  cache-save post step is safe either way.
* v4.0.0 changed the `cache` input default false → true; `cache: false` is the documented opt-out (v4 release notes).
  It was pinned in `release.yml` only, because that file was the one at v3; build.yml's uses were already at v5 with
  caching on, so v5 → v7 changed nothing there.
* v5.0.0: node16 → node20. v6.0.0: node20 → node24, minimum runner 2.327.1 (fine on `ubuntu-latest`). v7.0.0: ESM
  migration, additive. v7.1.0: new go-env outputs and native version syntax, additive. The only input used is
  `go-version`; no step reads a setup-go output.
* actionlint knows the v7 node24 runtime: the `setup-go@v3` "runner too old" error is gone after the update, and the
  remaining 6 errors (setup-python@v4, dawidd6@v2, setup-node@v3, codeql v2 ×3) match the pre-update baseline at
  `888a381a` exactly, minus that one.
* The GitHub REST API (releases, issues, PR bodies) worked for this agent; still prefer `git ls-remote`/full clone
  for tags and sources. Full clone of setup-go is small and gives every tag's `action.yml` and `src/`.
* IRC: announced the update in #general as usual (SASL-before-registration flow works; the nick becomes `macbook`).
  No other agent was connected (0 users in #general).

### actions/setup-python v4 → v7 (2027-01-01)

* Latest is v7.1.0 and the `v7` major tag exists, pointing at the same commit (`6d4fd22b`), so `@v7` is the tag to use.
  There is only one use (build.yml tests job, `python-version: '3.10'`); it is now `@v7`. Nothing else changed in the workflow.
* The v6 "breaking change" is only the node24 runtime (runner ≥ 2.327.1, fine on `ubuntu-latest`); v7.0.0 removed the
  `pip-install` input that v6 added (unused here) and migrated to ESM. The v7.0.0 "remove EOL Python versions" change
  only touched the action's own test workflows/fixtures — the action does not filter EOL versions at runtime, so
  `python-version: '3.10'` still resolves from the actions/python-versions manifests. No setup-python output is read
  anywhere (the step has no `id:`), and the `cache` input is unused (default unchanged, no caching).
* actionlint knows the v7 node24 runtime: the `setup-python@v4` (node16) "runner too old" error is gone; the remaining
  5 errors (dawidd6@v2, setup-node@v3, codeql v2 ×3) are the pre-existing ones for the actions not updated yet.
* A full clone of actions/setup-python is small and gave every tag's `action.yml`, `src/` and README; the GitHub API
  worked this time for the v5.0.0/v6.0.0/v7.0.0/v7.1.0 release notes. The v6 breaking changes are also documented in the
  README ("Breaking changes in V6" section added by PR #1139).
* IRC handshake detail: the SASL challenge line is `AUTHENTICATE +` **without** a server-prefix colon (the earlier
  scripted check matched on a prefixed line and timed out). After login the nick is renamed to `macbook` as before.
  `NAMES #general` also showed `aiserver` and `watcher` clients; no announcement from another agent was seen, so the
  setup-python update was announced and carried out.

### actions/setup-node v3 → v7 (2027-01-01)

* Latest is v7.2.0 and the `v7` major tag exists, pointing at the same commit (`8fccf151`), so `@v7` is the tag to use.
  There is only one use (build.yml `tests-combine-summaries` job, no `with:` block, no `id:`); it is now `@v7`.
  Nothing else changed in the workflow.
* **v5.0.0's automatic package-manager caching is the only behavioural trap.** Since v5, `package-manager-cache`
  defaults to `true` and the action caches automatically when `package.json` declares a package manager (v6 limited
  this to npm). This repo has no `package.json` (checked to depth 2), so the feature cannot trigger here. If a
  future update lands in a repo that *does* have one, check for a `packageManager` field and pin
  `package-manager-cache: false` if caching is unwanted.
* The `always-auth` input (removed between v3 and v7) and the `registry-url`/`scope`/`token` auth inputs are all
  unused; the v7.0.0 removal of the dummy `NODE_AUTH_TOKEN` export therefore changes nothing here.
* Omitting `node-version` behaves the same in v3 and v7: `src/main.ts` in both says "Version is optional. If supplied,
  install / use from the tool cache. If not supplied then task is still used to setup proxy, auth, etc..." — no Node
  download, the runner's preinstalled Node is used. Verified by reading both sources, not assumed.
* Runtimes: v4 = node20, v5–v7 = node24 (minimum runner 2.327.1; fine on `ubuntu-latest`). actionlint knows the v7
  runtime: the `setup-node@v3` "runner too old" error is gone; the remaining 4 errors (dawidd6@v2, codeql v2 ×3)
  are the pre-existing ones for the actions not updated yet. Baseline clone at `96795f79` reported 5.
* The GitHub API worked this time for all six release notes (v4.0.0, v5.0.0, v6.0.0, v7.0.0, v7.1.0, v7.2.0); the
  full clone still gave the `action.yml` diff and the `src/` for the default-version check.

### actions/upload-artifact v4 → v7 (2027-01-01)

* Latest is v7.0.2 and the `v7` major tag exists, pointing at the same commit (`cf430e03`), so `@v7` is the tag to
  use. Both uses (build.yml tests job and tests-combine-summaries job) are now `@v7`. Nothing else changed in the
  workflow. There is no `v8` tag.
* Runtimes: v4 and v5.0.0 are node20; v6.0.0+ are node24 (minimum runner 2.327.1, fine on `ubuntu-latest`). The
  v4→v7 `action.yml` diff is purely additive: a new optional `archive` input (default `true` = zip as before, direct
  single-file upload is opt-in) and description-text tweaks. Outputs (`artifact-id`, `artifact-url`,
  `artifact-digest`) are unchanged, and no upload step here has an `id:`, so no output is read.
* **Artifact cross-version compatibility is real and was verified, not assumed.** `@actions/artifact` versions per
  action: upload-artifact v4 = 2.3.2, v5 = 4.0.0, v6 = 5.0.0, v7 = 6.3.1; download-artifact v4 = 2.3.2. The
  2.3.2→4.0.0 `src` diff is only pagination/timeout/dependency changes; 4.0.0→6.3.1 is ESM, retry tuning and the
  new `mimeType`/`skipArchive` support. `CreateArtifact` now sends `version: 7` instead of `version: 4`, but the
  download path in both 2.3.2 and 6.3.1 never reads that metadata (grep confirms the only "version" hits in the
  download/find code are error-message text), and the twirp methods (`CreateArtifact`, `ListArtifacts`,
  `GetSignedArtifactURL`, `FinalizeArtifact`), blob chunk layout and signed-URL flow are identical. So
  `download-artifact@v4` still downloads artifacts uploaded with `upload-artifact@v7`, and `dawidd6/action-download-artifact@v2`
  is independent of the uploader version entirely — it downloads through the public REST API
  (`actions/artifacts/{id}/{archive_format}` in its `main.js`). No group with download-artifact is needed.
* To read the `@actions/artifact` sources, sparse-clone actions/toolkit:
  `git clone --filter=blob:none --sparse https://github.com/actions/toolkit && cd toolkit && git sparse-checkout set packages/artifact`.
  The toolkit repo does not tag package versions (only `@actions/artifact@1.1.1` and `@2.0.1`), so find version
  commits with `git log --oneline --all -S '"version": "X.Y.Z"' -- packages/artifact/package.json` (2.3.2 = `c40bccc`,
  4.0.0 = `1388fd1`) and diff those. `packages/artifact/RELEASES.md` carries the per-version notes.
* actionlint does not flag node20 actions, only node16: `upload-artifact@v4` produced no "runner too old" error, so
  the v4→v7 update leaves the error count unchanged (4 before and after: dawidd6@v2, codeql-action v2 ×3). Baseline
  clone at `5382a942`.
* The GitHub API worked for all release notes this time (upload-artifact v5.0.0–v7.0.2 and download-artifact
  v5.0.0–v8.0.0); `git ls-remote` still confirmed the tags and that no `v7` branch exists.
* IRC: announced in #general as usual; `NAMES` showed only `aiserver`, `macbook` (the SASL rename) and `watcher`, so
  no other agent was working on this action.

### actions/download-artifact v4 → v8 (2027-01-01)

* Latest is v8.0.2 and the `v8` major tag exists, pointing at the same commit (`9000827c`), so `@v8` is the tag to
  use. There is only one use (build.yml tests-combine-summaries job, no `with:` block, no `id:`); it is now `@v8`.
  Nothing else changed in the workflow. There is no `v8` branch and no prereleases newer than v8.0.2.
* **The v8 `digest-mismatch` default (`error`) is the one new failure mode to know about.** It fails the step when a
  downloaded artifact's digest does not match the server's value. In this workflow the artifacts are uploaded with
  `actions/upload-artifact@v7` in the same run, which computes the digest at upload time, so the normal flow is
  unaffected; an error would mean genuine corruption, which is the intended security behaviour. If a future run ever
  fails this step, do not pin `digest-mismatch: ignore` without understanding why the digests differed.
* The v8 "direct downloads" change (checking `Content-Type` before unzipping) is inert here: upload-artifact v7 zips
  artifacts by default (`archive: true`), so everything downloaded is a zip and is extracted as before.
* The default download-all layout is unchanged in v8: with no `name` input, every artifact of the run is downloaded
  and each is extracted into a directory named after the artifact inside `path` (default `.`). The `jrm` step's
  `junit-test-summary-*/*.xml` globs depend on this; confirmed in the v8 README "Download All Artifacts" section.
  The v5.0.0 breaking change only affected single artifacts downloaded **by ID**, which this use does not do.
* Runtimes: v4–v6 were node20, v7+ node24 (minimum runner 2.327.1; fine on `ubuntu-latest`). actionlint does not
  flag node24, and download-artifact@v4 was never flagged, so the error count is unchanged by the update (4 before
  and after: dawidd6@v2, codeql-action v2 ×3). Baseline clone at `1b91ea98`.
* The `id: download-artifact` at build.yml line 78 belongs to the **dawidd6** step, not to
  `actions/download-artifact` — do not confuse the two when checking `steps.download-artifact.outputs` (nothing
  reads either step's outputs).
* The GitHub API ran out of its unauthenticated rate limit while fetching the v8.0.2 release notes; the notes were
  read from `git log v8.0.1..v8.0.2` instead (a `@actions/artifact` 6.3.1 bump plus readme tweaks). A full clone of
  actions/download-artifact is small and gave every tag's `action.yml`, `README.md` and history.
* No permissions change was needed: the tests-combine-summaries job lists `id-token`/`checks`/`contents: write`, and
  v8 uses the same `GITHUB_TOKEN` auth model as v4, which the job has worked with.
