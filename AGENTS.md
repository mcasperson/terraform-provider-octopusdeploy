# Agents.md

This file provides guidance to agents when working with code in this repository.

## Build and Development Commands

```bash
# Build and install to local Terraform plugins folder
make

# Build only (without install)
make build

# Generate documentation
make docs
# In a checkout whose directory is not literally terraform-provider-octopusdeploy,
# the directory name becomes the provider name, the schema lookup misses, and the
# run deletes docs/ before it fails. Generate with an explicit name instead:
GOFLAGS=-buildvcs=false go run github.com/hashicorp/terraform-plugin-docs/cmd/tfplugindocs generate --provider-name octopusdeploy

# Run unit tests
go test -i $(go list ./... | grep -v 'vendor') || exit 1

# Run acceptance tests (requires running Octopus Deploy instance)
TF_ACC=1 go test ./... -v -timeout 120m

# Run specific test(s) with BYO Octopus instance
TF_ACC_LOCAL=1 OCTOPUS_URL='http://localhost:<port>' OCTOPUS_APIKEY='<key>' \
  go test -run "^(?:TestAccOctopusDeployNuGetFeedBasic|TestAccResourceBuiltInTrigger)$" -timeout 0 ./...

# Run test with auto-created container
LICENSE=<base64-license> OCTOTESTIMAGEURL='docker.packages.octopushq.com/octopusdeploy/octopusdeploy' \
  go test -run "^(?:TestName)$" -timeout 0 ./... -createSharedContainer=true
```

## Architecture

This is a Terraform provider for Octopus Deploy that uses a **muxed provider architecture** combining:
- **Terraform Plugin Framework** (`octopusdeploy_framework/`) - New resources go here
- **Terraform Plugin SDK v2** (`octopusdeploy/`) - Legacy resources, no new additions allowed

The `main.go` combines both providers using `tf6muxserver`, allowing gradual migration from SDK to Framework.

### Key Directories

- `octopusdeploy_framework/` - Framework-based resources and data sources (preferred for new code)
  - `schemas/` - Reusable schema definitions
  - `util/` - Helper utilities
- `octopusdeploy/` - SDK-based resources (legacy, do not add new resources here)
- `internal/` - Shared utilities (errors, test helpers, deprecation)
- `docs/` - Auto-generated documentation (run `make docs`)
- `examples/` - Terraform example configurations
- `templates/` - Documentation templates for tfplugindocs
  - `guides/resource-comparison.md.tmpl` - Resource / data source coverage comparison, rendered to
    `docs/guides/resource-comparison.md` and linked from `index.md.tmpl`

### Creating New Resources

New resources MUST use Terraform Plugin Framework in `octopusdeploy_framework/`. A GitHub action blocks SDK additions.

Resource pattern:
1. Create resource file: `resource_<name>.go`
2. Create schema in `schemas/<name>.go`
3. Add to `framework_provider.go` Resources() list
4. Create acceptance test: `resource_<name>_test.go`

Use nested attributes instead of blocks (blocks are only for SDK migration compatibility).

### Types of resources

Resources that are eligible for inclusion include everything except:

* Resources that create tasks, such as creating releases or deployments, script console tasks, health checks, runbook runs etc.
* Resources that store their configuration in Git, such as the deployment processes for projects with config-as-code enabled
* Platform hub resources that indicate how git based resources are published in spaces, such as:
  * Process template sharing -  /api/platformhub/{gitRef}/processtemplates/{slug}/share
  * Project template sharing - /api/platformhub/{gitRef}/projecttemplates/{slug}/share
  * Compliance policy version activation - /api/platformhub/policies/{slug}/versions/{version}/modify-status
* Invitations to join an Octopus instance

Server or space wide settings are eligible for inclusion, such as SMTP settings, known ssh hosts, audit stream configuration, etc.

### Server Compatibility

Enforce version/feature requirements in resource's Configure method:
```go
f.Config.EnsureResourceCompatibilityByVersion(resourceName, "2025.1")
f.Config.EnsureResourceCompatibilityByFeature(resourceName, "FeatureToggleName")
```

## Conventions

