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
| `github.com/OctopusDeploy/go-octopusdeploy/v2` | v2.124.2 | v2.125.0 |  | ✓ | v2.124.2 → v2.125.0 with `go get github.com/OctopusDeploy/go-octopusdeploy/v2@latest` + `go mod tidy`. The diff is go.mod and go.sum only (one version line in each); no other direct or indirect dependency moved and **no provider code changed**. The release is purely additive: its 7 commits (`bb389162`…`149499d5`) add two new packages, `pkg/credentials/v2` and `pkg/platformhubgitcredential/v2`, over the new `/api/{space}/git-credentials/…/v2` and `/api/platformhub/git-credentials/…/v2` routes (11 new files, 678 added lines), plus CHANGELOG.md and version.txt. Nothing existing was touched, and the `go.sum` `/go.mod` hash is byte-identical between the two versions, so the dependency's own requirements did not move either. The provider imports the **v1** packages (`pkg/credentials`, `pkg/platformhubgitcredential`) in 16 files and none of those changed, so it compiles unchanged; adopting the new v2 packages would be adopting a new feature and is out of scope. The module's `go` directive is unchanged at `go 1.26.0`, so no bump. Tests run 2026-12-31 against the local instance (http://localhost:8081): `go mod verify`, `go build ./...` and `go vet ./...` pass, and `go mod tidy` is a no-op. Full suite per the Commands recipe (`TF_ACC=1 TF_ACC_LOCAL=1 Skip_Legacy_Tests=1`): `internal`, `internal/errors`, `internal/test`, `octopusdeploy_framework/schemas` and `octopusdeploy_framework/util` ok; `octopusdeploy_framework` FAIL after 2049 s on 20 tests; `octopusdeploy` ran to completion in 44.9 s (**no panic**) on 6 tests. No rate-limit refusal in any run (0 matches). Of the 26 failures, 22 are pre-existing and were each reproduced identically against an unmodified HEAD copy (`git archive HEAD` at /tmp/depu-gooctod-head, go-octopusdeploy v2.124.2) — the failure *sets* are identical, `comm -3` empty for both packages (15 `*UpgradeFromSDK_ToPluginFramework` + `TestAccPlatformHubGitHubConnectionAdversarial`; 6 legacy stale-config tests). The remaining 4 (`TestAccScriptModule{DuplicateName,KeepsWhatIsConfigured,InAnotherSpace,Import}`) were **not** pre-existing: the 60 GB root filesystem filled during the 34-minute framework run, which made SQL Server refuse writes (`Could not allocate space for object 'dbo.Event'.'PK_Event_Id' … 'PRIMARY' filegroup is full`) and Terraform fail (`no space left on device`). After freeing 6.6 GB with `go clean -cache` + `docker builder prune -f`, deleting the three dangling script modules the failed run left (`LibraryVariableSets-1324/1326/1327`) and re-running the four, all four are green (`ok … 16.4s`). Platform Hub version control, which the suite rewrites, was PUT back to the local phgitsrv and read back identical; the rate-limiting policies are unchanged. See the Agent notes for the full list and the disk-space pitfall. | ✓ | Accepted - no new test failures. Diff vs HEAD is go.mod (one line), go.sum (the two go-octopusdeploy entries) and this state file only (`git diff --name-only` → AGENTS.DependencyUpdates.md, go.mod, go.sum; no untracked files): the sole direct dependency that moved is `github.com/OctopusDeploy/go-octopusdeploy/v2` v2.124.2 → v2.125.0, so the minimum set was updated and no Group was needed - nothing had to be updated alongside it, because the module's own `go.sum` `/go.mod` hash is byte-identical between the two tags (its requirements did not move) and no indirect dependency changed at all. v2.125.0 is the latest (`go list -m -versions` ends at v2.125.0; the GitHub tag list agrees). `go mod verify` passes, `go mod tidy` is a no-op (go.mod and go.sum unchanged afterwards), `go build ./...` and `go vet ./...` are clean. The release is purely additive - `GET https://api.github.com/repos/OctopusDeploy/go-octopusdeploy/compare/v2.124.2...v2.125.0` shows 7 commits and 11 new files under `pkg/credentials/v2` and `pkg/platformhubgitcredential/v2` plus CHANGELOG.md and version.txt, touching nothing existing - and the provider imports only the v1 packages (`pkg/credentials` 13 sites, `pkg/platformhubgitcredential` 3; the `pkg/environments/v2/…` imports are a pre-existing, unrelated v2 subpackage), so no code change was required and none was made. No test was skipped, deleted or weakened, and the diff carries no secrets or personal information. Full suite run by the judge against the local instance (http://localhost:8081; `go test ./... -count=1 -timeout 0 -p 1` with `TF_ACC=1 TF_ACC_LOCAL=1 Skip_Legacy_Tests=1`, packages serialised because this box has ~4 GB available): `internal`, `internal/errors`, `internal/test`, `octopusdeploy_framework/schemas` and `octopusdeploy_framework/util` ok; `octopusdeploy` FAIL after 44.3 s (**no panic** - `TestAccAWSOIDCAccountBasic` passes at this HEAD, so the `-run`-exclusion recipe was not needed) on 6 tests; `octopusdeploy_framework` FAIL after 2653 s on 20 tests. **No rate-limit refusal in any run** (0 matches for `Rate limit exceeded`), so no test needed a rate-limit re-run, and no disk error occurred (0 matches for `no space left on device` and for `filegroup is full`; after `go clean -cache` + `docker builder prune -f` before the run, the root filesystem never dropped below 5.6 GB free). NEW test failures: **none** - all 26 failing tests were re-run against an unmodified HEAD copy (`git archive HEAD` at /tmp/judge-head, go-octopusdeploy v2.124.2, same instance and settings) and every one fails identically there; the failure *sets* are identical (`diff` empty for both packages), and the legacy set was additionally re-run in isolation on the updated tree with the same result. Pre-existing failures, out of scope per the current rules, listed for a second pass: (a) framework, 19 `*UpgradeFromSDK_ToPluginFramework` - `terraform init` cannot install the published provider because this machine's proxy filters `release-assets.githubusercontent.com` (`Error while installing octopusdeploylabs/octopusdeploy v0.21.1 … Filtered`): `TestAmazonWebServicesAccountResource_`, `TestArtifactoryGenericFeedResource_`, `TestAwsElasticContainerRegistryResource_`, `TestAzureContainerRegistryResource_`, `TestAzureSubscriptionAccountResource_`, `TestChannelResource_`, `TestEnvironmentResource_`, `TestGitHubFeed_`, `TestGoogleContainerRegistryResource_`, `TestHelmFeedResource_`, `TestMavenResource_`, `TestNugetFeed_`, `TestRunbookResource_`, `TestScopedUserRoleResource_` and `_WithScopes`, `TestSpaceResource_`, `TestTeamResource_` and `_WithUserRole`, `TestTenantProjectResource_`; (b) framework, `TestAccPlatformHubGitHubConnectionAdversarial` - needs the external `githubapp.octopus.com`, which answers Unauthorized at step 11 of 11; (c) legacy, 6 stale-config/environmental tests - `TestAccOctopusDeployChannelWithOneRule`, `TestAccOctopusDeployChannelWithOneRuleWithUpdate`, `TestAccOctopusDeployChannelWithTwoRules` (config uses a removed `actions` argument inside a channel rule), `TestAccOctopusDeployDynamicWorkerPoolBasic` (a self-hosted server offers no dynamic worker images), `TestAccListeningTentacleDeploymentTarget` (config missing the required `name`, `roles`, `tentacle_url`, `environments` and `thumbprint`), `TestAccTeamUserRole` (user-role creation refused with "Resource is not found"). Evidence: /tmp/judge-suite-updated.log (full suite), /tmp/judge-head-legacy.log and /tmp/judge-head-fw.log (HEAD copy), /tmp/judge-updated-legacy2.log (isolation re-run). For whoever fixes (c): `TestAccTeamUserRole` is the only one of the six whose failure is an API refusal rather than a static-config error, so re-check it for flakiness first. Instance hygiene after the run: the suite had left Platform Hub version control at `https://github.com/acme/hello-world.git`, so the judge PUT it back to the local phgitsrv (`http://127.0.0.1:18080/hub`, anonymous, base path `.octopus`, `DefaultBranch: main`) and read it back byte-identical; the three rate-limiting policies are unchanged from their pre-run values (8000/200 enabled+audit, 5000/100 disabled, 120/200 enabled). Pre-existing instance debris, not caused by this step and left untouched: spaces `Spaces-4800 ltw-probe-534147`, `Spaces-2071 gh341 scratch`, `Spaces-232`/`Spaces-233 gh45 …`, the `CHAOS*` spaces, and script-module library variable sets `LibraryVariableSets-490 gh275-…` and `LibraryVariableSets-491 gh341-…`; none matches a prefix this run's tests create, which completed with no disk or API failure. |
| `github.com/hashicorp/terraform-plugin-log` | v0.9.0 | v0.11.0 |  | ✓ | v0.9.0 → v0.11.0 with `go get github.com/hashicorp/terraform-plugin-log@latest` + `go mod tidy`. The diff is go.mod (one line) and go.sum (the two `terraform-plugin-log` entries) and nothing else: no other direct or indirect dependency moved and **no provider code changed**. It updates **alone**, so no Group was needed and none was added — the compile and `go vet ./...` pass with the old `terraform-plugin-go` v0.23.0, `terraform-plugin-sdk/v2` v2.34.0, `terraform-plugin-mux` v0.16.0 and `terraform-plugin-framework` v1.11.0 still in place (the `plugin-protocol` group is about those four, not about this module). The two releases are additive: v0.10.0 raises the module's `go` directive to 1.24, deprecates `tfsdklog.RegisterTestSink` in favour of `tfsdklog.ContextWithTestLogging` and adds `tfsdklog.ContextWithStandardLogging()`; v0.11.0 raises it to 1.25. Nothing was removed or renamed, and the provider imports only the `tflog` package and only its four root-logger helpers (`tflog.Info` 246 call sites, `Debug` 173, `Warn` 13, `Error` 12 across 79 files); `tflog/log.go` — where those four live — is not in the tag-pair's changed-file list, so their signatures are untouched, and no `_test.go` file in the repository references `tflog`, `tfsdklog` or `tflogtest` at all, so no test asserts on log output. The module's `go` directive moved 1.19 → 1.25.0; the provider's `go.mod` already says `go 1.26.0`, so no bump was needed. Tests run 2026-12-31 against the local instance (http://localhost:8081): `go mod verify`, `go build ./...` and `go vet ./...` pass, and `go mod tidy` is a no-op. `go test . ./internal/... ./octopusdeploy_framework/schemas/... ./octopusdeploy_framework/util/...` → all ok. `go test ./octopusdeploy/` ran to completion in 48.8 s with **no panic** on the 6 pre-existing stale-config tests. `go test ./octopusdeploy_framework/` failed after 2741 s on the 20 pre-existing tests (19 `*UpgradeFromSDK_ToPluginFramework` + `TestAccPlatformHubGitHubConnectionAdversarial`). **No new failures**, and no rate-limit refusal, no `no space left on device` and no `filegroup is full` in either run. All 26 were reproduced identically against an unmodified HEAD copy (`git archive HEAD` at `~/scratch/depu-tpl/head`, `terraform-plugin-log` v0.9.0, which builds and vets cleanly there and where `go mod tidy` is also a no-op): the framework failure *sets* are identical (`diff` empty) and every one of the 20 also fails with the same first line there, and the same 6 legacy tests fail the same way. The pre-existing errors are listed in the Agent notes. Platform Hub version control, which the suite rewrites, was `PUT` back to the local phgitsrv and read back identical; the three rate-limiting policies are unchanged; no new space or other debris was left. | ✓ | Accepted - no new test failures. Diff vs HEAD is go.mod (one line), go.sum (the two `terraform-plugin-log` entries) and this state file only (`git diff --name-only` → AGENTS.DependencyUpdates.md, go.mod, go.sum; no untracked files): the sole direct dependency that moved is `github.com/hashicorp/terraform-plugin-log` v0.9.0 → v0.11.0, so the minimum set was updated and no Group was needed - the tree compiles and vets with the four `plugin-protocol` modules still at their old versions, and `go-hclog v1.6.3` (v0.11.0's own requirement) was already an indirect dependency of the provider, so no indirect dependency changed at all. v0.11.0 is the latest (`go list -m -versions` ends at v0.11.0, matching the Latest column). `go mod verify` passes, `go mod tidy` is a no-op (go.mod and go.sum byte-identical afterwards), `go build ./...` and `go vet ./...` are clean; the unmodified HEAD copy also builds and vets cleanly on v0.9.0. The provider's whole surface on the library is `tflog`'s four root-logger helpers, and the tag-pair comparison (`GET https://api.github.com/repos/hashicorp/terraform-plugin-log/compare/v0.9.0...v0.11.0`, 158 commits) confirms `tflog/log.go` is not among the changed files and the changes are additive (new `tflog`/`tfsdklog` provider and subsystem logging, log-level guards, a stdlib sink) plus one deprecation (`tfsdklog.RegisterTestSink`) the provider does not use; no `_test.go` file references `tflog`, `tfsdklog` or `tflogtest`, so no test asserts on log output. The module's `go` directive moved to 1.25.0, covered by the provider's `go 1.26.0`. No test was skipped, deleted or weakened, and the diff carries no secrets or personal information. Full suite run by the judge against the local instance (http://localhost:8081; `go test ./... -count=1 -timeout 0 -p 1` with `TF_ACC=1 TF_ACC_LOCAL=1 Skip_Legacy_Tests=1`, packages serialised because this box has ~3 GB available, after `go clean -cache` + `docker builder prune -f`): `internal`, `internal/errors`, `internal/test`, `octopusdeploy_framework/schemas` and `octopusdeploy_framework/util` ok; `octopusdeploy` FAIL after 44.9 s (**no panic**, no truncation - `TestAccAWSOIDCAccountBasic` passes at this HEAD) on 6 tests; `octopusdeploy_framework` FAIL after 2589 s on 20 tests. **No rate-limit refusal in any run** (0 matches for `Rate limit exceeded`), so no test needed a rate-limit re-run, and no disk error occurred (0 matches for `no space left on device` and for `filegroup is full`; free space never dropped below 4.9 GB and rose back to 5.5 GB as the tests cleaned up). NEW test failures: **none** - all 26 failing tests were re-run against an unmodified HEAD copy (`git archive HEAD` at ~/scratch/depu-tpl-judge/head, terraform-plugin-log v0.9.0, same instance and settings, `-run` over exactly the failing names) and every one fails identically there: the failure *sets* are identical (`diff` of the sorted name lists is empty) and the first error line of every test matches on file, line number and message (26/26, 0 mismatches). Pre-existing failures, out of scope per the current rules, listed for a second pass: (a) framework, 19 `*UpgradeFromSDK_ToPluginFramework` - `terraform init` cannot install the published provider because this machine's proxy filters `release-assets.githubusercontent.com` (`TestStep 1/3 running init: exit status 1`): `TestAmazonWebServicesAccountResource_`, `TestArtifactoryGenericFeedResource_`, `TestAwsElasticContainerRegistryResource_`, `TestAzureContainerRegistryResource_`, `TestAzureSubscriptionAccountResource_`, `TestChannelResource_`, `TestEnvironmentResource_`, `TestGitHubFeed_`, `TestGoogleContainerRegistryResource_`, `TestHelmFeedResource_`, `TestMavenResource_`, `TestNugetFeed_`, `TestRunbookResource_`, `TestScopedUserRoleResource_` and `_WithScopes`, `TestSpaceResource_`, `TestTeamResource_` and `_WithUserRole`, `TestTenantProjectResource_`; (b) framework, `TestAccPlatformHubGitHubConnectionAdversarial` - needs the external `githubapp.octopus.com`, which answers Unauthorized at step 11 of 11; (c) legacy, 6 stale-config/environmental tests - `TestAccOctopusDeployChannelWithOneRule`, `TestAccOctopusDeployChannelWithOneRuleWithUpdate`, `TestAccOctopusDeployChannelWithTwoRules` (config uses a removed `actions` argument inside a channel rule), `TestAccOctopusDeployDynamicWorkerPoolBasic` (a self-hosted server offers no dynamic worker images), `TestAccListeningTentacleDeploymentTarget` (config missing the required fields), `TestAccTeamUserRole` (user-role creation refused with "Resource is not found"). Evidence: ~/scratch/judge-tpl-suite.log (full suite), ~/scratch/judge-head-fw.log and ~/scratch/judge-head-legacy.log (HEAD copy), ~/scratch/judge-tpl-failures.txt and ~/scratch/judge-head-failures.txt (identical failure lists). For whoever fixes (c): `TestAccTeamUserRole` is the only one of the six whose failure is an API refusal rather than a static-config error, so re-check it for flakiness first. Instance hygiene after the run: the suite had left Platform Hub version control at `https://github.com/acme/hello-world.git`, so the judge PUT it back to the local phgitsrv (`http://127.0.0.1:18080/hub`, anonymous, `BasePath: .octopus`, `DefaultBranch: main`, `ProtectedDefaultBranch: false`, empty patterns) and read it back byte-identical; the three rate-limiting policies are unchanged from their pre-run values (8000/200 enabled+audit, 5000/100 disabled, 120/200 enabled). |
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

### go-octopusdeploy v2.124.2 → v2.125.0, 2026-12-31

* The update is one line of go.mod and two of go.sum, and the provider compiles unchanged. The release adds two packages
  (`pkg/credentials/v2`, `pkg/platformhubgitcredential/v2`) over the new `…/v2` git-credential routes; the provider imports only the v1
  packages, so nothing had to change. **A release with only new packages is the cheapest kind** — check `git diff` of the tag pair before
  assuming work: `GET https://api.github.com/repos/OctopusDeploy/go-octopusdeploy/compare/v2.124.2...v2.125.0` gives the commits and the
  per-file additions. Note `raw.githubusercontent.com` is **blocked** by this machine's proxy (403) while `api.github.com` works, so read
  file contents through the API's `contents` endpoint with `?ref=<tag>` and base64-decode.
* **The legacy package no longer truncates.** The `TestAccAWSOIDCAccountBasic` panic that the previous two steps had to work around is
  fixed at HEAD by `47bc20a7` ("Fix account existence check in tests and update prefix for AWS OIDC account resource"), which also drops
  its `SkipCI`. `go test ./octopusdeploy/` now runs to completion in ~45 s with no panic, so the `-run`-exclusion recipe below is no
  longer needed — but keep it in reserve if a panic reappears, because it is the only way to get complete legacy results at a dirty-free
  HEAD.
* **The disk fills during a full framework run, and it fails tests that look like provider defects.** Measured: the root filesystem
  (60 GB) reached 100% about 30 minutes into the 2049 s framework run. Two distinct symptoms, both environmental:
  * SQL Server cannot extend its data files: `Could not allocate space for object 'dbo.Event'.'PK_Event_Id' in database 'Octopus' because
    the 'PRIMARY' filegroup is full.` This surfaces as an ordinary `Octopus API error` on whichever write happens to be in flight, so it
    can land on **any** resource — in this run it hit four `TestAccScriptModule*` tests, one of which failed only in its post-test
    destroy.
  * Terraform cannot write state or temp dirs: `no space left on device` on `terraform.tfstate.backup`, `errored.tfstate`,
    `mkdir /tmp/plugintest…`.
  Recovery that worked: `go clean -cache` (6.3 GB; the framework package's build cache dominates) + `docker builder prune -f`
  (74 MB) → 6.6 GB free. Then **delete the dangling resources the failed run left** before re-running, or a name/destroy check can trip
  over them: the three script modules were `LibraryVariableSets-1324/1326/1327`, listed with
  `GET /api/Spaces-1/libraryvariablesets?take=500&contentType=ScriptModule` (the test prefix is `gh341-`). All four tests were green on
  the re-run (`ok … 16.4s`). Always re-run anything that failed with a disk error before classifying it — do not record it as
  pre-existing on the strength of the message alone.
* **Check `df -h /` before starting a full run, and again after.** This box has ~60 GB and a full framework run consumes most of it.
  `free -g` matters too: at 3 GB available with swap in use, two concurrent `go test` binaries are not safe (see "Freeze scopes" in
  AGENTS.md), so run the framework and legacy suites sequentially.
* **Pre-existing failure list at this HEAD (22, all reproduced identically on an unmodified HEAD copy):**
  * framework, 15 `*UpgradeFromSDK_ToPluginFramework` — `terraform init` cannot install the published provider because the proxy blocks
    `release-assets.githubusercontent.com`. There are 21 such tests in the package; the other **6 pass or skip**
    (`TestSpaceResource_…`, `TestTeamResource_…`, `TestTeamResource_…_WithUserRole`, `TestTenantProjectResource_…`,
    `TestTenantResource_…`) — earlier notes said 19 failed, so recount rather than trusting the number.
  * framework, `TestAccPlatformHubGitHubConnectionAdversarial` — needs the external `githubapp.octopus.com`, which answers Unauthorized.
  * legacy, 6 stale-config/environmental tests — `TestAccOctopusDeployChannelWithOneRule{,WithUpdate}`,
    `TestAccOctopusDeployChannelWithTwoRules` (config uses a removed `actions` argument inside a channel rule),
    `TestAccOctopusDeployDynamicWorkerPoolBasic` (a self-hosted server offers no dynamic worker images),
    `TestAccListeningTentacleDeploymentTarget` (config missing the required `roles` and `tentacle_url`), `TestAccTeamUserRole`
    (user-role creation refused).
  * Evidence: /tmp/head-fw-22.log and /tmp/head-legacy-6.log against /tmp/depu-gooctod-head; the updated-tree logs are
    /tmp/depsuite-gooctod-main.log, /tmp/legacy-gooctod.log and /tmp/scriptmodule-rerun.log. /tmp is volatile; the commands above
    reproduce all of it. Compare failure **sets**, not counts: `comm -3 <(sort a) <(sort b)` empty is the proof.
* Extract failures with `grep -oE '^--- FAIL: [A-Za-z0-9_]+' … | awk '{print $3}'`. A `[A-Za-z]*`-only pattern silently misses names with
  an underscore before the discriminator (it lost all 15 upgrade tests on the first attempt) and cannot match digits either.
* Run the framework package as `go test . ./internal/... ./octopusdeploy_framework/...` and the legacy package separately, so a panic in
  one cannot truncate the other. Note `go test` prints no per-package line for `schemas`/`util` until the heavy package finishes, which
  makes a long run look stalled — it is not.
* Instance hygiene after a full-suite run, measured again: Platform Hub version control is left at
  `https://github.com/acme/hello-world.git` and must be `PUT` back to `http://127.0.0.1:18080/hub` (anonymous, `BasePath: .octopus`,
  `DefaultBranch: main`, `ProtectedDefaultBranch: false`, empty patterns) and read back. The rate-limiting policies were untouched
  (8000/200 unauthenticated, 5000/100 authenticated disabled, 120/200 agent) — snapshot them anyway. The `octopusmssql` container here has
  **no `sqlcmd`** at `/opt/mssql-tools18/bin/`, so use the API rather than the SQL route for these checks.
* Leftover spaces that are not from a full-suite run and were left alone: `Spaces-2071 gh341 scratch`, `Spaces-4800 ltw-probe-534147`,
  and the `CHAOS *` spaces. Several `gh*-` script modules (`LibraryVariableSets-490/491`) also predate this session.

### terraform-plugin-log v0.9.0 → v0.11.0, 2026-12-31

* **The update is one line of go.mod and two of go.sum, and it needs no group.** `go get …@latest` + `go mod tidy` moved nothing else,
  and the tree compiles with the four `plugin-protocol` modules still at their old versions — the group is about *those* four requiring
  each other, and says nothing about this module. The provider's whole surface on the library is `tflog.Info/Debug/Warn/Error`
  (79 files); `tflog/log.go` is untouched between the two tags, and no `_test.go` file imports `tflog`, `tfsdklog` or `tflogtest`, so
  neither an API change nor a log-output assertion can reach the tests. Both releases are additive (new provider/subsystem logging,
  log-level guards, a stdlib logging sink) plus one deprecation of `tfsdklog.RegisterTestSink`, which the provider does not use.
  Read the release notes through `GET https://api.github.com/repos/hashicorp/terraform-plugin-log/compare/v0.9.0...v0.11.0` and the
  `contents/go.mod?ref=<tag>` endpoint (`raw.githubusercontent.com` is blocked); the `go` directive moved 1.19 → 1.25.0 and the
  provider's `go 1.26.0` already covers it.
* **`export VAR=… && ( … ) &` backgrounds the export as well, and the acceptance tests then fail en masse.** Measured: a framework run
  launched that way produced 167 failures in 10 minutes, all of them `framework_provider_test.go:70: OCTOPUS_URL must be set for
  acceptance tests` or `octoClient is nil; … TF_ACC_LOCAL set`, because bash applies `&` to the whole AND-list. Put the variables on the
  `go test` command itself — `env GOFLAGS=… TF_ACC=1 … go test ./octopusdeploy_framework/ …` — and check the first minutes of the log
  for `OCTOPUS_URL must be set` before letting a long run finish. The bogus run created no resources (every test stopped at the guard).
* **`/tmp` loses files mid-session on this box.** The HEAD copy and every log written before ~17:56 were gone by 19:05, while files
  written after that and an unrelated old directory (`/tmp/depu-gooctod-head`) survived. Keep the HEAD copy, the failure lists and the
  run logs under `~/scratch/…` for anything that has to outlive a 45-minute run.
* **Running only the failing tests at HEAD is the cheap evidence.** `go test ./octopusdeploy_framework/ -run '^(?:A|B|…)$'` over the 20
  known-failing names took **36 s** at the HEAD copy instead of the 2741 s the full package needs, and the legacy 6 took 1.1 s. Compare
  the failure *sets* with `diff` and, stronger, the first failure line of each test — both matched exactly here. Build the regex from
  the extracted names with a short `python3` script rather than by hand.
* **The 26-failure baseline held again, and the legacy package still does not truncate.** framework 20 (19
  `*UpgradeFromSDK_ToPluginFramework` — `terraform init` cannot install the published provider because the proxy filters
  `release-assets.githubusercontent.com` — plus `TestAccPlatformHubGitHubConnectionAdversarial`, external `githubapp.octopus.com`
  answers Unauthorized) and legacy 6 (`TestAccOctopusDeployChannelWithOneRule{,WithUpdate}`, `…WithTwoRules`,
  `TestAccOctopusDeployDynamicWorkerPoolBasic`, `TestAccListeningTentacleDeploymentTarget`, `TestAccTeamUserRole`).
  `TestAccAWSOIDCAccountBasic` passes at this HEAD, so no `-run` exclusion was needed.
* **Disk: `go clean -cache` before the framework run is enough.** 6.5 GB free at the start, and free space never dropped below 5.7 GB
  through the 2741 s run (`df` logged every 2 min); no SQL `filegroup is full` and no `no space left on device`. Memory stayed at
  ~3 GB available, so the two packages must still be run sequentially.
* Instance hygiene measured after this run: Platform Hub version control was left at `https://github.com/acme/hello-world.git` and was
  `PUT` back to `http://127.0.0.1:18080/hub` (anonymous, `BasePath: .octopus`, `DefaultBranch: main`,
  `ProtectedDefaultBranch: false`, empty patterns) and read back identical; the rate-limiting policies are unchanged
  (8000/200 unauthenticated enabled+audit, 5000/100 authenticated disabled, 120/200 agent); `GET /api/spaces?take=500` lists the same
  17 spaces as before the run, i.e. no new debris. `GET /api/platformhub/versioncontrol` (not `/versioncontrols`) is the path to read
  and write; `http://127.0.0.1:18080/hub` itself answers 404 while the service is up, so probe a known template path instead.
