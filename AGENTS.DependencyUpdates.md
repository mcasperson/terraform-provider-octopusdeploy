# Dependency updates

This file tracks the work of updating the Go dependencies of the provider, one small step at a time. Each step updates one direct
dependency from the first table to its latest stable version, or one group of them when they cannot be updated separately. The
provider code only changes when an update requires it, and all tests must pass before the next update starts.

## Rules

* Work through the "Direct dependencies" table from the top. The order matters: a module comes after the ones it requires, so
  that updating it does not pull in a second direct dependency.
* Update one direct dependency at a time. Rows with the same value in the Group column are the exception, and are updated together.
  Only add a group after showing that the update does not compile, or that Go does not allow it, without the other module.
* Do not update indirect dependencies on their own. They only change when `go get` or `go mod tidy` requires it. Do not use `go get -u`.
* Only change the provider code when the new version requires it. Do not skip, delete or weaken a test to make an update pass.
* GitHub Actions, container images and the Go version itself are not part of this work. If an update raises the `go` directive in
  `go.mod`, say so in the Notes.
* Keep the `exclude` of `github.com/docker/docker` in `go.mod`, and read "Dependencies: scanners, and the container libraries of
  the tests" in `AGENTS.md` before changing it.

## Direct dependencies

The 16 modules that `go.mod` requires directly. "Starting version" and "Latest" were read on 2026-12-31, so check for a newer version
with `go list -m -u <module>` before each update.

* **Updated**: empty when there is still work to do, `✓` when the dependency is updated or was already at the latest version, and
  `x` when it cannot be updated. The Notes must then explain why, and `go.mod` and the code must be unchanged.
* **Notes**: the versions before and after, any code that had to change and why, and what was tested.
* **Judge Result**: `✓` when the judge accepts the update and `✗` when it rejects it. A row with `✗` has to be done again.
* **Judge Notes**: what the judge found, and what has to be fixed after a rejection.

| Dependency | Starting version | Latest | Group | Updated | Notes | Judge Result | Judge Notes |
|---|---|---|---|---|---|---|---|
| `software.sslmate.com/src/go-pkcs12` | v0.4.0 | v0.8.0 |  | | | | |
| `github.com/OctopusDeploy/go-octopusdeploy/v2` | v2.124.2 | v2.125.0 |  | | | | |
| `github.com/hashicorp/terraform-plugin-log` | v0.9.0 | v0.11.0 |  | | | | |
| `github.com/hashicorp/go-cty` | v1.4.1-0.20200723130312-85980079f637 | v1.5.0 |  | | | | |
| `github.com/hashicorp/terraform-plugin-go` | v0.23.0 | v0.31.0 | plugin-protocol | | | | |
| `github.com/hashicorp/terraform-plugin-sdk/v2` | v2.34.0 | v2.41.1 | plugin-protocol | | | | |
| `github.com/hashicorp/terraform-plugin-mux` | v0.16.0 | v0.23.1 | plugin-protocol | | | | |
| `github.com/hashicorp/terraform-plugin-framework` | v1.11.0 | v1.19.0 | plugin-protocol | | | | |
| `github.com/hashicorp/terraform-plugin-framework-validators` | v0.12.0 | v0.19.0 |  | | | | |
| `github.com/hashicorp/terraform-plugin-testing` | v1.8.0 | v1.16.0 |  | | | | |
| `github.com/google/uuid` | v1.6.0 | v1.6.0 |  | | | | |
| `github.com/hashicorp/terraform-plugin-docs` | v0.25.0 | v0.25.0 |  | | | | |
| `github.com/hashicorp/terraform-plugin-framework-timetypes` | v0.5.0 | v0.5.0 |  | | | | |
| `github.com/OctopusSolutionsEngineering/OctopusTerraformTestFramework/v2` | v2.0.3 | v2.0.3 |  | | | | |
| `github.com/stretchr/testify` | v1.12.1 | v1.12.1 |  | | | | |
| `github.com/testcontainers/testcontainers-go` | v0.45.0 | v0.45.0 |  | | | | |

## Commands

Print the next dependency to update. The `workid` of a group is its first row that is not finished.

```bash
python3 - <<'PY'
import json, re
rows, inside = [], False
for line in open("AGENTS.DependencyUpdates.md", encoding="utf-8"):
    if line.startswith("## "):
        inside = line.strip() == "## Direct dependencies"
    if inside and line.startswith("| `"):
        cells = [c.strip() for c in re.split(r"(?<!\\)\|", line.strip())[1:-1]]
        rows.append({"name": cells[0].strip("`"), "updated": cells[4], "judge": cells[6]})
todo = [r for r in rows if r["updated"] not in ("✓", "✅", "x") or r["judge"] in ("✗", "❌", "x")]
print(json.dumps({"proceed": bool(todo), "remaining": len(todo), "total": len(rows),
                  "workid": todo[0]["name"] if todo else ""}))
PY
```

Update a dependency, and list the direct dependencies that changed since the last commit:

```bash
go get <module>@latest    # name every module of a group in one command
go mod tidy
diff <(git show HEAD:go.mod | grep -v '// indirect') <(grep -v '// indirect' go.mod)
```

Check the result. Without `TF_ACC_LOCAL`, `OCTOPUS_URL` and `OCTOPUS_APIKEY` the acceptance tests do not use the local Octopus:

```bash
export GOFLAGS=-buildvcs=false
go mod verify && go build ./... && go vet ./...
TF_ACC=1 TF_ACC_LOCAL=1 Skip_Legacy_Tests=1 OCTOPUS_URL='http://localhost:<port>' OCTOPUS_APIKEY='<key>' go test ./... -count=1 -timeout 0
```

Many tests at once can reach the rate limit of the local Octopus (`Rate limit exceeded`). Run the tests that failed with that message again
in smaller groups. They must pass before the update is finished.

## Agent notes

Agents save what they learn here, for the agents that come after them. Add a heading for each subject, keep it short, and correct or
remove notes that are no longer true.

### Measured before the first update (2026-12-31)

* `go mod tidy` changes nothing, so any change it makes comes from the update.
* **Two tests already fail without any update**: `TestEveryObjectIsBuiltWithoutPanicking` (`resource_runbook_snapshot.go:370` is not in
  `objectMappers`) and `TestNoCallIsBoundToTheSpaceOfTheProvider` (`resource_scoped_user_role.go:163`). The complete test suite was not run.
* The group `plugin-protocol` is needed because `terraform-plugin-go` v0.31.0 adds methods to its `ProviderServer` interfaces.
  `terraform-plugin-sdk/v2` v2.34.0, `terraform-plugin-mux` v0.16.0 and `terraform-plugin-framework` v1.11.0 do not have them, so they do not
  compile with it. With all four at their latest versions, `go vet ./...` passes without changing the provider.
* `terraform-plugin-framework-validators` v0.19.0 needs a newer `terraform-plugin-framework`, and `terraform-plugin-testing` v1.16.0 a newer
  `terraform-plugin-sdk/v2`. Updating either one before the group pulls in several direct dependencies.
* `terraform-plugin-log` and `go-cty` come before the group because the group requires newer versions of both.
* `go vet ./...` also passes with the latest `go-octopusdeploy` and `go-pkcs12`, and with every module in the table at its latest version. No
  tests were run with the new versions.