- Use [conventional commits](https://www.conventionalcommits.org/) for commit messages
- Squash and merge PRs for clean git history
- Provider configured via `OCTOPUS_URL`, `OCTOPUS_APIKEY`/`OCTOPUS_API_KEY`, or `OCTOPUS_ACCESS_TOKEN` env vars
- Local debug provider source: `octopus.com/com/octopusdeploy`
- Registry provider source: `OctopusDeploy/octopusdeploy`

## Debugging

1. Use GoLand run configuration "Run provider" or `dlv debug . -- --debug`
2. Export the `TF_REATTACH_PROVIDERS` env var from provider output
3. Run terraform commands in the same terminal session

## Contributing knowledge

As agents work on the provider, they should document any information that will be useful to future maintainers in this file under the "Detailed knowledge" section.

## Documentation

Every resource and data source must have an example usage snippet. Every snippet must include these blocks at the top, which ensure the snippet is as self contained as possible and can be copied into a Terraform configuration with minimal modification:

```
terraform {
  required_providers {
    octopusdeploy = {
	  source  = "mcasperson/octopusdeploy"
	  version = "~> 2.0"
    }
  }
} 

provider "octopusdeploy" {
  address = "https://instance.octopus.app"
  api_key = "API-APIKEYGOESHERE"
  space_id = "Spaces-1"
}
```

Each snippet must include any dependencies (e.g. if a resource requires a project, the snippet must include a project resource).

Every snippet must be validated against a running Octopus Deploy instance to ensure it is correct and works as expected.

## Building comparison document

Update `templates/guides/resource-comparison.md.tmpl` to reflect the resources that are available in the upstream and downstream providers.

`make docs` renders it to `docs/guides/resource-comparison.md`. Because it lives in `guides/`, the
Terraform Registry publishes it alongside the other guides (frontmatter `subcategory: "Guides"`).
It is a Go template, so any literal `{{` in it must be escaped.

It used to live in `templates/comparison/`, rendered to `docs/Comparison/`, a folder the registry does
not publish. tfplugindocs only cleans the folders it manages (`resources/`, `data-sources/`,
`guides/`, ...) and `index.md` before regenerating, so if a template is ever moved out of a managed
folder, delete the old rendered page by hand or it stays behind as a stale copy.

Do not name it `templates/resources.md.tmpl`: tfplugindocs reserves that name as the fallback
template for every resource without its own `templates/resources/<name>.md.tmpl`. That mistake
once replaced 72 resource pages with copies of the comparison. `templates/data-sources.md.tmpl`
is reserved the same way for data sources.

# Testing against Octopus

You must test any changes against a running Octopus Deploy instance by:

* Create resources via Terraform and verify they are created in Octopus Deploy via the API
* Modify resources via Terraform and verify they are modified in Octopus Deploy via the API
* Delete resources via Terraform and verify they are deleted in Octopus Deploy via the API
* Create sample resources via the Octopus API and import them into Terraform and verify they are imported correctly
* Create sample resources via the Octopus API and verify the data sources return the correct data

Create an Octopus instance with the following Docker Compose configuration:

```yaml
services:
  octopus:
    platform: linux/amd64
    extra_hosts:
      - "host.docker.internal:host-gateway"
    privileged: true
    ports:
      - "8080:8080"
      - "8443:8443"
      - "10943:10943"
    environment:
      ADMIN_API_KEY: API-AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA
      ADMIN_USERNAME: admin
      ADMIN_EMAIL: email@example.org
      ADMIN_PASSWORD: Password01!
      ACCEPT_EULA: Y
      DB_CONNECTION_STRING: Server=mssql,1433;Database=Octopus;User Id=SA;Password=Password01!;ConnectRetryCount=6
      CONNSTRING: Server=mssql,1433;Database=Octopus;User Id=SA;Password=Password01!;ConnectRetryCount=6
      MASTER_KEY: 6EdU6IWsCtMEwk0kPKflQQ==
      OCTOPUS_SERVER_BASE64_LICENSE: ${OCTOPUS_SERVER_BASE64_LICENSE}
    image: octopusdeploy/octopusdeploy
    pull_policy: always
    restart: always  
    depends_on:
      - mssql
    networks:
      - octopus
  mssql:
    platform: linux/amd64
    ports:
      - "1433:1433"
    pull_policy: always
    restart: always
    environment:
      ACCEPT_EULA: Y
      MSSQL_SA_PASSWORD: Password01!
      MSSQL_PID: Express
    image: mcr.microsoft.com/mssql/server:2022-latest
    networks:
      - octopus
networks:
  octopus:
    name: octopus
```

The API is described at http://localhost:8080/llms.txt.

# Detailed knowledge

## List-attribute ordering audit

Audit of every collection attribute the Plugin Framework half of this provider declares as an ordered
list, looking for the defect that made `octopusdeploy_argocd_gateway.environment_ids` fail:

```
Error: Provider produced inconsistent result after apply
  .environment_ids[0]: was cty.StringVal("Environments-9"),
                       but now cty.StringVal("Environments-8")
  .environment_ids[1]: was cty.StringVal("Environments-8"),
                       but now cty.StringVal("Environments-9")
```

### 1. The defect

Octopus persists some list-shaped collections in **relational tables or `HashSet` domain types**, which
carry no ordering guarantee. The provider writes the configuration order into those collections and
copies whatever order comes back straight into state. Terraform compares `list` elements by position,
so the same identities land in different slots and core rejects the apply.

Two fixes that look plausible and do **not** work, both measured while fixing the gateway:

| attempted fix | Terraform core response |
|---|---|
| flatten state in the order Octopus answers | no apply error, but the configuration still holds the author's order, so every later plan shows a permanent diff |
| sort the list in a `ModifyPlan` | `Error: Provider produced invalid plan … planned value ["Environments-918","Environments-919"] does not match config value ["Environments-919","Environments-918"]` — a provider may not plan a value that differs from a *known* config value |

So the only sound model for a collection whose backend order is unspecified is a **set**
(`types.Set` + `util.ResourceSet`, or `SetAttribute`/`SetNestedAttribute`).

### 2. How this audit was produced

1. **Enumerated** the collection attributes of every Framework resource schema:

   ```bash
   cd octopusdeploy_framework/schemas
   python3 - <<'PY'
   import os, re
   for fn in sorted(os.listdir('.')):
       if not fn.endswith('.go'): continue
       lists, sets = set(), set()
       for p in re.split(r'(?m)^func ', open(fn).read()):
           if 'resourceSchema.' not in p: continue
           for pat, bag in ((r'"([a-z0-9_]+)":\s*(?:resourceSchema\.)?ListAttribute', lists),
                            (r'"([a-z0-9_]+)":\s*(?:resourceSchema\.)?ListNested(?:Attribute|Block)', lists),
                            (r'"([a-z0-9_]+)":\s*util\.ResourceList\(', lists),
                            (r'"([a-z0-9_]+)":\s*resourceSchema\.Set(?:Attribute|NestedAttribute|NestedBlock)', sets),
                            (r'"([a-z0-9_]+)":\s*util\.ResourceSet\(', sets)):
               bag.update(re.findall(pat, p))
       if lists or sets:
           print(f'{fn[:-3]:32s} list={", ".join(sorted(lists)) or "-"}')
           if sets: print(f'{"":32s} set ={", ".join(sorted(sets))}')
   PY
   ```

   Result: **30 schemas carry list / list-nested attributes; 17 schemas carry set attributes (38 of
   them).** The full list inventory is the table in section 3.

2. **Classified** each attribute by how Octopus actually stores that collection, read from the entity
   configuration in the server source (`~/Code/OctopusDeploy/source/Octopus.Core/Model/**/*EntityTypeConfiguration.cs`):
   a `HasNewtonsoftJsonConversion()` document round-trips array order; `OwnsMany` / `HasMany` /
   `PrimitiveCollection` tables and `HashSet` domain collections do not.

3. **Measured** the round-trip: create fixtures, write each at-risk collection reversed (`[B, A]`),
   read it back — on the source-built server (`2027.1.1061`, `http://localhost:8081/api`) inside a
   throwaway space (`Spaces-244`), which was emptied and deleted afterwards. Script in
   [Appendix A](#appendix-a-order-probe-script), output in [Appendix B](#appendix-b-probe-output).

### 3. The inventory

| schema (resource) | list / list-nested attributes | verdict |
|---|---|---|
| `approval_rule` | `approving_team_ids`, `approving_user_ids`, `id_scopes`, `environment_ids`, `tag_scopes`, `project_tags`, `environment_tags` | **at risk** — relational |
| `tenant_projects` (`octopusdeploy_tenant_project`) | `environment_ids` | **at risk** — relational |
| `feature_flag` | `tags`, `tenant_ids`, `values`, plus the containers `environments`, `phases`, `rules`, `conditions`, `triggers` | **at risk** — relational |
| `amazon_web_services_account`, `azure_subscription_account`, `gcp_openid_connect_account`, `generic_oidc_account`, `username_password_account` | `environments`, `tenants`, `tenant_tags`, `*_subject_keys` | safe — JSON document |
| `certificate`, `platform_hub_certificate` | `subject_alternative_names`, `tenants`, `tenant_tags` | safe — JSON document |
| `insights_report` | `channel_ids`, `environment_ids`, `environment_groups`, `project_group_ids`, `project_ids`, `tenant_ids`, `tenant_tags` | safe — JSON document |
| `dashboard_configuration` | `included_environment_ids`, `included_environment_tags`, `included_project_group_ids`, `included_project_ids`, `included_project_tags`, `included_tenant_ids`, `included_tenant_tags` | safe — JSON document (measured) |
| `deployment_freeze`, `project_deployment_freeze`, `deployment_freeze_project` | `days_of_week`, `environment_ids` | safe — JSON document |
| `runbook_snapshot` | `library_variable_set_snapshot_ids`, `selected_packages` | safe — JSON document |
| `channel` | `rules`, `rule`, `action_package`, `git_reference_rules`, `git_resource_rules`, `git_dependency_actions`, `custom_field_definitions` | safe — JSON document; `rules` is also order-semantic |
| `tag_set` | `scopes` | safe — JSON document |
| `subscription` | `slack_channel_ids`, `slack_channel_names`, `teams_channels` (`email_teams`, `webhook_teams` are already sets) | safe — JSON document |
| `project` | `target_roles`, `auto_deploy_release_overrides`, `connectivity_policy`, `donor_package`, `git_*_persistence_settings`, `jira_service_management_extension_settings`, `servicenow_extension_settings`, `release_creation_package`, `release_creation_strategy`, `template`, `versioning_strategy` | safe — JSON document |
| `project_auto_create_release` | `release_creation_package` | safe — JSON document |
| `service_account_oidc_identity` | `claim_conditions`, `values` | safe — stored as `ToJson("ClaimConditions")` |
| `git_trigger`, `webhook_trigger`, `run_runbook_action` | `include_file_paths`, `exclude_file_paths`, `tenant_ids`, `target_environment_ids` | safe — JSON document |
| `build_information` | `commits`, `work_items` | safe — JSON document; order-semantic |
| `lifecycle` | `automatic_deployment_targets`, `optional_deployment_targets` | safe — JSON document |
| `script_modules` | `script` | safe — JSON document; order-semantic (script lines) |
| `rollout_group` | `feature_flags` | safe — computed only, no config value to disagree with |
| `process_steps_order`, `process_child_steps_order` | `steps`, `children` | safe — ordering is the purpose of the resource |

Already sets (not listed above): `argocd_gateway.environment_ids`/`.tenant_ids` (converted in this
session), `process_step`/`process_child_step` and their templated variants (`environments`,
`excluded_environments`, `channels`, `tenant_tags`), `project.included_library_variable_sets`/
`.project_tags`/`.protected_branches`, `channel.tenant_tags`, `environment.environment_tags`,
`space.space_managers_teams`/`_members`, `tenant.tenant_tags`, `team.users`/`.user_role`,
`user.identity`/`.claim`, `subscription.email_teams`/`.webhook_teams`,
`listening_tentacle_worker`/`ssh_connection_worker.worker_pool_ids`, the `platform_hub_*` OIDC
accounts' `*_subject_keys`.

### 4. Same defect class as the gateway

The gateway's own mapping is the reference point:
`Octopus.Core/Model/Kubernetes/ArgoCD/ArgoCDGatewayEntityTypeConfiguration.cs:23,29` —
`builder.OwnsMany<ArgoCDGatewayEnvironment>` / `<ArgoCDGatewayTenant>`, keyed by
`(ArgoCDGatewayId, DeploymentEnvironmentId)`. The three resources below are shaped exactly the same.

| Terraform attribute | provider side | Octopus storage (evidence) | probe on `2027.1.1061` |
|---|---|---|---|
| `octopusdeploy_approval_rule.approving_team_ids` | `ListAttribute` (`schemas/approval_rule.go:120`), model field `types.List` (`:75`), sent as `ApprovingTeamIds []string` (`resource_approval_rule.go:185,204`) | `builder.OwnsMany(x => x.ApprovalGroups…)` — `ApprovalRule/ApprovalRuleEntityTypeConfiguration.cs:24` | `[B,A]` echoed |
| `octopusdeploy_approval_rule.approving_user_ids` | `ListAttribute` (`schemas/approval_rule.go:126`) | same owned collection | not probed |
| `octopusdeploy_approval_rule.id_scopes` | `ListNestedAttribute` | `builder.OwnsMany(x => x.IdScopes…)` — `:17` | single element |
| `octopusdeploy_approval_rule.id_scopes[*].environment_ids` | `types.List` (`schemas/approval_rule.go:71`) | `builder.HasMany(x => x.Scopes)…` — `:22` | `[B,A]` echoed |
| `octopusdeploy_approval_rule.tag_scopes` | `ListNestedAttribute` | `builder.OwnsMany(x => x.TagScopes…)` — `:12` | not probed (needs tag fixtures) |
| `octopusdeploy_approval_rule.tag_scopes[*].project_tags` / `.environment_tags` | `types.List` (`schemas/approval_rule.go:67-68`) | same owned collection | not probed |
| `octopusdeploy_tenant_project.environment_ids` | `types.List`, written with `util.ExpandStringList`, read with `util.FlattenStringList` (`resource_tenant_project.go:65,75,101,129`) | `builder.OwnsMany<TenantProjectEnvironments>` + `b.PrimitiveCollection(p => p.DeploymentEnvironmentIds)` — `Tenants/TenantEntityTypeConfiguration.cs:23-27` | `[B,A]` echoed on 3 reads and after 2 further writes |
| `octopusdeploy_feature_flag.tags` | `types.List` (`schemas/feature_flag.go:319`) | `builder.OwnsMany<FeatureToggleTag>` → table `FeatureToggleTag` — `FeatureToggles/FeatureToggleEntityTypeConfiguration.cs:97-100` | not probed |
| `octopusdeploy_feature_flag.…conditions[*].tenant_ids` | `ListAttribute` (`schemas/feature_flag.go:489`; model field `types.List` at `:88`, sent with `util.ExpandStringList` in `resource_feature_flag.go:700`) | `ts.OwnsMany<FeatureToggleTenant>` → table `FeatureToggleTenant` — `:41-44` | `[T2,T1]` echoed after create and after update |
| `octopusdeploy_feature_flag.…conditions[*].values` | `types.List` (`schemas/feature_flag.go:91`, sent at `resource_feature_flag.go:702`) | `ts.OwnsMany<FeatureToggleSegment>` — `:90` | not probed |

There is no `ORDER BY` on any of these in the read path; the only ordering applied is
`OrderBy(ap => ap.Name)` over approval *rules* themselves (`ListApprovalRulesRequestHandler.cs:35`),
never over their members or scopes.

`octopusdeploy_feature_flag` needs a decision rather than a mechanical conversion: the whole aggregate
is relational (`FeatureToggle` has no JSON column), yet **phase order is semantically meaningful** —
phases run in sequence, and the provider already carries stable phase IDs through state
(`assignFeatureFlagPhaseIDs`, `resource_feature_flag.go:546`). So:

* convert `tags`, `conditions[*].tenant_ids`, `conditions[*].tags`, `conditions[*].values` to sets;
* keep `phases` as a list but confirm the read path sorts them (the container and its `rules` /
  `conditions` / `triggers` come out of relational tables — if the API does not order them, the
  provider must sort by a stable key such as the phase ID it already tracks);
* `environments` is keyed `(FeatureToggleId, DeploymentEnvironmentId)`, so its order is not guaranteed
  either; it is also the key the phase-ID matcher uses, so converting it to a set is the clean fix.

#### What the probes do and do not prove

The controls in Appendix B (dashboard configuration, accounts — both JSON documents) come back exactly
as written, so the probe can see an order. The at-risk collections also came back as written **on this
build, in this session**. The gateway collection behaved the same way in an equivalent probe and still
reordered inside the acceptance test — the answer depends on whether the read is served from the
request's change-tracker or reloaded from the tables. That is precisely the non-determinism a `list`
cannot survive, so section 4 is classified from the storage shape, not from a passing probe.

### 5. Recommended remediation

Apply the pattern already used for the gateway (`octopusdeploy_framework/schemas/argocd_gateway.go`,
`octopusdeploy_framework/resource_argocd_gateway.go`):

```go
"environment_ids": util.ResourceSet(types.StringType).
    Description("… Octopus keeps these in a set and answers them in an order of its own, so the " +
                "order they are written in here is not significant.").
    Optional().Computed().
    PlanModifiers(setplanmodifier.UseStateForUnknown()).
    Build(),
```

with set-shaped model fields (`types.Set`) and local expand/flatten helpers — `util.ExpandStringSet`
returns `nil` for an empty set and `util.FlattenStringSet` returns a null set, so neither can answer an
empty scope as null:

```go
func expandArgoCDGatewayStringSet(set types.Set) []string {
	if set.IsNull() || set.IsUnknown() {
		return []string{}
	}
	if values := util.ExpandStringSet(set); values != nil {
		return values
	}
	return []string{}
}

func flattenArgoCDGatewayStringSet(values []string) types.Set {
	elements := make([]attr.Value, 0, len(values))
	for _, value := range values {
		elements = append(elements, types.StringValue(value))
	}
	return types.SetValueMust(types.StringType, elements)
}
```

`UseStateForUnknown` is needed on any attribute an author may omit: the modify endpoints replace the
collection wholesale, so an unknown plan value would otherwise be answered as an empty set — and
`RequiresReplace` on an optional collection is unsafe for the same reason (unknown is a change, which
would replace the resource on every apply).

Test pattern that locks the behaviour in (`resource_argocd_gateway_test.go`,
`TestAccArgoCDGatewayEnvironmentOrderIsNotSignificant`) — three steps:

1. create the resource with the scope written in **reverse** order;
2. change an unrelated property, assert `plancheck.ExpectResourceAction(… ResourceActionUpdate)`;
3. re-apply unchanged, assert `ResourceActionNoOp`;

with order-insensitive assertions:

```go
resource.TestCheckTypeSetElemAttrPair(gatewayPrefix, "environment_ids.*",
    "octopusdeploy_environment."+resourceID+"_first", "id")
```

List → set is a type change: configurations writing `[a, b]` keep working, but downstream references
such as `x.environment_ids[0]` break, because set elements are addressed by value. All three resources
are Framework-only (no counterpart in `octopusdeploy/`), so each change stays in one schema file, one
resource file, one docs page.

### 6. Verification status

**Converted since the audit was written:** `octopusdeploy_argocd_gateway` (the original fix),
`octopusdeploy_tenant_project.environment_ids`, `octopusdeploy_approval_rule` (`approving_team_ids`,
`approving_user_ids`, `id_scopes` with its `environment_ids`, `tag_scopes` with `project_tags` and
`environment_tags`) and `octopusdeploy_feature_flag` (`tags`, and the conditions' `tenant_ids`, `tags`,
`values`). The containers of a feature flag - `environments`, `phases`, `rules`, `conditions`,
`triggers` - stay lists on purpose: phase order decides the order the rollout runs in, and the provider
already carries the phase identifiers through state (`assignFeatureFlagPhaseIDs`).

Data sources were left as lists. They have no configuration to disagree with and their output is read
positionally, so the nested object types are split per shape: `ApprovalRuleObjectType` keeps
`ListType`, `ApprovalRuleResourceObjectType`-style helpers carry the `SetType` versions, and the feature
flag flatten chain takes a `featureFlagObjectTypes` describing which shape it is filling.

* Verified by acceptance tests against the source-built server on `http://localhost:8081`:

  ```bash
  TF_ACC_LOCAL=1 \
  OCTOPUS_URL=http://localhost:8081 \
  OCTOPUS_APIKEY=API-… \
  go test -buildvcs=false ./octopusdeploy_framework/ -run 'TestAccApprovalRule|TestAccFeatureFlag' -v
  ```

  `TestMain` (`testing_container_test.go`) sets `TF_ACC` itself and only builds `octoClient` when
  `TF_ACC_LOCAL` is set, so an instance on another port is usable - `OCTOPUS_URL` must be the bare
  host, without the `/api` suffix.
* New ordering regressions, all green: `TestAccTenantProjectEnvironmentOrderIsNotSignificant`,
  `TestAccApprovalRuleScopeOrderIsNotSignificant`,
  `TestAccFeatureFlagConditionMembersAreNotOrdered`, alongside the existing
  `TestAccArgoCDGatewayEnvironmentOrderIsNotSignificant`. Each writes the same members in the opposite
  order and asserts `ResourceActionNoop`, then removes one member and asserts `ResourceActionUpdate`,
  then re-applies unchanged and asserts `ResourceActionNoop`.
* Rest of the suites for the touched resources are green: 10 approval-rule tests (including both data
  sources and import), 15 feature-flag tests plus both feature-flag data sources, the tenant-project
  and gateway suites.
* Not green here, and unrelated to the conversion:
  `TestTenantProjectResource_UpgradeFromSDK_ToPluginFramework` cannot download the published
  `0.22.0` provider (`registry.terraform.io` is unreachable from this machine),
  `TestAccTenantProjectVariableWithScope` fails with `Scope block is not supported` on this server.
  `TestAccArgoCDGatewayRegisteredInTwoSpacesKeepsOneToken` was failing here as well and is green now;
  section 7 covers what was wrong with it.
* Measured through the API (Appendix B): approval-rule team ids and scope environment ids, tenant
  project environments, feature-flag condition tenant ids, dashboard configuration `included_*`,
  account `EnvironmentIds`/`TenantIds`.
* Classified from the EF mapping only: `subscription.slack_channel_*`.
* Probe data fully removed: fixtures deleted individually, then `Spaces-244` emptied and deleted -
  `GET /api/spaces/Spaces-244` now returns 404.

### 7. The gateway registered in two spaces

`TestAccArgoCDGatewayRegisteredInTwoSpacesKeepsOneToken` registers one gateway installation in two
spaces, the second with `preserve_authentication_token = true`, and asserts that the second
registration is answered without a token. It failed twice over, both times in Octopus rather than in
the provider, and both were reproduced through the API before anything was changed.

**The two registrations raced each other.** Terraform sees no edge between the two
`octopusdeploy_argocd_gateway` blocks and applies them concurrently. Octopus keeps one credential per
client ID in the system-level `GrpcClient` table (`GrpcClient.cs`), shared by every space, and
`RegisterArgoCDGatewayCommandHandler.CreateOrUpdateGrpcClient` reads it before deciding whether to
mint a token. Two registrations that overlap both read nothing and both insert, so the loser hits the
`GrpcClient_ClientId` unique constraint, whose message is `"An error occurred when generating an
authentication token."` - the text the test was failing on. Measured on the local server:

```
=== concurrent, same client id, two spaces
A: OK token=True id=ArgoCDGateways-191
B: ERR There was a problem with your request. ['An error occurred when generating an authentication token.']
=== sequential, same client id, two spaces
A: OK token=True id=ArgoCDGateways-192
B: OK token=False id=ArgoCDGateways-193
```

The test now states the ordering it actually depends on, with
`depends_on = [octopusdeploy_argocd_gateway.<id>_first]` on the `_second` gateway.

**The space could not be deleted afterwards.** Registering a gateway queues an
`ArgoCDGatewayHealthCheck` server task for its space (`QueueAnInitialHealthCheckTask`), and that check
runs against a gateway that never connects; after the gateway is destroyed the task stays `Executing`
for minutes - 6 minutes and counting in one observation. `SpaceDeleter` refuses a space holding a task
in `ServerTaskStates.Running`, which is `{ Executing, Cancelling }`, so the destroy failed with
`Cannot delete a space which contains running tasks`. A queued task is not a running one, so the test
space is now created with `is_task_queue_stopped = true` and its health check stays `Queued`:

```
space=Spaces-262 env=Environments-1233
tasks:
  ServerTasks-2944 ArgoCDGatewayHealthCheck Queued
delete env: 200
delete space:            <- empty body, i.e. deleted
```

Neither hazard is fixed in the provider, and neither should be papered over there: a provider that
retried a registration on that error string, or cancelled server tasks it did not queue, would be
hiding two Octopus defects. They are worth reporting upstream - the registration should take a
lock or an upsert on `GrpcClient_ClientId`, and deleting a gateway should cancel the health check it
queued. A stuck task can be released with `POST /api/{spaceId}/tasks/{taskId}/cancel`, which is how
`Spaces-261`, left behind by the failing run, was removed.

### 8. Feature flag publish attempts blocking project deletion

Feature-flag acceptance tests failed intermittently in destroy:

```
Error: Error deleting project
Octopus API error: An error occurred while saving the entity changes. See the inner exception for details.
The DELETE statement conflicted with the REFERENCE constraint "FK_FeatureFlagPublishAttempt_ProjectId".
The conflict occurred in database "OctopusDeploy", table "dbo.FeatureFlagPublishAttempt", column 'ProjectId'.
```

**Cause.** Octopus records each feature-flag manifest publish in the relational table
`FeatureFlagPublishAttempt`, which has a foreign key to `Project`. The writer is asynchronous:
`UploadFeatureManifestToOctoToggle` is an `IEventuallyHandleEvent<FeatureToggleManifestStaleEvent>`
handler, and `FeatureFlagPublishAttemptRecorder` writes the row in its own system-scoped unit of work so
a failed publish still records it. Any feature-flag create, update or delete raises the event, so
destroying a flag queues a publish whose row can commit while Terraform's project delete is already
running - after the delete has collected the rows it must cascade. The delete then aborts on the key.

The server log on the local instance shows both sides of the same race:

```
$ grep -c 'DELETE statement conflicted with the REFERENCE constraint "FK_FeatureFlagPublishAttempt_ProjectId"' octopus-run.log
21
$ grep -c 'Failed to record a feature flag manifest publish attempt' octopus-run.log
6      # and those inserts failed on the same key, because the project was already gone
```

The cascade itself is sound. `OctopusModelDeletionRules` registers
`FeatureFlagPublishAttemptToProject`, and it removes attempts that exist before the delete starts - a
leftover project with two attempt rows deleted cleanly and took them with it:

```
before: attempts=2
DELETE /api/Spaces-1/projects/Projects-532 -> 200
after:  attempts=0   project row: 0
```

**Fix.** `deleteProjectWithPublishAttemptGrace` (`octopusdeploy_framework/resource_project.go`) retries
a project delete up to five times, one second apart, only when the response names that foreign key.
Retrying converges: by the next attempt the row is present, and the delete cascades it, or the recorder's
insert was itself rejected because the project is gone. Any other failure is returned after one attempt.
Three unit tests cover the message match, the retry, and the no-retry path.

Measured on the local server with the feature-flag and rollout-group suites run twice back to back:

```
ok  github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework  94.883s
FK delete conflicts on server: before=15 after=18 (delta 3)
```

The server threw that conflict three times during the run and no test failed - before the retry each of
those was an `Error deleting project`.

Worth reporting upstream: the recorder should not insert for a project mid-deletion, or the project
delete should hold something the recorder waits for. As things stand a stray publish attempt can also
leave the project undeleted and undeletable by the client that just tried.

### Appendix A: order probe script

Creates its own space (or takes one as an argument), writes each collection reversed, reads it back,
then deletes everything it created.

```bash
#!/bin/bash
set -u
K="API-AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"      # the fixed key from the octopus-setup skill
API=http://localhost:8081/api
H="X-Octopus-ApiKey: $K"
S=Spaces-244                                         # throwaway space
SFX=$(date +%s)

post() { curl -sS -X POST -H "$H" -H 'Content-Type: application/json' -d "$2" "$API/$1"; }
put()  { curl -sS -X PUT  -H "$H" -H 'Content-Type: application/json' -d "$2" "$API/$1"; }
get()  { curl -sS -H "$H" "$API/$1"; }
idof() { python3 -c "import json,sys; print(json.load(sys.stdin).get('Id',''))"; }

LIF0=$(get "$S/lifecycles"   | python3 -c "import json,sys;i=json.load(sys.stdin);print((i.get('Items') or i.get('Results'))[0]['Id'])")
PG=$(get "$S/projectgroups"  | python3 -c "import json,sys;i=json.load(sys.stdin);print((i.get('Items') or i.get('Results'))[0]['Id'])")
ENV_A=$(post "$S/environments" "{\"Name\":\"a$SFX-env-a\"}" | idof)
ENV_B=$(post "$S/environments" "{\"Name\":\"a$SFX-env-b\"}" | idof)
TEAM_A=$(post "$S/teams" "{\"Name\":\"a$SFX-team-a\",\"MemberUserIds\":[\"Users-1\"],\"ExternalSecurityGroups\":[]}" | idof)
TEAM_B=$(post "$S/teams" "{\"Name\":\"a$SFX-team-b\",\"MemberUserIds\":[\"Users-1\"],\"ExternalSecurityGroups\":[]}" | idof)
TEN_1=$(post "$S/tenants" "{\"Name\":\"a$SFX-tenant-1\"}" | idof)
TEN_2=$(post "$S/tenants" "{\"Name\":\"a$SFX-tenant-2\"}" | idof)
PROJ=$(post "$S/projects" "{\"Name\":\"a$SFX-project\",\"LifecycleId\":\"$LIF0\",\"ProjectGroupId\":\"$PG\"}" | idof)

# approval rule: teams and scope environments written reversed
RULE=$(post "$S/approvalrules" "{\"Name\":\"a$SFX-rule\",\"ScopingStrategy\":\"Id\",\"IdScopes\":[{\"ProjectId\":\"$PROJ\",\"EnvironmentIds\":[\"$ENV_B\",\"$ENV_A\"]}],\"ApprovingTeamIds\":[\"$TEAM_B\",\"$TEAM_A\"],\"MinimumApproversRequired\":1}" | idof)
get "$S/approvalrules/$RULE" | python3 -c "
import json,sys; d=json.load(sys.stdin); ta,tb,ea,eb='$TEAM_A','$TEAM_B','$ENV_A','$ENV_B'
m=lambda v,x,y:[('A' if i==x else ('B' if i==y else i)) for i in v or []]
print('approving_team_ids sent [B,A] got', m(d.get('ApprovingTeamIds'), ta, tb))
print('id_scopes envs     sent [B,A] got', [m(s.get('EnvironmentIds'), ea, eb) for s in d.get('IdScopes') or []])"

# tenant project environments (needs a tenanted project)
put "$S/projects/$PROJ" '{"TenantedDeploymentMode":"TenantSubscribed"}' > /dev/null
put "$S/tenants/$TEN_1" "{\"Id\":\"$TEN_1\",\"Name\":\"a$SFX-tenant-1\",\"ProjectEnvironments\":{\"$PROJ\":[\"$ENV_B\",\"$ENV_A\"]}}" > /dev/null
for n in 1 2; do get "$S/tenants/$TEN_1" | python3 -c "
import json,sys; d=json.load(sys.stdin); a,b,p='$ENV_A','$ENV_B','$PROJ'
print('tenant_project envs sent [B,A] read $n got', [('A' if x==a else ('B' if x==b else x)) for x in (d.get('ProjectEnvironments') or {}).get(p,[])])"; done

# feature flag condition tenant ids
FF=$(post "$S/projects/$PROJ/feature-flags/v2" "{\"Name\":\"a$SFX-flag\",\"Environments\":[{\"DeploymentEnvironmentId\":\"$ENV_B\",\"IsEnabled\":true,\"Phases\":[{\"Name\":\"p1\",\"IsEnabled\":true,\"Rules\":[{\"Name\":\"r1\",\"Conditions\":[{\"Type\":\"tenant-is-one-of\",\"TenantIds\":[\"$TEN_2\",\"$TEN_1\"]}]}],\"Triggers\":[]}]}]}" | idof)
get "$S/projects/$PROJ/feature-flags/$FF/v2" | python3 -c "
import json,sys; t1,t2='$TEN_1','$TEN_2'; hits=[]
def w(x):
    if isinstance(x,dict):
        for k,v in x.items():
            if k=='TenantIds' and v: hits.append([('T1' if y==t1 else ('T2' if y==t2 else y)) for y in v])
            w(v)
    elif isinstance(x,list):
        [w(v) for v in x]
w(json.load(sys.stdin)); print('feature_flag condition tenant_ids sent [T2,T1] got', hits)"

# controls: JSON-document entities
get "$S/dashboardconfiguration" > /tmp/dc0.json
python3 -c "
import json; d=json.load(open('/tmp/dc0.json'))
d['IncludedEnvironmentIds']=['$ENV_B','$ENV_A']; d['IncludedTenantIds']=['$TEN_2','$TEN_1']
open('/tmp/dc.json','w').write(json.dumps(d))"
put "$S/dashboardconfiguration" "$(cat /tmp/dc.json)" > /dev/null
get "$S/dashboardconfiguration" | python3 -c "
import json,sys; print('dashboard IncludedEnvironmentIds got', json.load(sys.stdin).get('IncludedEnvironmentIds'))"

ACCT=$(post "$S/accounts" "{\"Name\":\"a$SFX-acct\",\"AccountType\":\"UsernamePassword\",\"Username\":\"audit\",\"Password\":{\"NewValue\":\"Password01!\"},\"EnvironmentIds\":[\"$ENV_B\",\"$ENV_A\"],\"TenantIds\":[\"$TEN_2\",\"$TEN_1\"]}" | idof)
get "$S/accounts/$ACCT" | python3 -c "
import json,sys; d=json.load(sys.stdin); a,b,t1,t2='$ENV_A','$ENV_B','$TEN_1','$TEN_2'
m=lambda v,x,y:[('A' if i==x else ('B' if i==y else i)) for i in v or []]
print('account envs got', m(d.get('EnvironmentIds'), a, b), 'tenants got', m(d.get('TenantIds'), t1, t2))"

# teardown: every fixture, then the space itself
for p in "$S/accounts/$ACCT" "$S/projects/$PROJ/feature-flags/$FF" "$S/approvalrules/$RULE" "$S/tenants/$TEN_1" "$S/tenants/$TEN_2" "$S/projects/$PROJ" "$S/teams/$TEAM_A" "$S/teams/$TEAM_B" "$S/environments/$ENV_A" "$S/environments/$ENV_B"; do
  curl -sS -X DELETE -H "$H" "$API/$p" -o /dev/null
done
curl -sS -H "$H" "$API/spaces/$S" | python3 -c "
import json,sys; d=json.load(sys.stdin); d['TaskQueueStopped']=True; d.pop('Links',None); d.pop('Id',None)
print(json.dumps(d))" > /tmp/space.json
curl -sS -X PUT -H "$H" -H 'Content-Type: application/json' -d @/tmp/space.json "$API/spaces/$S" -o /dev/null
curl -sS -X DELETE -H "$H" "$API/spaces/$S" -o /dev/null -w 'delete space -> %{http_code}\n'
```

### Appendix B: probe output

Octopus `2027.1.1061` (source build, `http://localhost:8081/api`), space `Spaces-244`:

```
fixtures: env Environments-1014/1015  team Teams-175/176  tenant Tenants-276/277  project Projects-473

approval_rule.approving_team_ids   sent [B,A] got ['B', 'A']
approval_rule.id_scopes envs       sent [B,A] got [['B', 'A']]

tenant_project.environment_ids     sent [B,A]
  read 1 got ['B', 'A']
  read 2 got ['B', 'A']
  after two further writes got ['B', 'A']

feature_flag condition tenant_ids  sent [T2,T1]
  read after create  got [['T2', 'T1']]
  read after update  got [['T2', 'T1']]

dashboard_configuration (JSON document, control)   wrote [B,A] / [T2,T1]
  IncludedEnvironmentIds got ['B', 'A']

accounts (JSON document, control)                  wrote [B,A] / [T2,T1]
  GET 1         envs ['B','A'] tenants ['B','A']
  GET 2         envs ['B','A'] tenants ['B','A']
  after PUT     envs ['B','A'] tenants ['B','A']
```

## Trigger family: one Octopus collection, six Terraform types

Notes from adding the six trigger data sources (`octopusdeploy_git_triggers`,
`octopusdeploy_webhook_triggers`, `octopusdeploy_project_deployment_target_triggers`,
`octopusdeploy_project_scheduled_triggers`, `octopusdeploy_built_in_triggers`,
`octopusdeploy_external_feed_create_release_triggers`).

**Five kinds, one collection.** Git, webhook, deployment-target, scheduled and
external-feed triggers are all `triggers.ProjectTrigger` documents in one server
collection, read from `GET /api/{space}/projects/{projectId}/triggers`. The Go type
is polymorphic and identical for all five (`Action`, `Filter`, `Name`,
`Description`, `IsDisabled`, `ProjectID`, `SpaceID`), so a data source for one kind
selects its rows by **filter type** (`GitFilter`, `WebhookFilter`, `MachineFilter`,
the four schedule filters, `FeedFilter`) - never by action type, which is shared.
`octopusdeploy_built_in_triggers` is the exception: a built-in trigger is not a
`ProjectTrigger` at all, it is a projection over `Project.ReleaseCreationStrategy`,
so its data-source element id is the project id.

**The server orders that collection by `Name`.** Acceptance assertions index list
elements positionally, so a fixture project whose triggers are named `first`,
`second`, `third`, `zzz` answers indices 0-3 in that order. Naming a fixture
trigger something that sorts differently from its assertion index is the usual cause
of `Attribute '…triggers.1.…' not found`.

**Webhook secrets are write-only.** `GET` answers the `Secret` as a `SensitiveValue`
whose `NewValue` is null, so the data source has no secret attribute, and
`TestAccDataSourceWebhookTriggers` asserts no attribute of the result contains the
fixture secret rather than asserting an absent attribute.

**A feed trigger's package list is two Terraform attributes.** Octopus stores one
`FeedTriggerFilter.Packages` list; an entry with an empty `PackageReference` is the
watched action's *primary* package. The flatten splits it into `primary_package` and
`package` the same way the resource accepts them, instead of making authors re-split.

**Fixtures must satisfy server validation, and the syntax differs by which provider
owns the resource.** Framework resources (`octopusdeploy_git_trigger`,
`octopusdeploy_webhook_trigger`, `octopusdeploy_built_in_trigger`) take HCL
*arguments* - `sources = [ { … } ]`, `run_runbook_action = { … }`; the legacy SDK
resources (`octopusdeploy_project_scheduled_trigger`,
`octopusdeploy_project_deployment_target_trigger`,
`octopusdeploy_external_feed_create_release_trigger`) take *blocks* and need an
explicit `space_id` or the refresh plan is never empty. Beyond that:

* git and feed triggers are rejected unless `deployment_action_slug` names a step in
  the project's deployment process, and that step needs a role
  (`properties = { "Octopus.Action.TargetRoles" = "web" }`);
* a `Octopus.Script` step built from a package must declare `primary_package` and must
  not declare a script syntax;
* `git_dependencies` entries must set `github_connection_id = ""`, otherwise apply
  ends with `git_dependencies["…"].github_connection_id: was null, but now
  cty.StringVal("")`.

**Two pre-existing panics in the legacy scheduled-trigger read were fixed on the way**
(`octopusdeploy/resource_project_scheduled_trigger.go`,
`octopusdeploy/schema_project_scheduled_trigger.go`): the read loop set the trigger id
through a schema that has no `id` attribute, and the flatten handed `Weekday`, `*int16`
and `*time.Time` values to `schema.Set` fields typed string / int. The existing
`octopusdeploy_project_scheduled_trigger` tests skip rather than hit them, so the
defect was invisible.

## Resource variants added from the server inventory

Seven types the server supports but the provider lacked, found by comparing the provider with the
server's write endpoints (`~/Code/OctopusDeploy/source/ApiDocs`, generated from Swagger, plus the
`[HttpPost/Put/Delete]` attributes on controllers, because Swagger omits some routes such as
`argocdgateways`). Each has a Framework resource and data source.

**Where the go-octopusdeploy client (v2.124.2) falls short, call the API directly** with
`newclient.Get/Post/Put/Delete` and local structs:

* it has no SSH key Git credential, no Platform Hub Azure Subscription or GCP OIDC account type;
* `feeds.BuiltInFeed` stores `DeleteUnreleasedPackagesAfterDays` as `int`, so it cannot send the
  null that means "keep forever";
* `platformhubversioncontrolsettings` drops `Reference` credentials when unmarshalling
  (`resource.go:88-89`) and has no protected-branch fields.

**Platform Hub version control replaces the whole configuration on every PUT.** The Library and
GitHub settings resources therefore always send `protected_default_branch` and
`protected_branch_name_patterns`. The older anonymous and username/password resources do not, so
each apply of those clears branch protection - a known defect, not yet fixed. Inline `SshKey`
credentials cannot be used here at all: the save path throws `InlineSshNotSupportedMessage` and the
read path throws as well (`GitPersistenceSettingsExtensionMethods.cs:15,116-117,136`), even though
the shared enum in the API docs lists `SshKey`.

**Platform Hub accounts are flat on the wire.** Swagger nests the type fields under `Details`, but
`AccountResourceConverter` / `AccountCommandConverter` (`JsonSerialization.cs:155,163-164`) lift them
to the top level in both directions. Create answers only `{Id}` and modify an empty body, so the
resources read back after writing. An Azure Subscription account created without a certificate gets
one generated by the server; on modify the provider sends `{HasValue: true}` so the stored
certificate is kept, and never sends the thumbprint (a thumbprint without a certificate overwrites
the stored one). Platform Hub offers every account type except Token and SSH key pair
(`frontend/.../platformHub/accounts/PlatformHubAccountsPage.tsx:42`).

**SSH key Git credentials** (`/git-credentials/v2`, space and Platform Hub): reads return only
`PrivateKeyFingerprint`, and the passphrase is used once to decrypt the key and never stored, so
both secrets are kept from configuration. Modify rejects a request without the private key, so every
update resends it; a blank username on modify is ignored, so removing the username replaces the
credential. With repository restrictions on, every URL must be `ssh://` or SCP-style and its host
must already be an `octopusdeploy_ssh_known_host`. The space get-by-id v2 response is wrapped in
`{GitCredential: ...}`; the Platform Hub one is not.

**Polling Tentacle workers**: the server stores `new Uri(uri.Trim())` and answers `Uri.ToString()`
(`PollingTentacleEndpointMapper.cs:22,40-41`), which lowercases the host and adds a trailing slash,
so the flatten keeps the configured URI when it differs only that way. The URI must start with
`poll` (case-sensitive, `PollingTentacleEndpointValidator.cs`). Polling endpoints have no proxy.

**Built-in feed** (`octopusdeploy_built_in_feed`): a per-space singleton found with
`GET /feeds?feedType=BuiltIn` and re-checked before writing. Delete only removes it from state,
because the default retention depends on the license, and the license check
(`ModifyBuiltInFeedCommandHandler.cs:32`) can reject "keep forever" or long retention, so the last
step of `TestAccBuiltInFeedSettings` fails on a server whose license limits retention. Enabling
repository sync makes the server queue a sync task at most hourly; the resource itself queues none.

**Testing these in a sandbox without network access to the Go proxy**: the test package imports
`terraform-plugin-testing`, `OctopusTerraformTestFramework` and `testcontainers`, so it cannot compile
without them. Offline unit tests can still be run with `go test -overlay=<json>`, replacing every
test file that imports those modules with a bare `package` stub. Unit tests that share a file with
acceptance tests (the built-in feed ones) need a stripped copy in the overlay.

## Space-level connections and sort orders

Notes from adding `octopusdeploy_environment_sort_order`, `octopusdeploy_tag_set_sort_order`,
`octopusdeploy_worker_pool_sort_order`, `octopusdeploy_github_connection`,
`octopusdeploy_platform_hub_github_connection` and `octopusdeploy_gitlab_connection`, with the
`octopusdeploy_github_connections`, `octopusdeploy_platform_hub_github_connections` and
`octopusdeploy_gitlab_connections` data sources. All call the API directly; go-octopusdeploy
v2.124.2 has none of them.

**Sort orders** (`resource_sort_order.go`, one implementation parameterised by
`schemas.SortOrderKind`). `PUT /api/{space}/{environments|tagsets|workerpools}/sortorder` takes a
bare JSON array of every ID, and the handlers (`Sort*CommandHandler.cs`) throw if any item is
missing. Extra IDs are ignored silently, so the provider rejects unknown IDs itself, otherwise the
read-back could not match the plan. The body is the configured IDs followed by every other item in
its current relative order, read from `GET .../all` and sorted by `SortOrder`. Read compares only
the first N items, where N is the configured length, so items Terraform does not name can move
freely; import takes the whole order. Delete only forgets the resource. `environments/all` is
filtered by the caller's permissions but the sort handler checks every environment, so a key that
cannot see the whole space cannot sort it. `tagsets/all` and the tag set sort handler apply the
same `TargetTagSetsFeatureToggle` filter, so their sets agree. The acceptance test runs in a space
of its own, because an item created concurrently in the same space between the read and the PUT
makes the sort fail.

**GitHub connections** (`resource_github_connection.go`). Create and modify go through the Octopus
GitHub App on behalf of the API key's user: `GitHubAppUserTokenService.GetUserToken` needs a GitHub
token that user stored by authorizing the app in the portal, and refuses service accounts. Read and
delete use the installation's credentials, so they work for any user. Every endpoint answers 404
when `IGitHubAppSettings.CanUseGitHubApp` is false (a server without the app), so the data sources
treat 404 as an empty list. Create answers a bare JSON string ID. Only one connection is allowed per
installation per space. When Octopus cannot reach GitHub the read answers no repositories, and the
flatten keeps the configured `repository_ids` then, so an outage does not plan a change.
`TestAccGitHubConnection` needs `OCTOPUS_TEST_GITHUB_INSTALLATION_ID` and two or more
`OCTOPUS_TEST_GITHUB_REPOSITORY_IDS`, and skips otherwise.

**GitLab connections** (`resource_gitlab_connection.go`) are system scoped (`/api/gitlab/connections`)
with a scope covering all spaces, listed spaces and/or Platform Hub, so one resource covers both the
space and the Platform Hub case. They are gated by the `gitlab-integration` feature toggle.
`OctopusFeatureToggle`s are listed by slug in `/api/configuration/feature-toggles`; instance toggles
are listed by class name. Create checks the read token against GitLab (`IGitLabApiClient`), and
modify checks it again only when the token or URL changed, so the provider always sends both
secrets. The server stores the base URL as `GetLeftPart(Path).TrimEnd('/') + "/"`, and
`normalizeGitLabBaseURL` mirrors that so a configured URL differing only that way is kept.
`TestAccGitLabConnection` needs `OCTOPUS_TEST_GITLAB_TOKEN` (and optionally
`OCTOPUS_TEST_GITLAB_URL`), and skips otherwise.

**Building and generating docs in the Claude sandbox.** `go.mod` needs Go 1.26 and the shared module
cache is read-only, so point Go at a writable cache and use the shared one as a local proxy:

```bash
export GOMODCACHE=$TMPDIR/gomod GOPATH=$TMPDIR/gopath GOCACHE=$TMPDIR/gocache GOTOOLCHAIN=go1.26.0 \
  GOFLAGS=-buildvcs=false GOPROXY="file://$HOME/go/pkg/mod/cache/download,https://proxy.golang.org"
```

The sandbox forbids Unix sockets (`listen unix ...: socket: operation not permitted`), so Terraform
cannot start the provider as a plugin, and both `tfplugindocs generate` and `terraform validate`
fail. Instead, export the schema in-process (build the mux server as `main.go` does, call
`GetProviderSchema`, convert each `tfprotov6` schema to `terraform-json`, with attribute types
going through `tftypes.Type.MarshalJSON` and `cty/json.UnmarshalType`), write it under
`provider_schemas` keyed `registry.terraform.io/hashicorp/octopusdeploy`, and run
`tfplugindocs generate --provider-name octopusdeploy --providers-schema <file>`. Done that way, every
existing page regenerated byte-for-byte identical. A fully sandboxed session cannot run acceptance
tests either, since it cannot reach Docker or a local Octopus.

**Running Octopus in an arm64 Linux VM.** The `octopusdeploy/octopusdeploy` and SQL Server 2022
images are amd64-only and both crash under qemu-user emulation, so the compose file above does not
work there. What does work:

* SQL: `mcr.microsoft.com/azure-sql-edge` (arm64), as a container named `octopusmssql` on port 1433.
  `Octopus.Server database --create` creates the database, so sqlcmd is not needed.
* Server: build `source/Octopus.Server/Octopus.Server.csproj` with `-r linux-arm64` from a copy of
  the Octopus source on VM-local disk (`git archive HEAD`). The csproj writes `bin/` and `obj/` next to
  the source, so building inside a folder synced with a Mac overwrites the Mac build. Restoring needs
  `api.nuget.org` and `f.feedz.io`.
* Azure SQL Edge has no CLR, and upgrade script `Script0570PopulateAutomaticDeprovisioningRuleForEphemeralEnvironment`
  calls `FORMAT()`, which needs it (`Common Language Runtime(CLR) is not enabled`). In the local copy,
  replace it with `CONVERT(varchar(27), SYSUTCDATETIME(), 127) + 'Z'`. On an empty database that
  script updates no rows, so the replacement changes nothing.
* `OCTOPUS__FeatureToggles__GitLabIntegrationFeatureToggle=true` in the server's environment turns on
  the `gitlab-integration` toggle (`EnvironmentOverrideFeatureProvider`; the slug is PascalCased and
  `FeatureToggle` is appended). Without it, `/api/gitlab/connections` answers 404.
* `$!` after `cd …; VAR=x nohup ./Octopus.Server run … &` can be a wrapper shell's PID, not the
  server's. Find the server with `pgrep -f 'Octopus.Server run'` before stopping it by PID.
