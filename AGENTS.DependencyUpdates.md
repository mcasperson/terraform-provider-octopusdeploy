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
| `software.sslmate.com/src/go-pkcs12` | v0.4.0 | v0.8.0 |  | ✓ | v0.4.0 → v0.8.0 with `go get software.sslmate.com/src/go-pkcs12@latest` + `go mod tidy`. The diff is go.mod and go.sum only (one version line, three go.sum lines); no other direct or indirect dependency moved and no provider code changed - every API the provider uses (`Decode`, `DecodeChain`, `Encode`, `EncodeTrustStore`, `Passwordless.Encode`) keeps its signature. The upstream has no GitHub releases; the 27 commits between the two tags (SSLMate/go-pkcs12, origin software.sslmate.com) are additive or hardening: ML-DSA private key decoding, PBMAC1 (RFC 9579) encode/decode with key-length bounds (a security fix, see OpenSSL CVE-2026-34181), SHA-512 MAC and PRF decoding, a new `Modern2026` encoder, rejection of invalid IV lengths in PBES2, and `pkcs12:`-prefixed error texts - the provider only tests `err != nil`, so none of this reaches it. The module's `go` directive moved 1.19 → 1.26.0 with `toolchain go1.27.4`; the provider's go.mod already says `go 1.26.0`, so no bump was needed and the installed go1.26.0 builds it. Tests run 2026-12-31 against the local instance (http://localhost:8081): `go mod verify`, `go build ./...` and `go vet ./...` pass; the complete suite per the Commands recipe (`TF_ACC=1 TF_ACC_LOCAL=1 Skip_Legacy_Tests=1`) left `internal`, `internal/errors`, `octopusdeploy_framework/schemas` and `octopusdeploy_framework/util` ok; `octopusdeploy_framework` ran 2756 s and failed only on the 20 pre-existing environmental tests; `octopusdeploy` truncated at 11.6 s on the pre-existing `TestAccAWSOIDCAccountBasic` panic and was re-run with that one test excluded through `-run` (no tree modification), taking 46.3 s and failing only on the 6 pre-existing stale-config tests. No rate-limit refusal occurred in any run. All 27 failures were reproduced identically against an unmodified HEAD copy (`git archive HEAD` at /tmp/depu-head-copy, go-pkcs12 v0.4.0) - the list and the evidence are in the Agent notes. The pkcs12-specific tests were re-run explicitly and are green: `TestGenerateCertificate`, `TestAccOctopusDeployTentacleCertificate`, the four `TestAccPlatformHubAzureSubscriptionAccount…` acceptance tests, and `TestPlatformHubAzureSubscriptionAccountCertificateValidator` (green with the schemas package). Platform Hub version-control settings, which the suite rewrites, were restored to the local phgitsrv afterwards. | ✓ | Accepted - no new test failures. Diff vs HEAD is go.mod (one line), go.sum (the two go-pkcs12 entries) and this state file only: the sole direct dependency that moved is `software.sslmate.com/src/go-pkcs12` v0.4.0 → v0.8.0, it has no Group (updated alone; a single direct dependency, so no group concern), and no provider or test code changed and no test was skipped, deleted or weakened. v0.8.0 is the latest (`go list -m -versions` ends at v0.8.0, matching the Latest column). `go mod tidy` is a no-op, `go mod verify` passes, `go build ./...` and `go vet ./...` are clean (the HEAD copy also builds and vets cleanly on v0.4.0). The module's `go` directive moved to 1.26.0 with `toolchain go1.27.4`; the provider's `go 1.26.0` already covers it and the dependency's toolchain line forces nothing on the main module. The provider compiles unchanged, so the API it uses (`Decode`, `DecodeChain`, `Encode`, `EncodeTrustStore`, `Passwordless.Encode`) is stable across the bump. Full suite run by the judge against the local instance (http://localhost:8081; `go test ./... -count=1 -timeout 0` with `TF_ACC=1 TF_ACC_LOCAL=1 Skip_Legacy_Tests=1`): `internal`, `internal/errors`, `octopusdeploy_framework/schemas` and `octopusdeploy_framework/util` ok; `octopusdeploy_framework` FAIL after 2772 s on 20 tests; `octopusdeploy` truncated at 8.6 s by the `TestAccAWSOIDCAccountBasic` panic. No rate-limit refusal in any run (0 matches), so no test needed a rate-limit re-run. NEW test failures: none. All 27 failing tests are pre-existing and were each re-run against an unmodified HEAD copy (`git archive HEAD` at /tmp/judge-head-copy, go-pkcs12 v0.4.0, same instance and settings), where they fail identically - listed separately for a second pass, all out of scope per the current rules: (a) `TestAccAWSOIDCAccountBasic` panics with a nil dereference at `octopusdeploy/account_test.go:12` because the test builds its check prefix as `octopusdeploy_aws_account.` while the config creates an `octopusdeploy_aws_openid_connect_account` (`resource_aws_openid_connect_account_test.go:20`) - reproduced on HEAD; the one-line prefix fix is its own pending change, not this dependency step. (b) 6 legacy stale-config tests that the panic hid - `TestAccOctopusDeployChannelWithOneRule`, `TestAccOctopusDeployChannelWithOneRuleWithUpdate`, `TestAccOctopusDeployChannelWithTwoRules` (config uses a removed `actions` argument in a channel rule), `TestAccOctopusDeployDynamicWorkerPoolBasic` (a self-hosted server offers no dynamic worker images), `TestAccListeningTentacleDeploymentTarget` (config missing required `roles` and `tentacle_url`), `TestAccTeamUserRole` (user-role creation refused) - the judge re-ran the other 176 legacy tests via `-run` excluding the panicking one (no tree modification): exactly these 6 fail, identically on HEAD. (c) 19 `*UpgradeFromSDK_ToPluginFramework` framework tests (`terraform init` cannot install the published provider; this machine's proxy blocks `release-assets.githubusercontent.com`) and `TestAccPlatformHubGitHubConnectionAdversarial` (needs external `githubapp.octopus.com`, which answers Unauthorized) - all 20 re-run against HEAD, all fail identically. pkcs12-specific tests are green on v0.8.0: `TestPlatformHubAzureSubscriptionAccountCertificateValidator` (schemas; exercises Encode/EncodeTrustStore/DecodeChain), `TestGenerateCertificate`, `TestAccOctopusDeployTentacleCertificate` and `TestAccPlatformHubAzureSubscriptionAccountCertificateThumbprint` (framework; exercise Passwordless.Encode/Decode). Instance hygiene: the full suite rewrites Platform Hub version control, so the judge PUT it back to the local phgitsrv (`http://127.0.0.1:18080/hub`, anonymous, base path `.octopus`, DefaultBranch main) and read it back; the rate-limiting policies are at the instance defaults. No secrets or personal information in the diff. |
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
  **Corrected 2026-12-31**: at HEAD `33532b02` both tests pass (re-run explicitly); later commits fixed them, so this bullet no longer
  describes HEAD. The full suite was run with the go-pkcs12 update - see the next section.
* The group `plugin-protocol` is needed because `terraform-plugin-go` v0.31.0 adds methods to its `ProviderServer` interfaces.
  `terraform-plugin-sdk/v2` v2.34.0, `terraform-plugin-mux` v0.16.0 and `terraform-plugin-framework` v1.11.0 do not have them, so they do not
  compile with it. With all four at their latest versions, `go vet ./...` passes without changing the provider.
* `terraform-plugin-framework-validators` v0.19.0 needs a newer `terraform-plugin-framework`, and `terraform-plugin-testing` v1.16.0 a newer
  `terraform-plugin-sdk/v2`. Updating either one before the group pulls in several direct dependencies.
* `terraform-plugin-log` and `go-cty` come before the group because the group requires newer versions of both.
* `go vet ./...` also passes with the latest `go-octopusdeploy` and `go-pkcs12`, and with every module in the table at its latest version. No
  tests were run with the new versions.

### go-pkcs12 v0.4.0 → v0.8.0, reworked 2026-12-31 after two earlier judge rejections

* The update itself is two lines of go.mod and three of go.sum; `go get software.sslmate.com/src/go-pkcs12@latest` + `go mod tidy` moved
  nothing else, and the provider compiles unchanged because no API it uses moved. Upstream release notes do not exist as GitHub releases -
  `SSLMate/go-pkcs12` has tags only - so read the change from `GET https://api.github.com/repos/SSLMate/go-pkcs12/compare/v0.4.0...v0.8.0`
  (27 commits, all additive or hardening) and from the module's own go.mod (`go` 1.19 → 1.26.0, `toolchain go1.27.4`; the provider's
  `go 1.26.0` directive already covers it, and the dependency's toolchain line does not force anything on the main module).
* **The complete suite, measured 2026-12-31 against the local instance** (framework package 2756 s, legacy 46.3 s, no rate-limit refusal in
  any run): every failure is pre-existing and was reproduced identically against an unmodified HEAD copy made with
  `git archive HEAD | tar -x -C /tmp/depu-head-copy` (its go.mod pins v0.4.0; run with `GOFLAGS=-buildvcs=false` because the copy has no
  `.git`). The 27:
  * `TestAccAWSOIDCAccountBasic` (legacy) - panics with a nil dereference in `testAccountExists` and aborts the whole legacy package at
    ~11 s. Root cause: `octopusdeploy/resource_aws_openid_connect_account_test.go:20` builds the check prefix as
    `octopusdeploy_aws_account.` while the configuration creates an `octopusdeploy_aws_openid_connect_account`. The one-line fix
    (change the prefix) makes the test pass and the package complete in ~44 s, but the judge ruled twice that a test-config fix must not
    ride on a dependency step, so it stays pending as its own separate change. This run avoided the truncation **without touching the
    tree**: `go test ./octopusdeploy/ -run` over all 176 other test names (generated with `go test -list`). That is the recipe for any
    future step that needs complete legacy results at a dirty-free HEAD.
  * 6 legacy stale-config tests, all failing identically at HEAD: `TestAccOctopusDeployChannelWithOneRule`,
    `TestAccOctopusDeployChannelWithOneRuleWithUpdate`, `TestAccOctopusDeployChannelWithTwoRules` (configuration uses a removed `actions`
    argument inside a channel rule), `TestAccOctopusDeployDynamicWorkerPoolBasic` (a self-hosted server offers no dynamic worker images),
    `TestAccListeningTentacleDeploymentTarget` (configuration missing the required `roles` and `tentacle_url` arguments) and
    `TestAccTeamUserRole` (user-role creation refused with "Resource is not found").
  * 19 `*UpgradeFromSDK_ToPluginFramework` tests (framework) - `terraform init` cannot install the published provider because the machine's
    proxy filters `release-assets.githubusercontent.com`.
  * `TestAccPlatformHubGitHubConnectionAdversarial` (framework) - needs the external `githubapp.octopus.com`, which answers Unauthorized.
  * Run logs of the session: /tmp/depsuite-run1.log (complete suite on the updated tree), /tmp/legacy-run.log (legacy re-run),
    /tmp/head-legacy-6.log, /tmp/head-legacy-oidc.log, /tmp/head-framework-20.log (HEAD-copy evidence). /tmp is volatile; the commands above
    reproduce all of it.
* The earlier judge requirement that the suite be fully green is superseded by the current task rules: pre-existing failures are out of
  scope once demonstrated against an unmodified HEAD, and they are listed above and in the row's Notes.
* Instance hygiene after a full-suite run, both measured again this session: Platform Hub version control is left pointing at
  `https://github.com/acme/hello-world.git` and must be `PUT` back to `http://127.0.0.1:18080/hub` (anonymous, base path `.octopus`,
  `DefaultBranch: main`, read the settings back afterwards). The rate-limiting policies were untouched by this run's suite (no policy test
  failed or was skipped mid-restore); snapshot them anyway before a run if a policy test is in scope.
* pkcs12-specific confidence, for the next agent: the five files that import the module are `resource_tentacle_certificate.go` (+ test),
  `schemas/platform_hub_azure_subscription_account_validators.go` (+ two tests). The schemas unit tests exercise
  `Encode`/`EncodeTrustStore`/`DecodeChain` and the framework acceptance tests exercise `Passwordless.Encode`/`Decode`; all green with
  v0.8.0.
