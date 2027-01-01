# Agents.md

This file provides guidance to agents when working with code in this repository.

## Build and Development Commands

```bash
# Build and install to local Terraform plugins folder
make

# Build only (without install)
make build

# Generate documentation (required after any change to the docs, see "Documentation")
# Prefix it with GOFLAGS=-buildvcs=false when Go fails with "error obtaining VCS status"
go generate main.go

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

Acceptance tests run in parallel. Start a new one with `t.Parallel()`, `parallelExclusive(t, "<setting>")`, or neither, as
described under "Parallel tests" in [running-integration-tests-locally.md](running-integration-tests-locally.md).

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
- `docs/` - Auto-generated documentation (run `go generate main.go`, do not edit by hand)
- `examples/` - Terraform example configurations
- `templates/` - Documentation templates for tfplugindocs
  - `guides/resource-comparison.md.tmpl` - Resource / data source coverage comparison, rendered to
    `docs/guides/resource-comparison.md` and linked from `index.md.tmpl`

### Creating New Resources

All new resources and data sources MUST use the Terraform Plugin Framework, in `octopusdeploy_framework/`. No new additions
using the Terraform Plugin SDK are permitted. Only maintain what already exists in `octopusdeploy/`, such as fixing a defect
in an existing resource. No workflow checks this.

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
* One-off actions, not configuration: signing key rotation, archiving or generating certificates, GitHub app token flows, refreshing or recovering connections, clearing the version control cache.
* Driven by another system: SCIM (controlled by the identity provider), uploading packages and artifacts, archiving events.
* Internal to the Octopus web UI: the ephemeral environment setup wizard, which only creates a channel, runbooks and a parent environment that existing resources already cover; project intents; favourite projects.
* Octopus Cloud internals: hostinglimits and dynamic-extensions.    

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

Any change to the docs must also run `go generate main.go` to regenerate the markdown files in `docs/`, and include the
regenerated files in the same commit. This covers changes to:

* A schema, such as a `Description`, or an attribute that is added, removed, or changes between required, optional and computed
* A template in `templates/`
* An example in `examples/`

Do not edit the files in `docs/` by hand, because the next run overwrites them. No workflow checks that they
are up to date.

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

Update the `templates/resource-comparison.md.tmpl` file to reflect the resources that are available in the upstream and downstream providers.

`make docs` renders it to `docs/resource-comparison.md`: tfplugindocs renders any top-level template
other than `index.md.tmpl` and the reserved names below as a plain document. The Terraform Registry
only publishes `docs/index.md` and the recognised subdirectories (`guides/`, `resources/`,
`data-sources/`, ...), so this page is visible on GitHub but not on the registry.
It is a Go template, so any literal `{{` in it must be escaped.

# Validating resources against a running Octopus Deploy instance

You must test any changes against a running Octopus Deploy instance by:

* Create resources via Terraform and verify they are created in Octopus Deploy via the API
* Modify resources via Terraform and verify they are modified in Octopus Deploy via the API
* Delete resources via Terraform and verify they are deleted in Octopus Deploy via the API
* Create sample resources via the Octopus API and import them into Terraform and verify they are imported correctly
* Create sample resources via the Octopus API and verify the data sources return the correct data
* Resources respect the provider's `space_id` configuration and are created in the correct space
* Resource level `space_id` configuration is respected and resources are created in the correct space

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
    ports:
      - "1433:1433"
    pull_policy: always
    restart: always
    environment:
      ACCEPT_EULA: Y
      MSSQL_SA_PASSWORD: Password01!
    image: mcr.microsoft.com/azure-sql-edge:latest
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
| `certificate`, `platform_hub_certificate` | `subject_alternative_names`, `tenants`, `tenant_tags` | **partly at risk** — `tenants` (and `environments`) come back in an order of Octopus's own however they are written, measured on `2027.1.1061`; `tenant_tags` and `subject_alternative_names` round-trip as written. See "Certificate replacement, the archive Octopus keeps, and what the replace endpoint accepts" |
| `insights_report` | `channel_ids`, `environment_ids`, `environment_groups`, `project_group_ids`, `project_ids`, `tenant_ids`, `tenant_tags` | safe — JSON document |
| `dashboard_configuration` | `included_environment_ids`, `included_environment_tags`, `included_project_group_ids`, `included_project_ids`, `included_project_tags`, `included_tenant_ids`, `included_tenant_tags` | safe — JSON document (measured) |
| `deployment_freeze`, `project_deployment_freeze`, `deployment_freeze_project` | `days_of_week`, `environment_ids` | safe — JSON document; but `days_of_week` is one flags enum server-side, so it is answered in canonical Sunday-to-Saturday order and duplicates collapse (measured, see "Deployment freezes: one document, three Terraform types") |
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
session), `certificate.tenants` (converted after the audit, on measurement rather than on the EF
mapping - `certificate.environments` already came from the shared set helper),
`process_step`/`process_child_step` and their templated variants (`environments`,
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

#### The SDK deployment-target family has the same defect (not converted)

This audit enumerated Framework schemas, but every `octopusdeploy_*_deployment_target` in
`octopusdeploy/` shares `getDeploymentTargetSchema()`, where `roles`, `environments` and `tenants`
are `TypeList` over the server's relational machine tables. Measured on `2027.1.1061` through
`octopusdeploy_aws_ecs_cluster_deployment_target`: the create and modify responses echo the order
that was sent — which is why the first apply is accepted — while a plain `GET` answers `roles`
alphabetically ignoring case and the environment/tenant ids numerically (`Environments-1665`,
`Environments-1666`, whichever way they were sent). A configuration whose order differs therefore
never converges: every plan carries `~ roles`, and re-applying does not fix it. `tenant_tags`
round-trips as written, because the server keeps it in the document. The ECS target now ignores the
order (`suppressEqualMembers`, see "ECS cluster targets" below); the other targets still have the defect.
`TypeSet` would break `roles[0]`-style references across every deployment-target resource at once.

Related Octopus defect found measuring it: a role name differing only in case from a role another
target in the space already used is refused with `The instance of entity type 'TargetTag' cannot be
tracked because another instance with the same key value for {'MachineId', 'TagId'} is already being
tracked…` — reproduced every time by `["zeta-role","Alpha-role"]` once `alpha-role` has been used in
the space, while the reverse direction (`caseproberole` after `CaseProbeRole`) is accepted and read
back with the earlier spelling, and one list holding both spellings collapses to a single entry.
Roles are space-wide tags, not per-machine strings.

**Measured again through `octopusdeploy_azure_service_fabric_cluster_deployment_target`** (2026-12-22,
same server): the two lists do not behave identically, so do not describe them in one sentence.
`roles` come back alphabetically ignoring case from the create response, the modify response and every
read - `[zeta-role, Development Team, beta-role]` became `[beta-role, Development Team, zeta-role]`
every time - so a configuration in any other order carries `~ roles` forever, exactly as the ECS note
says. The environment ids instead come back **numerically from the create and from every read of a
target that has never been modified** (`[Environments-1735, Environments-1734]` sent, `[1734, 1735]`
answered), but **in the order the last modify sent** once one has run (the same target answered
`[1735, 1734]` after a `PUT` that sent that order). So `environments` written in descending id order
appear in the plan after the create and stop appearing once any modify has sent that order, while
`roles` never stop. Both were reproduced through Terraform. This target now ignores the order, like the
ECS one, and trims its texts, so the next paragraph only applies to the targets without the guards.

Also measured there, and worth knowing before touching any SDK deployment-target resource: an
SDK v2 `TypeList` mismatch is **silent** where the Framework half of this provider errors. A padded
`name` or `connection_endpoint` - which the server trims as it maps the request - does not produce
`Provider produced inconsistent result after apply`; the apply succeeds with the trimmed value in
state and the padded value in the configuration, so every later plan shows that attribute.
`terraform plan -detailed-exitcode` returns 2 forever. Set `-no-color` when scripting these checks:
under `TF_IN_AUTOMATION=1` the plan output still carries ANSI escapes, which breaks naive parsing.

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

`octopusdeploy_certificate.tenants` was converted the same way while validating that resource's snippet,
and it is the one conversion driven by measurement rather than by the EF mapping: the audit had classed
the certificate as "safe - JSON document", yet a `PUT` writing `EnvironmentIds: [B, A]` and
`TenantIds: [T2, T1]` was answered `[A, B]` and `[T1, T2]` - by number, lowest first - on every read,
while the same response echoed `TenantTags` exactly as written. `environments` already came from the
shared set helper, so only `tenants` moved. The measurements are in
"Certificate replacement, the archive Octopus keeps, and what the replace endpoint accepts".

`octopusdeploy_kubernetes_agent_worker.worker_pool_ids` was converted to `TypeSet` in the SDK resource
schema while validating its example on the live `0.0.0-local` instance; the data source retains its
list. The same validation found that `upgrade_locked` was missing from the read flatten and had no
default, so it now reads `Endpoint.UpgradeLocked` and defaults to `false`. The update regression
reverses two pools and asserts an empty plan.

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
  `0.22.0` provider (`registry.terraform.io` is unreachable from this machine).
  `TestAccTenantProjectVariableWithScope` failed with `Scope block is not supported` because of a
  provider defect, since fixed (see "Octopus defects the provider works around").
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

The provider has since got a lock per client ID (see "Argo CD gateways: an empty scope means everything"),
so the race only remains between separate Terraform runs. The rest should not be papered over: a provider that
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

**A feed trigger can be stored but never fire, so compare the write check with the
runtime.** At write time `FeedFilterValidator` only checks that each watched step's
slug exists (case-sensitive, over *all* actions, disabled ones included) and that the
package reference is on that step (case-insensitive by name or ID). It does not check
that the step is enabled, that the step runs in the trigger's channel, or that the
package list is non-empty. At runtime `FeedTriggerDetailsLoader` considers only
enabled actions that apply to the trigger's channel and drops a package reference the
step no longer has, logging a warning nobody sees; an empty list is
`NoPackagesReferenced`, "Trigger failed to create release, as no packages are
referenced". So a trigger watching a disabled step, a step restricted to other
channels, or a reference the step lost is accepted and looks healthy but never creates
a release, and Octopus refuses any later change to it with a clear error. The runtime
reads the default-branch process of a version controlled project, the same document
`GET /api/{space}/projects/{id}/deploymentprocesses` answers, so a check built on that
route is valid for every project type. `octopusdeploy_external_feed_create_release_trigger`
reads the process on create, update and read and warns for each package that will never
fire (`octopusdeploy/external_feed_trigger_guards.go`); a failure to read the process is
silent so a warning never becomes an error.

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

**Git trigger import read-back.** Validating the resource example found that `Read`
populated the trigger identity and sources but not `description` or `channel_id`, so an
import planned an update even though Octopus held both values. The read now copies the
description and the `CreateReleaseAction.ChannelID`; `TestAccGitTriggerImport` verifies
that an imported trigger matches its configuration.

## Built-in trigger: one Automatic Release Creation setting per project

Notes from validating `octopusdeploy_built_in_trigger` against `2027.1.1061`. It is not a record of its
own: the resource writes `ReleaseCreationStrategy` and `AutoCreateRelease` onto the project, which is why
`octopusdeploy_built_in_triggers` identifies a row by the project id and why `ImportState` takes the
**project id** rather than a trigger id.

**The whole round measured through Terraform:** apply (six resources) → empty re-plan → in-place
`channel_id` change (empty re-plan after) → `terraform state rm` followed by `terraform import … <project-id>`
planning empty → destroy. Destroy sends an empty strategy with `AutoCreateRelease = false`, and
`GET …/projects/{id}` then answers `{"ChannelId": null, "ReleaseCreationPackage": null,
"ReleaseCreationPackageStepId": null}` with `AutoCreateRelease: False`. The `Read` path drops the resource
from state whenever the project holds no strategy, so anything that clears ARC out of band deletes it.

**Octopus validates the watched package against the deployment process**
(`Octopus.Core/Features/Projects/ReleaseCreationStrategyWillBeUpdatedRule.cs`), and every refusal is a
400 the provider passes through. Measured through Terraform:

* `deployment_action` must be the step **name** (or its action id): `deployment_action = <step slug>`
  answered `The package step provided could not be found in the project's deployment process (see
  Automatic Release Creation settings, via Project > Triggers).` `DeploymentAction.IsMatch` (`:377`)
  compares `Id` then `Name` with C# string equality, so a slug or a different case is not a match.
* `package_reference` names the package *reference* - the key of its entry in the step's `packages` -
  never the package id. Octopus also finds one by its own id (`PackageReferenceCollection.TryGetByIdOrName`)
  but answers the name, so the provider refuses that id;
  an unknown one answers `The Automatic Release Creation package could not be found (see Automatic
  Release Creation settings, via Project > Triggers)`.
* **The watched package must come from the built-in feed**: a second step consuming a package from a
  `octopusdeploy_nuget_feed` was refused with `The Automatic Release Creation (ARC) package must be
  sourced from the Octopus built-in feed. ARC settings can be found at Project > Triggers` (the API adds
  `https://g.octopushq.com/AutoReleaseCreation`, which the provider's error text drops). The rule accepts
  `FeedType.BuiltIn` and the built-in releases feed only.
* `channel_id` must be a channel of that project: another project's channel answers `The specified
  Automatic Release Creation channel belongs to a different project.`, an unknown id is a bare **404**,
  and `channel_id = ""` answers `A channel ID must be provided to enable Automatic Release Creation.` —
  the last only when the project has more than one channel, so an omitted channel is legal on a
  single-channel project.
* An empty `release_creation_package` answers the ARC-feed message rather than
  `A package step must be provided to enable Automatic Release Creation.`, because an empty
  `deployment_action` falls back to `LegacyReleaseCreationPackageStepId` - which is the
  `release_creation_package_step_id` this provider always sends.
* Enabled state, both directions measured: Octopus refuses to disable the watched step
  (`'Deploy the console app' could not be disabled because it is used as the trigger for Automatic
  Release Creation. To disable this step you first need to disable Automatic Release Creation or choose
  another step as the trigger.`), while pointing the trigger at a step that is already disabled is
  **accepted**, even with no strategy stored beforehand, so the `PackageStepDisabled` text in that rule
  was never reachable through this resource.

**`release_creation_package_step_id` follows from `deployment_action`.** Octopus rebuilds the strategy from the
watched package (`DeploymentActionPackageNameMapper.MapToIds`), so it answers the id of the step's **action** - not
the id `octopusdeploy_process_step` reports, which is the step id. It stored the trigger whatever the request named,
and the apply then failed with an inconsistent result. The provider refuses another id before it writes.

**It coexists with `octopusdeploy_project` by design**: `resource_project.go:168-172` writes back the
strategy it read whenever the project asks for `AutoCreateRelease` with no strategy of its own, measured
as a project `description` change that left `AutoCreateRelease: True` and the strategy intact. The two
resources that write the same setting from the other side - `octopusdeploy_project_auto_create_release`
and the deprecated `octopusdeploy_project.release_creation_strategy` block - must not share a project with
it, which the example now says. `auto_create_release = false` on the project switches the trigger off in every update of it.

### Writes that undo each other (adversarial test)

Measured on `0.0.0-local`. `release_creation.go` holds what the resources share that write this setting.

* Terraform does not order the create and the destroy of a renamed resource, and with `create_before_destroy` the destroy comes last. It switched off the
  trigger that was just written, once without any error. A destroy now leaves the setting alone when another resource of the run wrote it.
* Octopus does not check the version of a project (`IsConcurrencyToken(false)`), so of two writes that overlap the last one wins. Take `lockProject` around
  every read and write of a project. It does not help against another Terraform run.
* A project `PUT` resets `DefaultPowerShellEdition` when it is left out, and go-octopusdeploy does not know that field. `releaseCreationRequest` sends back every
  field Octopus answered. `octopusdeploy_project_auto_create_release` still clears it. `octopusdeploy_project` and
  `octopusdeploy_project_versioning_strategy` should as well (read from the code, not tested).
* Two resources with the same settings are not refused, because a plan and its apply can claim the project twice. Removing one of them switches the trigger
  off, and the next plan creates it again.
* Octopus refuses to delete the channel or step of a trigger, and to rename its package reference or change its feed. Terraform deletes before it updates, so
  switching and deleting in one apply only works when the old channel or step has `create_before_destroy` in the state.
* Octopus creates no releases while the project or the step is disabled. Try it with a real package: push it to `/api/{space}/packages/raw` and look at the releases.
* Octopus refuses the setting for version controlled projects.

## Build information: identity, commit links, derived work items

Notes from validating `octopusdeploy_build_information` and its data source against
`2027.1.1061`. Nothing here is stored the way the Terraform resource is shaped: Octopus keeps
one document per (space, package id, version) and computes most of what the resource reads.

**The pair `(PackageId, Version)` is the identity, per space, and it is matched case-insensitively.**
`acme.checkout` is refused as a duplicate of `Acme.Checkout` (`CreateBuildInformationCommandHandler.cs:59`).
The refusal has two texts, and which one arrives is a race: the handler checks first and answers
`Metadata for the specified Package ID and version already exists. To proceed anyway, specify an
overwriteMode of OverwriteExisting or IgnoreIfExists.`, while two applies that overlap both pass that
check and the loser hits the unique index
(`BuildInformationPersistenceModel.cs:15`, `(SpaceId, PackageId, Version)`), which answers
`A build with this package and version already exists in this space. Please choose a different package or version.`
Measured through `terraform apply` of two identical resources; `TestAccBuildInformationRejectsADuplicatePackageAndVersion`
matched the first text in four consecutive runs, so it is not reliable in principle. The provider never
sends `OverwriteExisting` on create, so an author cannot choose the mode the message asks for - importing
the existing record is the way in, and the error names its ID.

**Server-side limits, which the provider now checks while planning.** `version` is parsed by Octopus: `1`, `1.0`,
`1.0.0`, `1.0.0-beta+3`, `1.0.0.0`, `01.0.0` and `v1.0.0` all store, while `not-a-version`, `1.0.0-` and
`1.0.0-beta+3!` answer `The version is invalid. Please supply a valid semver version number.` and an empty
version answers `The Version field is required.` A package ID must match `^\w+([/_.:-]+\w+)*$`
(`PackageIdentityValidator.cs:14`), so `My.Package.Sample`, `with/slash` and `ünïcode` store while
`has space`, `with:`, ` leading` are refused `The package ID contains invalid characters. Examples of
valid package IDs include 'MyPackage' and 'MyPackage.Sample'.` Nothing else is checked: `vcs_root` need not
be a URI, `build_url` need not be one either, `build_number` need not be a number, and a commit ID is never
looked at.

**Only `Git` and `TFVC` produce commit links**, because those are the only two `ICommitLinkMapper`s that
are registered (`ReleaseCreationModule.cs:13-14`) and the type is matched with C# string equality, so
`GitHub`, `GitLab`, `Bitbucket`, `TFSGit` and a lower-case `git` all store and leave `vcs_commit_url` and
every commit `link_url` null. Measured forms: for `Git`, `<vcs_root>/commit/<sha>`, with a `git@<host>:`
root taken as `https://<host>/`, a root holding `/scm/` answered in the Bitbucket Server form
`<scheme>://<host>/projects/<project>/repos/<repo>/commits/<sha>` (null when fewer than three path
segments follow `scm`), and a root whose host contains `bitbucket` as `<vcs_root>/commits/<sha>`; an empty
root gives no link, and `not a uri` is joined anyway to `not a uri/commit/<sha>`. For `TFVC` the link needs
`vcs_root`, `branch` **and** `build_url`; it is the `build_url` up to its `_build` segment plus
`/_versionControl/changeset/<sha>` with a leading `C` trimmed - `C42` links as `changeset/42` while
`vcs_commit_number` itself is used untrimmed.

**`work_items`, `issue_tracker_name` and `incomplete_data_warning` are not stored on the record.** The
mapper (`Octopus.Core/BuildInformation/OctopusBuildInformationMapper.cs:69-103`) derives them on every read
from the trackers the instance has enabled - Jira, Azure DevOps, GitHub - and the guard is
`Commits != null && includeWorkItems`, so the collection endpoint answers them empty, and the warning null,
unless asked with `includeWorkItems=true`, which is what `listBuildInformations`
(`octopusdeploy_framework/datasource_build_information.go`) sends. Measured by enabling the Jira
integration through `PUT /api/configuration/jira-integration/values` and restoring it byte-identically
afterwards: an enabled tracker that cannot be queried answers `Username/password not configured\n` on
**every** record, including one whose commits name no work item, because the preconditions are checked
before the commits are parsed; the same record answers null once the tracker is disabled again. So the
warning tracks the instance's configuration rather than the record, and a refresh can change it with
nothing about the record having changed. Work items themselves could not be populated here - no reachable
tracker - so their ordering (`OrderBy` over the link, not the order the commits named them) is read from
the source, not measured.

**The data source answers in the server's own order**; `ids` filters without reordering, so an assertion
that takes `build_information[0]` is not stable. `package_id` matches the whole ID case-insensitively and
`partial_name` a substring, both also applied locally by the provider.

**Snippet trap found here and worth checking on any listing data source:** a data source that names only
literal filters has no dependency on the records the same configuration creates, so Terraform reads it
while the plan is being made and it answers empty. `depends_on` over the fixtures - or building the filter
from a fixture attribute - is what makes the read see them.

### What Octopus does to a record (adversarial test)

Measured on `0.0.0-local`. The checks are in `schemas/build_information_validators.go`.

* When `VcsRoot` ends with `.git`, `NormalizeVcsRoot` removes every `.git` in it, so `https://www.github.com/a/b.git` becomes `https://wwwhub.com/a/b` and
  the commit links lead to another host. The provider removes the suffix itself and keeps the configured spelling in the state.
* The only write is an overwrite by package and version. It creates a new record when the old one is gone, so `Update` reads the record by ID first.
* A replacement deletes the old record before Octopus sees the new values. Everything Octopus can refuse has to be refused in the plan, or the record is lost.
* Terraform plans a replacement twice, the second time without a state, and drops the warnings of that call. Give the warning in the call that has the state.
* `PackageIdentityValidator.idRegex` backtracks: 26 underscores and a space take the server 2 seconds, and 2 more underscores 4 times as long. Its `$` also accepts a line break at the end.
* Octopus ignores the case of the package ID and version, and an overwrite stores the new spelling. The provider keeps its own and does not replace the record.
* A `VcsRoot` with `/scm/` that .NET cannot parse as an absolute URI is a 500. The record is not stored.
* Octopus trims white space around a version, and accepts it in some places inside. `packageVersionProblem` agrees with `VersionFactory.TryCreateSemanticVersion` for 204,517 generated texts, apart from white space.
* Release notes evaluate `#{…}` in commit messages, so whoever writes a commit can show the value of a variable. Sensitive ones are masked.
* `BuildInformationPush` is enough to create a record, but an overwrite and a delete need `BuildInformationAdminister`.
* A release also finds the record of `1.0`, `v1.0.0` or `1.0.0.0` for the package version `1.0.0`.

## Validating the example snippets

Every snippet under `examples/` is meant to be runnable, and "runnable" is checked against
a live server rather than assumed. The loop that does it:

1. Build the provider into a plain directory:
   `go build -buildvcs=false -o ~/.tfdev/octopusdeploy/terraform-provider-octopusdeploy .`
2. Point Terraform at it with a dev override for the address the snippets use:

   ```hcl
   provider_installation {
     dev_overrides {
       "mcasperson/octopusdeploy" = "/home/<user>/.tfdev/octopusdeploy"
     }
     direct {}
   }
   ```

   Set it through `TF_CLI_CONFIG_FILE`. No `terraform init` is needed and the registry is
   never contacted, which matters because `registry.terraform.io` is unreachable from this
   machine.
3. Copy the snippet into a temporary module, replacing only the provider block's
   `address` / `api_key` with the local instance, then `terraform apply -auto-approve`
   followed by `terraform destroy -auto-approve`. A snippet that creates but does not
   destroy is still a defect: it leaves fixtures behind.

Serialise the runs. Snippets create entities by name (`Example project`,
`Example environment`), so two concurrent runs collide and report a false failure, and the
instance accumulates debris from aborted runs that later snippets then trip over
(`An environment with this name already exists in this space`). `GET /api/{space}/<kind>`
paginates at 10, so sweep debris with `?take=500`.

Server limits, all measured, that are not snippet defects - these are why a few snippets
can only be validated with `terraform plan`:

- `octopusdeploy_azure_cloud_service_deployment_target` cannot be created at all, and the provider now refuses it
  while planning (see "Azure cloud service targets"). The API answers this because the server no longer registers the endpoint type, so the create is refused before any
  other validation - ``Unable to determine type to deserialize. CommunicationStyle
  `AzureCloudService` does not map to a known type. Valid values: AwsEcsCluster,
  Kubernetes, AzureServiceFabricCluster, AzureWebApp, None, KubernetesTentacle,
  TentaclePassive, OfflineDrop, TentacleActive, Ssh, StepPackage`` (2027.1.1061).
  Azure Cloud Service targets have been retired: no `IDeploymentTargetTypeProvider` and
  no `EndpointResource` subclass exist for them, and nothing reads the
  `AzureCloudServiceLegacyMode` flag of the deprecations configuration, which is itself
  404 unless `DeprecationsConfigurationFeatureToggle` is on. Only the Azure *account*
  half survives - the `CloudService` folder of the Sashimi Azure plugin still registers
  `AzureSubscriptionTypeProvider`.
- `octopusdeploy_dynamic_worker_pool`: a self-hosted server offers no worker images
  (`GET /api/{space}/workerpools/dynamicworkertypes` returns `WorkerTypes: []`), so every create is
  refused. A mock of the service of Octopus Cloud changes that, see "Dynamic worker pools" below.
- Community-library and Platform Hub material need egress: `octopusdeploy_community_step_template`
  installs nothing on a server where `GET /api/communityactiontemplates` answers `TotalResults: 0`, and
  `octopusdeploy_platform_hub_certificate` creates but cannot be destroyed
  (`Remote repository returned an error: The proxy tunnel request ... failed`).
- No user can be created while the instance's directory is unreachable: every
  `POST /api/users` fails with `Unable to connect to the LDAP server ... Error code 91`,
  which blocks every fixture that needs a user.
- Creating a dedicated space inside a snippet can make the destroy unfixable: Octopus
  refuses with `Cannot delete a space which contains running tasks`, and a Kubernetes agent
  target queues exactly such tasks. Create the space with `is_task_queue_stopped = true`
  (the `space_default_*_retention_policy` snippets do) or use the provider's own space.

Validation worth encoding in the snippets: feed names are capped at 44 characters,
environment names at 50; thumbprints must be hexadecimal; a feed `feed_uri` must be a valid
URI except for S3 feeds, which name a bucket; a deployment freeze's end date must be in the
future; a channel `rule` needs a package step and git reference rules need a version
controlled project; `environment_tags` must name a canonical tag that exists;
`octopusdeploy_tenant_projects` needs at least one tenant or project filter; the
`octopusdeploy_space` data source matches on **name** and ignores `id`; and
`octopusdeploy_service_account_oidc_identity` needs `id`, without which the client calls
`.../oidcidentities/v1` and the server answers `The Skip field is required.`

Two snippet traps found on `octopusdeploy_user_api_keys`: Terraform's `<` only compares numbers, so an expiry
compared as a string (`key.expires < "2027-06-01T00:00:00Z"`) passes the first apply and then fails every later
plan once a key exists; use `timecmp(a, b) < 0`. And a snippet that declares no fixtures must declare them
itself - `octopusdeploy_user.ci` referenced without a definition is not runnable.

An `octopusdeploy_approval_rule` ID scope is validated against the project's lifecycles: Octopus
rejects an environment that is not a deployment target of a lifecycle phase with
`Invalid approval rule scope: EnvironmentId(s) Environments-… are not valid for project '…'`, an
empty environment list with `ID Scope must have at least one environment ID`, and an enabled rule
with no scope at all with `An approval rule must have at least one scope while it is enabled…`.
But `LifecycleService.IsAnyLifecycleUsingAllEnvironments` (`LifecycleService.cs:494`) treats a
lifecycle with **no phases** as covering every environment, and the space's `Default Lifecycle` has
none, so a snippet that selects it by name (`partial_name = "Default Lifecycle"`) can scope a
brand-new environment. Select that lifecycle by name rather than taking `lifecycles[0]` from
`partial_name = ""`: on a space with other lifecycles the first row may have phases, which makes the
same snippet fail.

Provider defects found while making snippets runnable, still unfixed in code:
`octopusdeploy_git_commit_signing_configuration.Delete` only removes state, so
validating it leaves the signing key installed until it is cleared through
`PUT /api/configuration/git-commit-signing`; and Octopus refuses to delete a team that was
the only approver of an approval rule even after that rule is gone. `octopusdeploy_artifactory_generic_feed`
has one of the same shape, measured on `2027.1.1061`: `package_acquisition_location_options`
cannot be set, because `ArtifactoryGenericFeedDetails.PackageAcquisitionLocationOptions` is
hard-coded to `Server` and `ExecutionTarget` and ignores whatever the client sends (even a value
that is not a member of that enum), so a configuration naming anything else is answered with the
fixed pair and fails with `Provider produced inconsistent result after apply … new element 1 has
appeared`. The attribute would have to go. A `feed_uri` with a trailing slash used to fail the same way
and now keeps the configured spelling (issue #282).
`octopusdeploy_aws_account` keeps a padded string or an empty region as it is configured (see "AWS accounts:
what an empty scope means"); Octopus trims `Name`, `AccessKey` and `Region`, but not the secret key. Related Octopus quirk worth knowing before making any account
secret Optional: the AWS validator requires the secret on modify as well as create, so a modify
that clears it (`{"HasValue": false}`) is refused with `Secret Key is required.`, while
`{"HasValue": true}` without a value keeps the stored secret.

An `octopusdeploy_aws_account` scope is validated against the space that holds the account: an
unknown environment or tenant id is refused with `The following resources were not found:
Environments-…`, an id belonging to another space with `Resource is not found or it doesn't exist
in the current space context.`, and a `tenant_tags` entry must be a canonical tag name naming a tag
that exists - `'x' is not a valid tag. Tags must be in the form 'TagSetName/TagName'` for anything
else, `Unable to find matching tag from canonical tag name …` for a tag the space does not have.
The space's own name limit is 200 characters (`Name is too long. Maximum length is 200 characters.`)
and account names are unique per space (`This account name has already been used. Please choose a
different name.`). A tag the account references cannot be deleted before the account: `A tag you
have attempted to remove is in use in the following Tenants: … A tag you have attempted to remove
is in use in the following Accounts: …`, which the snippet's destroy order already handles because
the account references the tag.

`octopusdeploy_aws_openid_connect_account` (still the SDK half) had two defects, measured on
`2027.1.1061` and now fixed. `expandAmazonWebServicesOpenIDConnectAccount` discarded the error from
`accounts.NewAwsOIDCAccount`, which answers a nil account for a role ARN it refuses, so
`role_arn = ""` crashed the plugin (`panic: runtime error: invalid memory address or nil pointer
dereference`) instead of reporting `the required parameter, roleArn is nil or empty`. And the flatten
handed Octopus's text `SessionDuration` to a `TypeInt` attribute, which SDK v2 `ResourceData.Set`
*panics* on (`session_duration: '' expected type 'int', got unconvertible type 'string', value:
'3600'`) - inside the plugin the error is only discarded, so `session_duration` never reaches state
and `terraform import` cannot read it. It is now converted, and the attribute defaults to `3600`, so
that a duration changed in Octopus is shown. The four framework
acceptance tests that were skipped citing that conversion now run and are green. Octopus applies its
own default here: create an account without `SessionDuration` and `GET` answers `"3600"`, while a
write that sends `""` stores empty and only fails at `int.Parse` when a step assumes the role.

Octopus rules measured for that account, all now carried in its schema descriptions:
`SpaceAccount.ChangeTenantedDeploymentContext` (`Octopus.Core/Model/Accounts/Spaces/SpaceAccount.cs:114`)
silently rewrites `TenantedDeploymentParticipation` when the account names tenants or tenant tags, so
`Untenanted` is unattainable for a scoped account and such a configuration never converges -
`TenantedOrUntenanted` is kept and `Untenanted` becomes `Tenanted`, with no error to act on; `Tenanted`
without any tenant or tag is refused (`You must associate this item with tenants to use Tenanted
deployment mode.`); the role ARN validator's regex accepts any printable text, so only an empty value
is refused; `RoleArn`, `Region` and `SessionDuration` are trimmed as they are mapped; the three subject-key lists are checked by neither server nor
client - `health_subject_keys = ["target","project"]` round-trips, because go-octopusdeploy validates
the struct in its constructor, before the keys are assigned; custom claims cap at ten, and the
reserved-name and namespace refusals are separate (`Custom claims must be 10 or fewer.`, `Custom
claims cannot use the reserved claim name sub`, `Custom claims cannot contain the restricted
namespace https://octopus.com`). A tenant an account names cannot be deleted before it: `The tenant
is used on the following accounts: …`.

`octopusdeploy_azure_openid_connect` (SDK half) had three defects, measured on `2027.1.1061` and now
fixed in `octopusdeploy/schema_azure_oidc_account.go`. `expandAzureOpenIDConnectAccount` never wrote
`azure_environment` or `audience`, so both were planned and then ignored: a configured audience was
answered by Octopus's own default, and `azure_environment = "AzureChinaCloud"` put
`+ azure_environment = "AzureChinaCloud"` into every plan while `AzureEnvironment` stayed null in
Octopus. `audience` was also Optional-only while Octopus always answers one -
`AzureOidcAccountDetails.Audience`
(`Octopus.Server.Extensibility.Sashimi.Azure.Accounts/AzureOidcAccountDetails.cs`) returns
`api://AzureADTokenExchange` whenever the stored value is empty - so an account created without one
never reached an empty plan (`- audience = "api://AzureADTokenExchange" -> null` on every plan); it is
now defaults to that value. The legacy SDK test that was skipped with the reason
`audience is not set on initial creation` no longer skips and is green, with a non-default audience in
its configuration and no `ImportStateVerifyIgnore` in the Framework import test.

Rules measured for it, now carried in its schema descriptions: `AzureOidcAccountValidator` GUID-checks
`ClientId`, `TenantId` and `SubscriptionNumber` (`Application ID should be a GUID in the format
'xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx'.`, lower-case hex accepted) and caps custom claims at ten, but
requires the two endpoints only *conditionally* - naming an `AzureEnvironment` makes both mandatory
(`Active Directory Endpoint Base Uri can't be empty if an isolated Azure Environment was selected`, plus
the resource-management twin);
the environment name is stored unchecked (`AzureNotReal` and
`azurecloud` round-trip) so only this provider rejects a misspelling, and the subject-key lists are
checked by neither server nor client. Octopus trims the name, identifiers, audience and endpoints as it
maps the request, and names are unique per space and capped at 200. See also "Azure OpenID Connect
accounts: what Octopus does with the endpoints". Legacy SDK tests need `TF_ACC=1 Skip_Legacy_Tests=1
TF_ACC_LOCAL=1 …`: unlike the Framework package, `octopusdeploy`'s `TestMain` does not set `TF_ACC`
itself, and `internal/test.SkipCI` skips a legacy test unless `Skip_Legacy_Tests` is non-empty.

`octopusdeploy_aws_elastic_container_registry` is described in "Elastic Container Registry feeds: one of three kinds of
credentials" below.

`octopusdeploy_azure_container_registry` is described in "Azure Container Registry feeds: where the address and the
credentials end up" below.

`octopusdeploy_azure_service_fabric_cluster_deployment_target` (SDK half) had no attribute
descriptions at all. Measured on `2027.1.1061`, now carried in the schema: `security_mode` drives
conditional validation (`AzureServiceFabricClusterEndpointValidator`) - `Unsecure`, which is the value
when the attribute is omitted, needs nothing, `SecureClientCertificate` needs
`server_certificate_thumbprint` (`'Server Cert Thumbprint' must not be empty.`) and
`client_certificate_variable` (`'Client Cert Variable' must not be empty.'), and `SecureAzureAD` needs
`aad_credential_type = "UserCredential"` (`'Azure AD Credential Type' must be equal to
'UserCredential'.`) with both a username and a password. A value outside an enum never reaches that
validator: it fails in JSON conversion (`Error converting value "SecureCluster" to type
'…AzureServiceFabricSecurityMode'`). Nothing else is checked - the endpoint only has to be non-empty
(`not a uri!!` stores), the thumbprint need not be hexadecimal, `certificate_store_location` and
`certificate_store_name` are free text (Octopus hands a step `LocalMachine` and `My` when they are
empty, `AzureServiceFabricClusterEndpoint.ContributeVariables`), and `client_certificate_variable`
is stored unchecked, although only the ID of a certificate works. See "Service Fabric targets" below.

Two secrets behave in opposite directions there: `aad_user_credential_password` is a `SensitiveValue`
that Octopus never returns, so an import cannot read it, while `aad_client_credential_secret` is a
plain string in `ServiceFabricEndpointResource` - Octopus stores it unencrypted, answers it from a
`GET`, and an import puts it straight into state.
`machine_policy_id` is validated here, unlike the ECS worker pool: an unknown id is a 404
`Resource is not found or it doesn't exist in the current space context.` An unknown environment id is
`The following resources were not found: Environments-…`, a `tenant_tags` entry must name an existing
canonical tag (`Unable to find matching tag from canonical tag name '…'`), and the target type supports
no accounts at all (`AzureServiceFabricClusterDeploymentTargetTypeProvider.SupportedAccountTypes`
yields nothing). Octopus health-checks a Service Fabric target within seconds of adding it - `Health`
server tasks, `health_status` `Unknown` → `Unhealthy`, `status_summary` `There was a problem
communicating with this machine (last checked: …)` - which is why the import test ignores
`health_status`, `status_summary`, `has_latest_calamari` and the password.

Provider defect found there and left unfixed: the `endpoint` block that every SDK deployment-target
page documents cannot be written at all. `getEndpointSchema()` validates `communication_style` against
nine values that omit `AzureServiceFabricCluster` (as well as `AwsEcsCluster` and
`KubernetesTentacle`), so a plan carrying the block fails before reaching Octopus with
`expected communication_style to be one of ["AzureCloudService" "AzureWebApp" "Ftp" "Kubernetes"
"None" "OfflineDrop" "Ssh" "TentacleActive" "TentaclePassive"], got AzureServiceFabricCluster` - and
each resource ignores the block anyway, because its expand function reads only the flat attributes.
Either the list needs the missing styles and the expand paths need to use them, or the block should
stop being advertised.

`octopusdeploy_azure_web_app_deployment_target` is described in "Azure web app targets: the slot decides what is production"
below.

`octopusdeploy_azure_service_principal` is described in "Azure service principal accounts: where the password goes" below.

`octopusdeploy_azure_subscription_account` is described in "Azure subscription accounts: an update can replace the certificate" below.

Two example directories name types the provider does not have -
`examples/resources/octopusdeploy_feed` and `examples/resources/octopusdeploy_deployment_target` -
so they render no page and their content is never validated; they should be deleted or
renamed to real types.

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


Adding an example file is not enough for every page: the `templates/resources/*.md.tmpl`
overrides pull their examples in themselves, and the working wiring is
`{{ tffile (printf "%s%s%s" "examples/resources/" .Name "/resource.tf") }}`. The older
`{{ if .HasExample }} ... {{ printf "{{tffile %q}}" .ExampleFile }}` form renders nothing
with tfplugindocs v0.25, which is how `team`, `tenant`, `runbook`, `scoped_user_role` and
`library_variable_set` ended up with pages that had no example even though the example file
existed.

## Built-in feed: a settings resource that adopts one feed per space

Notes from validating `octopusdeploy_built_in_feed` against `2027.1.1061`. Nothing about the
resource is shaped like the entity Octopus stores: there is one BuiltIn feed per space, it is not
creatable or deletable through the product, and the resource only writes three settings into it.

**Every Optional+Computed attribute that carries `RequiresReplace` needs `UseStateForUnknown`
before it.** An attribute the author may omit is planned as unknown when it is omitted, and unknown
counts as a change, so the replace modifier fires on every apply. That was a live defect here: the
example snippet omits `space_id`, so a change to the retention period planned
`Plan: 1 to add, 0 to change, 1 to destroy` and made `feed_id` unknown to every step that references
it. Measured before and after the fix - naming `space_id` planned `update in-place`, omitting it did
not, and with `UseStateForUnknown` first both plan in-place while a space the author actually changes
still replaces (`~ space_id = "Spaces-1" -> "Spaces-354" # forces replacement`). The acceptance suite
could not see it because `testAccBuiltInFeedConfig` always names `space_id`;
`TestAccBuiltInFeedWithoutSpaceIdIsUpdatedInPlace` now writes the snippet's shape.

**The settings are written whole, and an omission is a write.** `expandBuiltInFeed` sends null for a
retention attribute the configuration leaves out, and Octopus stores null as "keep packages forever",
so adopting a space that already has a policy replaces it - with nothing in the plan saying so,
because the create writes what the config holds. Measured in a fresh space: its feed starts at
**90 days** (the licence's retention allowance, `CreateSpaceCommandHandlerV1.cs:233-236`), and
applying `resource "octopusdeploy_built_in_feed" { space_id = ... }` with no settings left it
`DeleteUnreleasedPackagesAfterDays: null`. The legacy default space is different again: its feed id is
`feeds-builtin` with null retention (`Script0168 - Spaces - MigrateConfigurationToFeed.cs:27`), while a
space created now gets `Feeds-####` and slug `octopus-server-built-in`.

**Bounds and refusals, measured through the API.** A retention period must be 1 to `int32`
(`The field DeleteUnreleasedPackagesAfterDays must be between 1 and 2147483647.` for 0 and -5); the
provider refuses both while planning, and everything above 730000 (see below). `PUT`
refuses a body with no `Name` (`The Name field is required.`), keeps the stored slug when the request
omits it (a rename leaves `octopus-server-built-in`), and will rename the built-in feed if another
client names one - the provider always writes back the name it read. `DELETE` answers
`The built-in feeds cannot be deleted.`, which is why `Delete` only forgets the resource. A `PUT`
against an id the space does not hold is a 404 `Resource is not found or it doesn't exist in the
current space context.`

**An Octopus quirk the provider does not defend against:** `POST /api/{space}/feeds` with
`FeedType: BuiltIn` answers **201** and creates a second built-in feed, even though no UI offers it,
and `GET …/feeds?feedType=BuiltIn` lists feeds by name, so an `aaa second built-in` sorts ahead of
`Octopus Server (built-in)`. Which one Octopus uses is described below.

**Retention limits are the licence's, and this instance has none.** `ModifyBuiltInFeedCommandHandler`
asks the licence checker before writing, and both schemes treat null (keep forever) as non-compliant
when the licence carries a retention limit (`RetentionUsageLimitCalculator.IsNonCompliant`: `null =>
true`, and `retentionDays == 0 || retentionDays > limit`), answering `Your license allows maximum
retention policies of … days.` (self-hosted) or `Your Octopus Cloud subscription allows …` (cloud).
The trial licence on the local server has no retention limit, so both refusals are quoted from
`SelfHostedRetentionLimitPolicy`/`OctopusCloudRetentionLimitPolicy` rather than measured. The flag
only gates cleanup: `BuiltInPackageRepositoryCleaner.BuildRetainer` returns null when the retention
period is null, so `delete_packages_associated_with_releases` does nothing on its own; with it off
Octopus protects every package a release or runbook snapshot references, with it on only those on the
dashboards (`ApplyRetentionPoliciesTaskController.cs:373-382`).

Three acceptance tests plus five unit tests green; running all three acceptance tests in one `go test`
invocation hits the local instance's burst limit (`Rate limit exceeded`, `l=100;rpm=1000`) inside
`NewTestSpace`, so they pass individually and in pairs.

### What Octopus does with the settings (adversarial test)

Measured on `0.0.0-local`, with real retention tasks.

* The retention task subtracts the period from the current date. From about 739,975 days (the year 1) it fails with `Value to add was out of range`, and
  the clean-up of packages, build information and events in that space stops. The provider allows 730,000.
* With two built-in feeds Octopus uses the one whose ID comes first as text, so `Feeds-1000` before `Feeds-999`, and any `Feeds-…` before
  `feeds-builtin`. The API lists them by name. `selectBuiltInFeed` follows the ID. Nothing can delete the second one, so never create one in the default space.
* `IsBuiltInRepoSyncEnabled` only matters about five minutes after a server node starts (`GetNextRunTime` answers `DateTimeOffset.MaxValue`).
* The period also decides when the build information of packages in the feed is deleted (`BuildInformationCleaner`).
* Octopus refuses the second of two overlapping writes to a feed, so `write` holds a lock.
* A Computed `name` that Octopus can change needs care with `UseStateForUnknown`: a rename between the plan and the apply ended in an inconsistent
  result. `plannedBuiltInFeedState` answers the planned name, and the next refresh reads the new one.
* `Config.builtInFeedClaims` finds two resources for one feed. It does not see other provider aliases or other Terraform runs.
* `Space.Feed` can be changed in the database of a test server to get IDs in another order. A Go program with `go-mssqldb` works; Azure SQL Edge has no `sqlcmd`.

## Octopus defects the provider works around

**Platform Hub Azure Subscription accounts need a certificate.** A space account created without
a certificate gets one generated, but a Platform Hub account cannot:
`CreatePlatformHubAccountCommandHandler` maps the request (`AzureSubscriptionDetailsMapper.CreateModel(details, existing: null)`)
*before* it calls `AzureSubscriptionCertificateHelpers.PopulateCertificateIfNeeded`, and the mapper
dereferences the null existing account when `CertificateBytes` has no content. The create fails with
`Object reference not set to an instance of an object.` whatever shape the certificate takes, and has
done since the API was added (`456ecac0`). Modify runs in the right order. So
`octopusdeploy_platform_hub_azure_subscription_account.certificate` is required. Worth reporting
upstream: swap the two calls, as `CreateAccountCommandHandler` already does for space accounts.

**Concurrent deletes of sibling entities deadlock.** Terraform deletes independent resources in
parallel, and SQL Server sometimes picks one of two concurrent deletes as a deadlock victim. Octopus
rolls that request back and answers `An exception has been raised that is likely due to a transient
failure. Please try again.` Seen so far on:

* `octopusdeploy_user_role`: two roles that a just-deleted team used. About one destroy in eight
  failed on the local server.
* `octopusdeploy_feature_flag`: two flags of the same project (`TestAccDataSourceFeatureFlagsPaging`).
* `octopusdeploy_approval_rule`: three rules of one space destroyed together, while validating the
  resource's example snippet. Its `Delete` now wraps the call in the retry; the eleven later
  create/destroy cycles were clean.

`errors.RetryOnTransientFailure` (`internal/errors/transient.go`, usable from both providers) retries
an operation only on that message, up to five times, a second apart. Use it for any other delete that
shows the same error, rather than another local copy. Measured on user roles: a 500 on
`UserRoles-56` followed by a 200 on the retry, and 21 back-to-back destroys with no failure. Worth
reporting upstream: `OctopusDbContext` has no `EnableRetryOnFailure`, so any request that loses a
deadlock fails outright.

**Retired feature toggles.** Octopus deletes a toggle once its feature is generally available, so a
check of `Config.FeatureToggleEnabled` for it turns false on every newer server. Scoped tenant
variables hit this: `CommonVariableScopingFeatureToggle` was removed in 2027.1.322
(`5f1214128de1`), and the tenant common/project variable resources then rejected every `scope`
block. Gate such features with `Config.FeatureToggleEnabledOrRetired(toggle, firstVersionWithoutIt)`.
It uses the toggle's value while the server lists the toggle, and the server version once it no
longer does.

**Platform Hub certificate timestamps.** Octopus returns `NotAfter`, `NotBefore` and `Archived` in UTC
from the create, but in the server's own time zone from a GET. The instant is the same, but the
string differs, so an import did not match. `platformHubCertificateTime` normalises all three to UTC
in Octopus's layout (`2006-01-02T15:04:05.000-07:00`, i.e. `+00:00`).

**Platform Hub version control settings outlive their tests.** No API returns Platform Hub to
"not version controlled": the PUT requires `Url`, and the version control resources' Delete only
removes state. Once a `TestAccPlatformHubVersionControl*` test has run, the server points at
`https://github.com/acme/hello-world.git`. From then on every Platform Hub certificate delete fails
with `Remote repository returned an error`, because the delete checks default-branch templates in
that repository. A fresh test container runs the certificate tests first (file order), so they
pass. A long-lived local server needs a fresh database before they can pass again.

**Feature toggles for a local server.** The test container sets the `OCTOPUS__FeatureToggles__*`
variables in `testing_container_test.go`. A source-built server needs the same variables in its
environment, or tests such as `TestAccOctopusDeployServiceAccountOIDCIdentityClaimConditions` fail
with `Claim conditions are not available on this Octopus Server yet`.

**A space cannot be deleted while one of its tasks runs.** `SpaceDeleter` refuses with
`Cannot delete a space which contains running tasks` while any task in the space is `Executing` or
`Cancelling`. Stopping the task queue, which the space resource's Delete does first, only keeps new
tasks from starting. Every space is open to the per-space scheduled jobs
(`QueueApplyRetentionPolicyTasksJob`, `QueueSynchronizeBuiltInPackageRepositoryIndexTasksJob`,
`QueueApplyAutomaticDeprovisioningRuleTasksJob`, `QueueHealthCheckTasksJob`). On a freshly started
test container they fire early, so any test that creates its own space could fail its destroy at
random (`TestAccOctopusDeployEnvironmentReplacement` did, on `Spaces-7`). `deleteSpaceWhenTasksFinish`
(`resource_space.go`) retries the delete every 5 seconds, for up to 5 minutes, only on that message,
and leaves the tasks alone, because the provider did not queue them. Measured by holding a health
check against an unreachable tentacle in a Terraform-managed space: the destroy was refused 26 times,
then the delete went through about 130 seconds later once the check finished. A task that runs past
the timeout still fails the destroy. Cancel it (`POST /api/{spaceId}/tasks/{taskId}/cancel`) and
destroy again.

**Server node `partialName` filter.** `GET /api/octopusservernodes?partialName=x` answers
`Parameter count mismatch.` for any value: the query filters correctly, but
`GetOctopusServerNodesRequestHandler` passes `request.PartialName` to `ToPaginatedCollection` as an
extra route argument for the page links. `octopusdeploy_server_nodes` lists every node and matches
`partial_name` itself (case-insensitive substring, as the SQL collation would). Worth reporting
upstream.

**An audit stream write that names no credential fails inside Octopus.** `PUT /api/audit-stream`
picks the destination from the first property its converter recognises
(`Octopus.Core/Serialization/Json/AuditStreamConfigurationConverter.cs`) and then dereferences the
rest of the object without checking it. A body naming `SplunkEndpoint` but no
`SplunkEventCollectorToken` property therefore answers 400 `Object reference not set to an instance
of an object.` under `Details.StreamConfigurationResource`, and a body that switches to
`SumoLogicEndpoint` with `{"HasValue": false}` - a credential named but given no new value - fails
the same way when the instance holds no Sumo Logic destination yet, from
`ModifyAuditStreamConfigurationCommandHandler.MapStreamConfiguration` reading
`SumoLogicEndpoint!.NewValue!`. Neither is a message a client can act on, so the provider always
names both properties, which is why `sumo_logic.endpoint` is Required and why the Splunk request
always names the token. While reading such a configuration back, note that Octopus reports the
Splunk token and the Sumo Logic URL as `{"HasValue": true}` whether or not one is stored
(`AuditStreamConfigurationExtensionMethods.cs:39`), unlike the OpenTelemetry secret, which it
reports honestly. Worth reporting upstream: a missing credential should be a validation failure, and
the Sumo Logic mapping should refuse a destination it cannot build. Measured on `2027.1.1061`.

## Server-wide settings: one engine, many resources

Most server-wide settings sections (authentication providers, integrations, retention, web portal,
MCP and so on) are served by one generic resource and data source, not one file per section:

* `octopusdeploy_framework/schemas/configuration_section.go` - the `ConfigurationSection` /
  `ConfigurationField` description types and the schema builders.
* `octopusdeploy_framework/schemas/configuration_sections.go` - the list of sections. Each entry
  becomes `octopusdeploy_<ResourceName>` as both a resource and a data source
  (`framework_provider.go` appends them in a loop). Its `Example` is the body of the example snippet.
* `octopusdeploy_framework/resource_configuration_section.go` - expand/flatten over
  `map[string]any`, driven by the field list.
* `octopusdeploy_framework/resource_configuration_section_test.go` - `testAccConfigurationSection`
  runs set → import → optional update → restore, checking both Terraform state and the raw API.

Adding a section is usually one entry in `configuration_sections.go` plus one test. Fields can be
drafted from `GET /api/configuration/{id}/metadata`, which lists every property's type, description
and options; check the names it produces by hand.

How Octopus behaves, all measured on the source-built server, and what the engine does about it:

* **A write replaces the whole section.** `PUT /api/configuration/{id}/values` deserialises the body
  into the section's full type, so a missing property is reset, and a missing required property is a
  500. The engine GETs the section, overlays the planned values, and PUTs all of it.
* **Secrets are `SensitiveValue`s.** `{"HasValue": true, "NewValue": null}` keeps the stored secret,
  `{"HasValue": false}` clears it, a `NewValue` sets it, and a GET never returns the content. Secret
  attributes are therefore Optional + Sensitive and not Computed: omitted means "keep", `""` means
  "clear", and import cannot read them (`ImportStateVerifyIgnore`).
* **An empty string is stored as null.** The engine sends `""` as null, and on read keeps a
  configured `""` when the server answers null, so a cleared field plans empty.
* **Some lists lose elements on the way in.** `authentication` drops blank entries from
  `TrustedRedirectUrls` as it saves them (`Where(x => !string.IsNullOrWhiteSpace(x))` in
  `AuthenticationConfigurationSettingsProvider.ModifyModel`), while keeping order and duplicates, so a
  configuration naming a blank entry ends with `Provider produced inconsistent result after apply …
  element 1 has vanished`. Such a field is declared `NoBlankItems` and the engine rejects a blank
  element while planning.
* **Some lists come back rewritten.** `authorization-server` lower-cases the ASCII letters of
  `AllowedRedirectUriIdnHosts` as it saves them (`AllowedRedirectUriIdnHost.Validate` lower-cases
  before checking that the host is in canonical IDNA form), so a configuration naming
  `["Tools.Example.com"]` ends with `Provider produced inconsistent result after apply …
  .allowed_redirect_uri_idn_hosts[0]: was cty.StringVal("Tools.Example.com"), but now
  cty.StringVal("tools.example.com")`. `redirectHostValidator` refuses
  that and the other values Octopus refuses while planning. See "Authorization server settings".
* **Connection lists carry server-assigned Ids.** ServiceNow, Jira Service Management and Azure DevOps
  connections have an `Id` Octopus uses to match them, and each holds secrets. The engine matches
  configured items to stored ones by a `Key` field (`connection_name`, or `base_url` for Azure DevOps),
  so an item keeps its Id and secrets when the list is reordered or grows. The list is written whole: an
  item left out of the configuration is removed and `[]` removes them all, while naming a key Octopus
  already holds adopts that item, secrets and all - a configuration naming only the key inherits the rest
  of what the server holds for it. Octopus accepts two items naming the same key and gives each an Id of
  its own, which the provider cannot match back to the configuration, so such an apply failed with
  `Provider produced inconsistent result after apply … .connections: inconsistent values for sensitive
  attribute`; the engine refuses a repeated key while planning (`configurationUniqueKey`).
* **Enum casing is the server's.** `webportal` `XFrameOptions` is answered as `Deny`, not `DENY`;
  sending another casing is accepted but read back differently, so such fields carry `OneOf`.
* **A setting a feature toggle overrides.** A `ConfigurationBool` can name a `DisabledByToggle` slug:
  while the server lists that toggle as enabled, the plan warns that a configured `true` does nothing
  (`warnAboutToggleDisabledSettings`; `machine_configuration.allow_sha1_certificates`, whose only
  consumer is the health-check level of a SHA1 Tentacle certificate, which
  `force-disable-tentacle-sha1-support` forces to the error level on Linux and Cloud servers). A
  toggle the server does not list, and toggles that could not be read, say nothing.
* **Sections outside `/api/configuration`** use `Path`/`WritePath`/`WriteMethod`:
  `performance_configuration` (`/api/performanceconfiguration`), `license`
  (`/api/licenses/licenses-current`, validated by the server: an unsigned licence is a 400), and
  `deprecations_configuration`, which reads `{X: {Enabled, LastEnabledAt}}` but writes a POST of
  `{X: bool?}` (`ReadSubField`, `WriteFieldsOnly`) and is hidden while the instance toggle
  `DeprecationsConfigurationFeatureToggle` is off. See "Deprecations settings".
* **Destroy leaves the settings in place.** There is nothing to delete and no single set of defaults
  to restore, so tests end with an explicit restore step and a `CheckDestroy` that checks it.

What the configuration leaves out is not written (measured on `0.0.0-local`, adversarial test of
`octopusdeploy_archive_limit_configuration`):

* With `UseStateForUnknown` the plan holds the old value of a setting that is left out. The engine used to write it, which undid a change
  made in Octopus after the refresh. `configurationManagedValues` now leaves it out of the write by looking at `req.Config`, and
  `configurationPlannedValues` answers it as planned, because core rejects anything else. The next refresh reads the real value.
* Octopus has no version check on a section, so `write` holds a lock per section. Two resources for one section, each with other settings,
  work in one provider. Two Terraform runs, or two provider aliases, are separate processes: one write can still be lost. In 8 of 8 measured
  cases the run that lost failed with an inconsistent result, and the next plan showed the difference.
* Octopus multiplies the archive limits by 2^30 without checking for overflow, so 17179869185 GB was stored as 1 GB. Give a `ConfigurationInt`
  a `Min` and `Max` when Octopus converts its unit.

Deliberately not implemented: `server-proxy` and `server-folders` (the API refuses writes: "Setting
the proxy configuration through the API is not supported"), Let's Encrypt (only enabled by a
`ConfigureLetsEncrypt` task, which this provider does not run), and Active Directory
(`authentication-directoryservices` exists only on Windows servers, so it could not be tested here).

`octopusdeploy_server_node` is separate, because nodes are a collection rather than a singleton.
Nodes register themselves, so the resource adopts a node by name (`RequiresReplace`), the PUT only
honours `MaxConcurrentTasks` and `IsInMaintenanceMode` (the name is ignored, nulls are left alone),
and destroy forgets the node rather than calling `DELETE`, which would only remove a registration a
running node re-creates. `IsInMaintenanceMode` is the per-node "Drain" switch, not the server-wide
maintenance mode.

Before running these tests against a long-lived server, snapshot the sections
(`GET /api/configuration/{id}/values` for each) and compare afterwards: every test restores what it
changed, and the comparison is how that was verified (zero sections differing after the full run).

## Built-in rate limiting policies: three instance-wide settings, adopted rather than created

Notes from validating `octopusdeploy_built_in_rate_limiting_policy` against `2027.1.1061`. The resource
looks like CRUD over a collection; it is a settings resource for three rows that always exist.

**Three rows, no slugs, one scope each.** Octopus keeps the policies in the `dbo.RateLimitingPolicy`
table, seeded by `Script0771SeedBuiltInRateLimitingPolicies` as `RateLimitingPolicies-1/2/3`
(`Unauthenticated requests`, `Authenticated requests`, `AI Agent requests`) and never more: the cache
builder throws `Multiple enabled rate-limiting policies found for scope '…'. Only one policy per scope
is currently supported` (`RateLimitingPolicyCacheRefresher.cs`). Nothing stores a slug, so the provider's
`anon`/`user`/`agent` are pseudo-slugs it maps onto `ScopeType` by listing the policies
(`findPolicyBySlug`). Import takes the slug, not the id: importing `RateLimitingPolicies-1` fails in the
read with `'RateLimitingPolicies-1' is not a known policy slug; valid values are: [anon user agent]`.

**Only three routes, and none of them create or delete.** `GET /api/ratelimitingpolicies`,
`GET /api/ratelimitingpolicies/{id}` and `PUT` to the same path exist; `POST` and `DELETE` answer **405**
on this build, so there is no API-level delete to wrap - `Delete` correctly only forgets state and warns.
Consequences measured through Terraform: an apply *adopts and overwrites* - pointing a new resource at a
policy writes the configured values straight over whatever the instance holds, with nothing in the plan
saying so - and a destroy leaves the last-applied settings in force.

**Applying it pins the policy.** Every modify ends in `policy.SetUserModified()`
(`ModifyRateLimitingPolicyCommandHandler`), and `RateLimitingPolicyCacheInitializer.Initialize` only
brings a built-in policy onto upgraded defaults while `IsUserModified` is false. Verified through
Terraform: managing the agent policy with values already identical to the server's moved
`IsUserModified` from 0 to 1. Worth stating on the page, because an author may expect defaults to follow
upgrades.

**Instance-wide, not space-wide.** The contracts are `ISystemScoped`, so `space_id` selects only the
space the provider talks to. Verified by creating a second space (`TaskQueueStopped: true`,
`SpaceManagersTeamMembers: ["Users-1"]` - a space cannot be created without managers:
`Please select either teams and/or users as managers of this space.`) and pointing the provider at it:
same `RateLimitingPolicies-1`, same values, and a change made through one space is visible from the other.

**Current defaults, and what gets enabled.** `RateLimitingPolicyCacheInitializer.GetDefaults` is
60 rpm / 200 burst for unauthenticated, 600 / 200 for authenticated human, 120 / 200 for agent, audit
mode off. The agent policy is enabled by default everywhere; the other two only when the oldest
installation record is at or past `2026.3.8070`, so an upgraded instance keeps them disabled. The earlier
seeds (`Script0771` per hour, `Script0783` converting the column to per minute) explain why an older
instance can hold values that look nothing like the current defaults.

**Refusals, measured.** Below 1 is refused by Octopus with `Requests per minute cannot be less than 1.`
and `Burst limit cannot be less than 1.` - the provider's `int64validator.AtLeast(1)` fires first, at
plan time (`Attribute requests_per_minute value must be at least 1, got: 0`). Renaming or re-scoping a
built-in is refused (`The name of a built-in rate limiting policy cannot be changed.`,
`The scope of a built-in rate limiting policy cannot be changed.`), which is what makes `name` and
`scope_type` Computed-only here. `Name` is required on every PUT (`The Name field is required.`) even
though it can never change, so the provider always writes back the name it read. An unknown id is a 404
`Resource is not found or it doesn't exist in the current space context.`

**One resource per policy.** Two resources naming the same slug race, and the loser gets the
optimistic-concurrency failure - the table carries a `DataVersion` row version:

```
Error: Failed to create rate limiting policy
Octopus API error: There was a problem with your request. [Modification
failed for 'RateLimitingPolicy' document with 'RateLimitingPolicies-1' Id
because submitted data was out of date. Refresh the document and try again.]
```

The provider cannot see that at plan time, so the page states one resource per slug rather than guarding.

**The limit is visible on the wire, and it lags.** Every response carries
`Octopus-RateLimit-Policy: l=<burst_limit>;rpm=<requests_per_minute>` for the policy matching the caller
(unauthenticated, human, agent), which is the cheapest way to confirm what a change did - and it lags:
after an apply the header kept the previous pair for a couple of requests, because the server refreshes
its in-memory copy off a rotated cache key out of the request pipeline
(`RotateCacheKeyForRateLimitingPolicies`, `RateLimitingPolicyCacheRefresher.TryRefresh`). The
`RateLimitingV2FeatureToggle` gates all three routes (404 when off); it is on by default on a released
server and no API writes it, so that requirement is quoted from the controllers, not measured.

**These tests dirty the instance, in a way that can throttle it.** The acceptance tests write real
limits into the human and unauthenticated policies and destroy does not undo them, so snapshot
`GET /api/ratelimitingpolicies?take=10` before testing and `PUT` the values back afterwards (`Name`,
`IsEnabled`, `ScopeType`, `RequestsPerMinute`, `BurstLimit`, `AuditMode` are all required on the PUT),
then read the `Octopus-RateLimit-Policy` header to confirm the enforcement cache caught up. A restore
that only writes the rows back through SQL leaves the cache serving the old limits until some later
policy change rotates the key.

### Limits that lock out the client (adversarial test)

Measured on `0.0.0-local` with enforced limits.

* The pacer of go-octopusdeploy keeps `burst / rpm` minutes in a `time.Duration`. Above 153,722,867 it overflows, and every request of Terraform and the
  Octopus CLI waits for centuries. The header is also sent in audit mode. `rateLimitingPolicyProblem` refuses such a pair.
* Terraform counts against the `user` policy. Before testing a strict limit, prepare the way back:
  `./Octopus.Server rate-limiting-policy --instance OctopusServer --policy=user --enabled=false`. It works while the API answers 429.
* Octopus only refreshes its cache when a request finds it older than 5 seconds, and that request still gets the old limits. Wait 6 seconds and send one
  request before measuring, also after a rescue. Otherwise the next Terraform run can read the old limits and hang.
* `Retry-After` is `6 * burst / rpm` seconds. The client gives up above 30.
* A wrong API key is answered with 401 before the limiter, without the rate limit headers.
* `restoreRateLimitingPolicies` puts the policies back after an acceptance test. Use it in every test that writes them.

## Certificate replacement, the archive Octopus keeps, and what the replace endpoint accepts

Notes from validating `octopusdeploy_certificate` against `2027.1.1061` (`http://localhost:8081`). It is
the one resource whose "update" is not an update: Octopus has a separate replace route, and that route
keeps what it displaced. Everything below was measured through `POST`/`PUT`/`GET` on that instance and
through `terraform apply`/`destroy` of the resource's snippet (a throwaway space, `Spaces-369`, created
for the run and deleted with it; every API fixture used for the probes was deleted and the space `Spaces-1`
was confirmed free of them afterwards).

**Octopus derives everything except the name, the notes and the scope from the certificate itself.** The
format is read out of the bytes, not from `certificate_data_format`: base64 of a DER file answers
`Der`, PEM text answers `Pem`, base64 of `openssl pkcs12 -export` answers `Pkcs12`, and a `PUT` naming
`CertificateDataFormat: "Pem"` over DER bytes still stores `Der`. `has_private_key` follows the same
route (true for a PEM bundle carrying a `PRIVATE KEY` block or a PKCS#12 archive, false for a bare
certificate). The identity fields are rendered by Octopus: `thumbprint` in upper-case SHA-1 hex
(`54BDEFAD72BF0D0CC39905D5EBDBED05735F5939`), `serial_number` in upper-case hex, `signature_algorithm_name`
as Octopus names it (`SHA-256withECDSA`), `version` 3, `not_before`/`not_after` in Octopus's own layout
(`2027-12-22T17:59:26.000+00:00`), `subject_alternative_names` rendered as `DNS Name=beta.example.com`,
`issuer_common_name` equal to the subject CN whenever `self_signed` is true, and only the *first*
organization of each distinguished name. `certificate_data` and `password` are never returned
(`{"HasValue": true, "NewValue": null}`), so an import reads the identity of a certificate and nothing of
the certificate, and the first apply afterwards writes the data back.

**What the certificate itself has to satisfy.** `Certificate data is required.` on create, `The
CertificateData field is required.` on replace, and anything unparseable is refused with `Unable to parse
certificate. Please check the certificate data and try again.` The subject common name is capped at 64:
`Common Name must not exceed 64 characters (RFC 5280). The provided value has 65 characters.` - 64 stores,
65 is refused, and the same check runs on the replace route. openssl will not even build a longer one
(`ASN1_mbstring_ncopy: string too long … maxsize=64`), so the 65 and 70 character certificates used to
measure this were made with Go's `x509.CreateCertificate`. `notes` is capped by
`The field Notes must be a string or array type with a maximum length of '10240'.`

**The name is hardly validated at all.** It is stored without trimming (`  padded name  ` round-trips
verbatim through a `GET`), it need not be unique (two certificates named the same were both created, and
two carrying the same certificate share one thumbprint, which Octopus also allows), `all` is refused
(`Name value cannot be "all"`), and a name of 201 characters produces no client-actionable message but a
500 out of SQL: `String or binary data would be truncated in table 'Octopus.Space.Certificate', column
'Name'. Truncated value: 'LLL…'`.

**Scope ids come back in Octopus's order, tags in the author's.** Writing `EnvironmentIds: [B, A]` and
`TenantIds: [T2, T1]` answers `[A, B]` and `[T1, T2]` - by number, lowest first - on the create response,
on every later `GET` and after further writes, while `TenantTags` in the same response came back exactly
as written. That is what makes `tenants` a set here (see the ordering audit). The refusals: an unknown
environment or tenant is `The following resources were not found: Environments-…`, a tag that is not
canonical is `'…' is not a valid tag. Tags must be in the form 'TagSetName/TagName' (for example
'Region/APAC').` and a canonical name the space does not hold is
``Unable to find matching tag from canonical tag name `…` ``. A certificate naming a tenant *or* a tenant
tag cannot be `Untenanted`: create answers `Tenanted` with no message, and a modify asking for
`Untenanted` on a certificate that already holds a wider mode is answered with that wider mode, so neither
shape reaches an empty plan. `Tenanted` naming neither is refused (`You must associate this item with
tenants to use Tenanted deployment mode. …`).

**The replace route takes strings, not the `SensitiveValue` objects the create route takes.**
`POST /api/{space}/certificates/{id}/replace` wants `{"CertificateData": "<base64>", "Password": "<text>"}`;
naming objects fails inside the server's JSON conversion - `Unexpected character encountered while parsing
value: {. Path 'CertificateData', line 1, position 21.` - and its body is base64-decoded straight into a
certificate. The create route base64-decodes PEM text for the client first
(`CertificateInputParser.GetCertificateData`), the replace route does not, so PEM text handed to it is
refused with a wrapped message whose tail names the real cause:

```
Could not parse certificate data. Possible causes: 1) The certificate format is not supported.
2) The password is incorrect. 3) The file is corrupt.  Error: Unable to parse certificate
'<name>' (id: Certificates-173): The input is not a valid Base-64 string as it contains a
non-base 64 character, more than two padding characters, or an illegal character among the
padding characters.
```

That was a provider defect, since fixed: `replaceableCertificateData`
(`octopusdeploy_framework/resource_certificate.go`) base64-encodes anything that is not already base64
before calling the route, and the same PEM bundle then replaces cleanly (`CertificateDataFormat` becomes
`Pem`, `HasPrivateKey` true). Base64 of something that is not a certificate is refused with the same
wrapper but `Error: … Could not determine certificate format. Error occurred during a cryptographic
operation.`

**The displaced certificate is kept, and a `DELETE` gives it back.** The body of a successful replace is the
certificate that was displaced: a second document whose id is `<id>-r-XXXXX` (`Certificates-171-r-WYP4C`)
with `Archived` set and `ReplacedBy` naming the one still held. It does not appear in
`GET /api/{space}/certificates` but reads fine by id. `DELETE` on the live certificate then *restores*
that archived copy under the live id (`Archived` set, `ReplacedBy` null). The resource therefore deletes the
copies first (see "Certificates: a delete that restores the old one"). A certificate that was never replaced
simply goes away (the following `GET` is a 404).

**A password can never be changed on its own.** For an encrypted PKCS#12 certificate, a replace naming a
password that does not open the *stored* archive is refused `Incorrect password (otherwise possible
corrupt file)`, and one naming no password is refused `Missing password (otherwise possible corrupt
file)`, while naming the password the stored archive uses succeeds. So `password` only changes in the same
apply as a `certificate_data` archive already encrypted to the new password.

`octopusdeploy_certificate` is Framework-only (`framework_provider.go:150`); the `octopusdeploy_certificates`
data source is SDK (`octopusdeploy/provider.go:18`) and still declares `tenants` and `environments` as
`TypeList` (`octopusdeploy/schema_utilities.go:167,391`), which is fine for a data source - there is no
configuration for the order to disagree with.

## Channel: rules are references into the deployment process

Notes from validating `octopusdeploy_channel` against `2027.1.1061` (`http://localhost:8081`). Nothing about a
channel is free text: a rule is a reference into the project's deployment process and Octopus resolves it in
both directions. The full round measured through Terraform: apply (five resources) → empty re-plan → in-place
`description` + `version_range` change, with the rule keeping the id Octopus generated → empty re-plan →
`terraform state rm` then `terraform import octopusdeploy_channel.<name> Channels-…` planning empty → destroy,
after which `GET …/channels/Channels-…` is 404.

**What every rule has to satisfy.** `Version rules must specify a package step` for a rule with no
`action_package`, `Channel version rule references step '…' which does not exist in the deployment process.`
for one naming a step the process does not have (case sensitive - `PLAIN STEP` is refused - though the action
**id** is accepted and answered back as the step name), and `Version rules must specify either a version-range
or a pre-release tag` when a rule gives neither `version_range` nor `tag`. A step may hold only one rule per
channel (`A deployment step can only be defined in one rule per channel`), and that restriction is keyed on the
step *plus package reference* pair: two rules over a step with named references are accepted when they name
different references. `version_range` is a NuGet range stored verbatim - `[1.0.0,2.0.0)`, `[1.0,2.0]` and a bare
`1.0.0` all store, `[bad` and `zzz` answer `Version specification syntax was invalid.`

**`package_reference` is the trap.** Octopus matches it against the step's named package references and, when
none matches, answers null rather than complaining. The rule then never applies, so the provider refuses it (see
"Channels: rules that never apply" below). On an `Octopus.TentaclePackage` step *any* value fails, because the server refuses named references for
primary-package-only step types at the process level (`This deployment step does not support named package
references` - `DeploymentActionValidator.cs:52` lists them: TransferPackage, TentaclePackage, IIS, WebApp,
AzureAppService, ServiceFabric, Docker run/compose, JavaArchive, Tomcat, WildFly, Nginx). A step of type
`Octopus.Script` given a `packages` map does round-trip them, and one rule may hold several `action_package`
blocks over different references, in order.

**Rule fields added later:** `versioning_strategy` (only empty, `SemVer` or `MostRecentlyPublished` -
`TagAggregate` is refused) and `version_tag_regex`. Only a rule with
`MostRecentlyPublished` needs neither a range nor a tag.

**Names and scope.** 1-200 characters (`'Name' must be between 1 and 200 characters. You entered 201 characters.`),
unique per project (`A channel with this name already exists for this project. Please choose a different name.`),
never `all` (`'Name' must not be equal to 'all'.`); the name is stored **verbatim on create** (`  padded  `
round-trips) but **trimmed by the first modify**, so a padded name only starts sitting in the plan once the
channel has been updated. The description is trimmed on every write and capped at 10240. `tenant_tags` must name
tags the space holds (`'…' is not a valid tag. Tags must be in the form 'TagSetName/TagName'`, or
`Unable to find matching tag from canonical tag name '…'`); the lookup ignores case but Octopus answers the tag
set's own spelling. The provider keeps the configured one. `custom_field_definitions` caps at ten
(`A maximum of 10 custom fields can be defined on a channel.`), which the schema already enforces.

**`is_default` is a destroy hazard**, which the provider now handles (see "Channels: rules that never apply"). Setting it demotes whichever channel of the project held the flag; Octopus
refuses to delete a channel while it holds it (`You cannot delete the default channel.`), which fails
`terraform destroy`; and clearing the flag does not hand it back, so the project ends up with **no** default
channel at all. The escape hatch for a stuck destroy is deleting the project - a project delete cascades its
channels, including the undeletable default one.

**Ephemeral channels.** `type = "EphemeralEnvironment"` requires `parent_environment_id` naming a parent
environment (an ordinary environment id is a bare 404), must not name a `lifecycle_id`
(`A lifecycle must not be provided for an Ephemeral Environment channel.`), and is limited to one per project
(`Ephemeral environment channels are limited to one per project.`). A parent environment is made by
`POST /api/{space}/parentEnvironments` with `Name` + `DeploymentEnvironmentId`, which returns a fresh
`Environments-####`; there is no resource for that here, but the `octopusdeploy_parent_environments` data source
does find those documents (it queries environments with `Type: ["Parent"]`), while a plain
`GET /api/{space}/environments` does not list them and `GET /api/{space}/parentEnvironments` is 405.
`ephemeral_environment_name_template` on a `Lifecycle` channel is discarded by the server on a create and
refused on an update. The provider refuses it while planning.

**Cheapest way to probe rule semantics:** `POST /api/{space}/channels/rule-test/v1` with `deploymentProcessId`,
`stepName`, `packageReference`, `versionRange` and `version` validates a rule without creating a channel, and
answers `SatisfiesVersionRange` / `SatisfiesPreReleaseTag` / `SatisfiesVersionTagRegex` plus an `Errors` array -
note it answers 200 with the errors in the body rather than a 400. `POST /api/{space}/channels` also works
(project id in the body) and ignores an `Id` naming an existing channel, creating a second one.

Octopus defects worth reporting upstream, all measured: an unmatched `PackageReference` and an
`EphemeralEnvironmentNameTemplate` on the wrong channel type are both silently dropped instead of refused; a name is trimmed on modify but not
on create; and `GET /{space}/parentEnvironments` has no collection route (405) although POST and DELETE exist.

Channel tests are green on that instance (`TestAccChannelBasic`, `TestAccChannelRuleRemoval`,
`TestAccChannelTenantTagRemoval`, and the four unit tests over the update request and the git-rule mapping).
`TestAccChannelGitReferenceRules` and `TestAccChannelGitResourceRules` skip unless `GIT_URL`, `GIT_USERNAME` and
`GIT_PASSWORD` (or `GIT_CREDENTIAL`) are set, so the git attributes are only verified through the refusals above;
`TestChannelResource_UpgradeFromSDK_ToPluginFramework` fails only because `registry.terraform.io` is unreachable
from this machine.

## Cloud region deployment targets: the endpoint style is `None`, and nothing runs on the target

Notes from validating `octopusdeploy_cloud_region_deployment_target` (SDK half,
`octopusdeploy/schema_cloud_region_deployment_target.go`) against `2027.1.1061` on `http://localhost:8081`. It
is the clearest case of the virtual-target family, and its wire shape is not what the Terraform type name
suggests.

**A cloud region target is `CommunicationStyle: "None"`, not `CloudRegion`.** The endpoint resource subclass
overrides the style to `None` (`Octopus.Core/Resources/Endpoints/CloudRegionEndpointResource.cs`) and
`CreateEndpointFromEndpointResource.GetEndpointMapper` maps `CommunicationStyle.None` to the CloudRegion mapper,
which is why `None` is in the deserialiser's valid list and `CloudRegion` is not: `Unable to determine type to
deserialize. CommunicationStyle `CloudRegion` does not map to a known type. Valid values: AwsEcsCluster,
Kubernetes, AzureServiceFabricCluster, AzureWebApp, None, KubernetesTentacle, TentaclePassive, OfflineDrop,
TentacleActive, Ssh, StepPackage`. go-octopusdeploy already sends `None` (`NewCloudRegionEndpoint` →
`newEndpoint("None")`), so the provider works; the deployment target type is `CloudRegion` internally
(`CloudRegionEndpoint.CloudRegionDeploymentTargetType`). `DefaultWorkerPoolId` is the endpoint's only field, the
endpoint validator is empty (`CloudRegionDeploymentTargetTypeProvider.CloudRegionEndpointValidator`), and
`SupportedAccountTypes` yields nothing - an `AccountId` named on the endpoint is dropped without a word.

**Nothing ever talks to it.** `Machine.IsInProcess` is true exactly for this type ("health-checks do not apply,
and packages do not need to be pushed"), `VirtualTargetHealthProvider.PerformHealthCheck` short-circuits to
`MachineStatus.Healthy` ("Health checks are not required for Cloud Regions"), `HealthCheckCore` excludes these
targets from health checks, `CloudRegionPackageContributor` skips the package step with `The machine … will not
be deployed to because it is a Cloud Region.`, `ContributeVariables` yields nothing, and
`TargetLimitUsageCalculator` lists the type among `UnlimitedTargetTypes`, so it is exempt from the licensed
target count. Measured through the API and through Terraform: a fresh target answers `HealthStatus: Healthy`,
`HasLatestCalamari: true`, `IsInProcess: true`, `StatusSummary: "This target is enabled."` and **no `Status` key
at all**, while `OperatingSystem`, `ShellName` and `ShellVersion` are each the string `Unknown`. Disabling it
gives `Unknown` / `This machine has been disabled.`. That stability is why this deployment target's import test
passes `ImportStateVerify` with no ignores, unlike the ECS and Azure web-app tests, which must ignore the health
fields a real health check moves.

**Two write semantics across the same machine differ.** A write that names no `DefaultWorkerPoolId` clears the
pool (measured: `WorkerPools-1` → `""` after a `PUT` omitting it; through Terraform, dropping the attribute
planned empty and left Octopus cleared), while a write that names no `MachinePolicyId` keeps the stored policy
(still `MachinePolicies-1` after an API `PUT`, and still `MachinePolicies-391` after a Terraform apply with the
attribute removed), and a write that omits `IsDisabled` resets it to `false`. So `machine_policy_id` cannot be
cleared from Terraform at all. The provider keeps `is_disabled` when the configuration leaves it out. `default_worker_pool_id` is
never validated - `WorkerPools-999999` stores - while `machine_policy_id` is (unknown id → `Resource is not
found or it doesn't exist in the current space context.`).

**The ordering rules of the SDK deployment-target family hold here too, measured again through Terraform**
(2026-12-22): `roles` come back alphabetically ignoring case from the create response and from every read
(`["zeta-role","beta-role","Development Team"]` → `[beta-role, Development Team, zeta-role]`), environment ids
by number, and tenant ids behave like the ECS environment ids - numeric from the create and from every read of
a never-modified target, but in the order the last modify sent afterwards (`[545,544]` sent on create →
`[544,545]`; the same write later → `[545,544]`). `tenant_tags` round-trips exactly as written. A configuration
with `roles = ["System Administrators","Development Team","beta-role"]` returned
`plan -detailed-exitcode` 2 with `~ roles` on both of two consecutive plans, and a padded name
(`"  CR probe D padded  "`, trimmed as Octopus maps the request) returned `~ name` on both - both silent and
permanent, as recorded for the other SDK targets. The `TargetTag` case defect reproduced here as well:
`["cr-CASE-role-…"]` after `["cr-case-role-…"]` was accepted and answered with the earlier spelling,
`["cr-case-role","CR-Case-Role"]` collapsed to one entry, and `["zeta-role","Alpha-role","beta-role"]` - with
`alpha-role` already a target tag in the space from earlier sessions - was refused outright with
`The instance of entity type 'TargetTag' cannot be tracked …`. Tags outlive the machines that used them, so a
space can carry the collision while holding no targets at all.

**The `endpoint` block is unusable on this resource, in both directions.** `getEndpointSchema()` validates
`communication_style` against nine values that omit `CloudRegion`, so
`endpoint { communication_style = "CloudRegion" }` fails while planning with
`expected communication_style to be one of ["AzureCloudService" "AzureWebApp" "Ftp" "Kubernetes" "None"
"OfflineDrop" "Ssh" "TentacleActive" "TentaclePassive"], got CloudRegion`; `None` is accepted, but
`expandCloudRegionDeploymentTarget` reads only the flat attributes, so the block is never sent - the target was
created with `DefaultWorkerPoolId: ""` while the block asked for `WorkerPools-1`, and every later plan carries
`~ endpoint { + default_worker_pool_id = "WorkerPools-1" }`. Same root cause as the note on the Azure Service
Fabric page: the list omits styles and the expand paths ignore the block.

Name rules measured: unique in the space (`A deployment target with this name already exists. Please choose a
different name. …`), 200 characters (`Display name length cannot be larger than 200.` at 201), never `all`
(`'Display name' must not be equal to 'all'.`), empty refused (`The Name field is required.` /
`Display name is required.`), and trimmed as it is stored. Empty `roles`/`environments` never reach Octopus
(`Not enough list items`, from `MinItems: 1`); the server's own texts are `Please select at least one
environment for this deployment target.` and `Please select or add at least one target tag (e.g. cluster, web,
database, ...) for this deployment target.` Tenanted participation is the usual pair: tenants or tenant tags
with `Untenanted` are silently rewritten to `Tenanted` (never converges), `Tenanted` naming neither is refused,
and a value outside the enum dies in JSON conversion.

Validation: 4 framework acceptance tests (`…Basic`, `…Update`, `…Minimal`, `…Import`) and both legacy tests
(`TestAccCloudRegionDeploymentTargetBasic`, `TestAccCloudRegionDeploymentTargetImportBasic`, which need
`TF_ACC=1 Skip_Legacy_Tests=1 TF_ACC_LOCAL=1`) green on the same instance; the snippet itself ran apply →
empty re-plan → in-place update → empty re-plan → import planning empty → destroy, with the space confirmed
free of every fixture afterwards. Regenerating docs changed only that page.

## Community step templates: one library copy per instance, ids local to it

Notes from validating `octopusdeploy_community_step_template` (and its data source) against
`2027.1.1061` on `http://localhost:8081`. The resource looks like CRUD over the community library; it is
an install/uninstall of one entry from a copy of that library that each instance holds.

**The library is a local store, refreshed from library.octopus.com.** `GET /api/communityactiontemplates`
reads documents in `dbo.CommunityActionTemplate`, which the scheduled
`SynchronizeCommunityActionTemplates` task fills by downloading `https://library.octopus.com/api/step-templates`
(`GetLatestCommunityTemplatesQuery`, `CommunityActionTemplateUpdater`). An instance with no egress therefore
holds **nothing** (`TotalResults: 0`), which was the state of this server at the time (it held 604 entries on
2026-12-25): the resource installs nothing, the data source returns an empty `steps`, and
`TestAccOctopusCommunityStepTemplate`'s `forceCommunityStepTemplateRefresh` reports
`Community step template refresh completed with:Failed`. Nothing is deleted by a failed sync - the task stops
before the synchroniser runs, and templates already installed in a space are protected anyway by
`GetUsedCommunityActionTemplateIds`.

**Ids are instance-local, and the library GUID is not one of them.** The sync allocates document ids as
`CommunityActionTemplates-<n>` (`CommunityActionTemplateId` is a `PrefixedNumericStringTinyType`) and keeps the
library GUID in the relational column `ExternalId`, which the API does not even return.
`POST /api/communityactiontemplates/{id}/installation/{spaceId}` loads the entry by document id, so the GUID
from a `library.octopus.com/step-templates/<guid>` address is not accepted - which is what the published
example used, and why it could never install. An id that resolves to no document is worse than a refusal:

```
POST /api/communityactiontemplates/04a74a00-967d-496a-a966-1acd17fededf/installation/Spaces-1 -> 500
{"ErrorMessage":"An exception was thrown while attempting to evaluate a LINQ query parameter expression.
 See the inner exception for more information. …\nObject reference not set to an instance of an object."}
```

`CommunityActionTemplateInstaller.Install` (`Octopus.Core/Features/CommunityActionTemplates/`) calls
`LoadAsync<CommunityActionTemplate>(id)`, ignores the null, and dereferences it in `IsAlreadyInstalled`.
Worth reporting upstream: it should be a 404, or a domain error naming the entry.

**Install semantics, measured.** A successful install is a 201 whose body is the created `ActionTemplate`, and
the space goes in the path (the route is system-scoped but the handler switches into that space - "DO NOT
COPY", per its own comment). One entry can be installed once per space: a second install answers
`'Print a greeting' is already installed.`, while different spaces each get their own copy (the check is
`Where(x => x.CommunityActionTemplateId == …)` over the space's action templates). Destroying the resource
deletes the installed action template, which Octopus allows.

**The installed step template is read-only, and upgrading it is a separate route.** `PUT
/api/{space}/actiontemplates/{id}` on a community-derived template is refused with
`Only custom templates can be directly updated`, which is why only `community_action_template_id`,
`space_id` and `version` can be configured. Bumping the library entry's
`Version` changes nothing installed: the version only moves when Octopus's own upgrade route `PUT
/api/communityactiontemplates/{id}/installation/{spaceId}` runs (measured: the installed template went 1 → 4
and Terraform absorbed the new `version` with no diff, when the configuration names none). The provider calls
that route when the configured `version` changes.

**Two provider defects found and fixed here.** Changing `space_id` planned an in-place update that the no-op
`Update` never performs, so the apply died with
`Provider produced inconsistent result after apply … .space_id: was cty.StringVal("Spaces-371"), but now
cty.StringVal("Spaces-1")`; `space_id` is now Optional+Computed with `UseStateForUnknown` then
`RequiresReplace`, which reinstalls the step template in the new space (measured through both Terraform and
`TestAccOctopusCommunityStepTemplateSpaceAndActionType`, whose plan check fails with `expected Replace, got
action(s): [update]` without the modifier). And the data source flattened `type` from
`CommunityActionTemplate.ActionType`, a field only ever *sent* by a client installing an entry - the server
answers the action type as `Type` (`Type = source.ActionType` in
`MapFromCommunityActionTemplateToCommunityActionTemplateResource`), so `steps[*].type` was an empty string for
every entry; it now reads `Type`.

**Data source filters are exact.** `id` is filtered server-side (`?ids=`), `name` is compared character for
character in the provider (`PRINT A GREETING` and the prefix `Print` return nothing), `website` must equal the
address Octopus holds for the entry, and filters combine. No match is not an error: `steps` comes back an
empty list, and `steps[0].id` then fails at plan with `Invalid index … the collection has no elements`. The
top-level `id` of the data source is only a filter - the read replaces it with
`"CommunityActionTemplates " + time.Now()` - so the value to install is `steps[*].id`.

**Seeding the library to test this offline.** There is no API that creates a library entry, so a fixture goes
straight into the database: `dbo.CommunityActionTemplate(Id, Name, ExternalId, JSON)`, where `JSON` is the
document's `JsonColumn` and `PropertyValue`s are serialized as **plain strings**, not `{"Value":…}` objects
(`PropertyValueConverter`; the `{"SensitiveValue":…}` form is for stored secrets). The install runs the same
validator as a custom step template (`ActionTemplateValidator`), so a seeded entry needs a control type on
every parameter (`Please select a control type for parameter 'Greeting'.`) and a non-empty
`Octopus.Action.Script.ScriptBody` for an inline script (`Please provide the script body to run.`) - an empty
body looks like a provider failure but is a validation refusal.

Validation: `TestAccOctopusCommunityStepTemplate` and the new
`TestAccOctopusCommunityStepTemplateSpaceAndActionType` green on that instance (the second asserts the
non-empty `steps.0.type`, which fails on the old flatten, and the replace on a space move, which fails on the
old schema); `TestAccDataSourceStepTemplates` and the step-template unit tests unaffected. Both snippets ran
apply → empty re-plan → destroy against the seeded entries, and the space move ran as a replacement with an
empty re-plan afterwards. Fixtures removed afterwards: both library rows deleted from the database
(`TotalResults` back to 0), every installed step template deleted, the probe space deleted
(`GET /api/spaces/Spaces-371` → 404). Regenerating docs changed only the two community step template pages.

## Dashboard configuration: one document per space per user, and which filters Octopus prunes

Notes from validating `octopusdeploy_dashboard_configuration` (and its data source) against
`2027.1.1061` on `http://localhost:8081`. `GET /api/{space}/dashboardconfiguration` and `PUT` to the same
path are the only routes, and the document is addressed by its space: the `DashboardConfigurations-N` id
Octopus allocates is never reported anywhere a client can read it from, so the resource's `id` and its
import id are the space id - `terraform import octopusdeploy_dashboard_configuration.<name> Spaces-378`
plans empty.

**It belongs to a user, not to the space.** Octopus keeps one configuration per space for each user who
filters that space's project dashboard, so this resource and data source only ever see the dashboard of
the principal the provider authenticates as. There is no second row to compare against and no way to read
another user's filters.

**A write replaces every filter, and an omission is a clear.** `PUT` names whole lists, so a filter left
out of the configuration is emptied in Octopus as well - measured through Terraform: dropping
`included_project_group_ids` and `included_environment_ids` left both `[]` in the document while the tag
filter survived. `HideInactiveProjects` is the one exception: a write naming no value for it leaves
whatever the space holds (a write naming only `ProjectLimit` kept `HideInactiveProjects: true`), which is
why the schema gives it a default and always sends one. A space that has never been filtered answers the
defaults - no filters, `ProjectLimit: null`, `HideInactiveProjects: false` - rather than a 404, so `Read`
cannot tell "unfiltered" from "just cleared".

**Octopus validates the tags and no IDs at all.** `IncludedProjectGroupIds`, `IncludedProjectIds`,
`IncludedEnvironmentIds` and `IncludedTenantIds` are stored verbatim, so `Environments-999999` and
`ProjectGroups-999999` both store and match nothing, which leaves the dashboard empty; an id from another space behaves
the same way, because the filter is a string in a document and never a lookup. Tag filters are resolved,
with two refusal texts: `'Tags-1' is not a valid tag. Tags must be in the form 'TagSetName/TagName' (for
example 'Region/APAC').` for anything not shaped like a canonical name, and ``Unable to find matching tag
from canonical tag name `pa-tagset/nobody` `` - the same message - for a well-formed name the space does
not hold, which includes a tag addressed by its own id (`TagSets-640/Tags-359`). The lookup ignores
casing but Octopus answers the tag set's spelling (`PA-TAGSET/apac` stored as `pa-tagset/APAC`), and it
does **not** check the scope of the tag: a Project tag named in `included_environment_tags` is accepted
and the dashboard then matches nothing. Repeats are collapsed server-side (`ProjectGroups-992` three
times came back once), so the provider refuses them.

**Only the environment and tenant IDs follow their entity's deletion.** Deleting an environment or a tenant
removes it from `IncludedEnvironmentIds` or `IncludedTenantIds`. A deleted tag is only hidden from the answer, and still
filters (see "Dashboard filters: what Octopus stores and does not report"). Deleting a project
or a project group leaves its id sitting in the configuration pointing at nothing. Measured through the
API (write five filters, delete all five fixtures, read back: `['ProjectGroups-993']` and `['Projects-908']`
kept, everything else pruned) and through Terraform, which is the part that bites: delete a
Terraform-managed environment out of band and the next plan reports the environment as deleted *and*
shows `~ included_environment_ids` on the dashboard configuration, while a dangling project group filter
is invisible because it still matches the state. The debris this leaves was already on the instance: the
default space's configuration was filtering on `ProjectGroups-795`, a group that no longer exists, from an
earlier validation of this snippet. Since then, destroying the resource clears the filters.

Validation: the snippet ran apply (five resources) → empty re-plan → in-place update → empty re-plan →
`state rm` and `terraform import … <space>` planning empty → destroy, in a throwaway space created with
`TaskQueueStopped: true` and deleted afterwards; note the create response and every read spell the field
`TaskQueueStopped`, not `IsTaskQueueStopped`. `TestAccDashboardConfigurationFilters`, `…Defaults`,
`…ClearsFilters`, `…ChangesSpace` and `…ValidatesFilters` are green, as are
`TestAccDataSourceDashboardConfiguration`, `…WithoutConfiguration` and the four unit tests. All five
acceptance tests in one `go test` invocation hit the instance burst limit (`Rate limit exceeded`) inside
`NewTestSpace`, and two spaces were left behind by the failed cleanups (deleted afterwards); run them
singly or in pairs.

The **data source snippet was broken as published**: it named `space_id = "Spaces-2"`, and a space the
instance does not have has no dashboard configuration either, so the read died with `Octopus API error:
Resource is not found or it doesn't exist in the current space context.` It now creates the space it
reads (`octopusdeploy_space` with `is_task_queue_stopped = true` and
`space_managers_team_members = ["Users-1"]`, a space cannot be created without managers: `Please select
either teams and/or users as managers of this space.`), and that version applied, re-planned empty and
destroyed with the space confirmed gone. Related oddity: `GET /api/Spaces-2` answers a space document for
a space that does not exist while `GET /api/Spaces-2/dashboardconfiguration` is a 404, so the existence
of a space cannot be probed from that pair.

## Deployment freezes: one document, three Terraform types

Notes from validating `octopusdeploy_deployment_freeze` against `2027.1.1061` on `http://localhost:8081`.

**The routes are system-scoped.** `GET`/`POST /api/deploymentfreezes` and `GET`/`PUT`/`DELETE
/api/deploymentfreezes/{id}` - a space prefix (`/api/Spaces-1/deploymentfreezes`) is a 404 - and the
collection refuses a query without `skip` (`The Skip field is required.`). The document holds `Name`,
`Start`, `End`, `ProjectEnvironmentScope`, `TenantProjectEnvironmentScope`, `RecurringSchedule`,
`OwnerId` (SwaggerIgnore) and `Description`.

**Two provider defects made the documented schema unusable, both fixed here.** The model and the
validator both declare `utc_offset_in_minutes` while `schemas/deployment_freeze.go` did not, so naming a
`recurring_schedule` at all failed with `mismatch between struct and object: Struct defines fields not
found in object: utc_offset_in_minutes`. And `mapToState` wrote Octopus's UTC rendering of `EndOnDate`
into state, so `end_on_date = "2031-06-30T23:59:59+10:00"` created the freeze and then died with
`.recurring_schedule.end_on_date: was cty.StringVal("2031-06-30T23:59:59+10:00"), but now
cty.StringVal("2031-06-30T13:59:59Z")`.

**Octopus stores the schedule's UTC offset and answers 0 for it.** `UserUtcOffsetInMinutes` reaches the
domain `UtcOffset` (`ToRecurringSchedule` → `ChangeUtcOffset`), but no `ToRecurringScheduleResource`
overload maps it back, so the create response and every `GET` answer 0 whatever was written. The offset
is not decorative - it is the calendar in which a weekly or monthly schedule names its day. The same
window of 22:00-23:00 UTC recurring on Sunday was answered with its next occurrence at
`2030-03-03T22:00:00.000+00:00` with offset 0 and `2030-03-02T22:00:00.000+10:00` with offset 600. The
schedule's own `StartDate`/`EndDate` are rendered in that frame, and the resource reads the offset from
there (see "Deployment freezes: a lost offset, and one freeze that blocks everything").
`octopusdeploy_project_deployment_freeze` declares the attribute as well but reads it
straight from the always-zero response, so a non-zero value there cannot survive an apply.

**The schedule becomes a cron expression, so the refusals are cron texts.** `unit` 0 or -1 → `There was
an error parsing '4/0' for the Day field … Steps = 0 is out of bounds for <Day> field`;
`date_of_month = "32"` → `Value for Day filter exceeded maximum value of 31`. An unknown `type` dies in
JSON conversion (`Unable to determine type to deserialize. Type \`OnceDaily\` does not map to a known
type. Valid values: Daily, Weekly, Monthly, Annually`) - the enum is Daily/Weekly/Monthly/Annually; the
names OnceDaily, DaysPerWeek and DaysPerMonth are the server's internal mapping methods and no client can
send them, yet the data-source description used to claim those were the values. `end_type =
AfterOccurrences` with no count answers the bare `Nullable object must have a value.`, and `end_type =
OnDate` with no date is accepted and then produces no occurrence at all; both are now refused while
planning. Missing `monthly_schedule_type` → `Please set a specific date of the month for the scheduled
trigger to execute`; an empty or unknown `days_of_week` → `Please select at least one day of the week to
schedule continuous trigger execution.` (an invented day is refused with exactly that message, not one
naming it).

**`days_of_week` is a single flags enum.** Written `[Thursday, Monday, Sunday]`, answered
`[Sunday, Monday, Thursday]`; `[Monday, Monday, Tuesday]` collapses to two. A `list` over it only works
when the author writes the canonical order, which is what `NewDaysOfWeekValidator` enforces (and it
rejects repeats, which are not strictly ascending) - without it the apply fails the way the
list-attribute ordering audit describes.

**The future-end rule applies only to a freeze with no schedule.** `CreateDeploymentFreezeCommandHandler`
calls `ValidatePeriod(clock)` only `if (command.RecurringSchedule == null)`, so `2020-01-01 →
2020-01-02` is refused with `The end date must be set in the future` while the same window carrying a
`Daily` schedule is created. `end <= start` is always `The end date must be after the start date`. Names
are not unique, are capped (`Name must be less than 200 characters.`), cannot be `all`
(`Name must not be called 'all'.`), empty gives `Please provide a display name.` plus a minimum-length
message, and are stored untrimmed - `  padded freeze name  ` round-trips through create and `PUT`.

**`PUT` writes the whole document except the description.** Omitting `RecurringSchedule` clears the
schedule, so removing the block from a configuration really clears it. Omitting `Description` keeps it
(`if (command.Description is not null)`), a blank one stores `""`, and any value is trimmed. Both create
and modify accept `Description`, but no freeze resource here exposes it, so a description set elsewhere
survives every apply and cannot be read. Scope refusals belong to the siblings: a freeze with an empty
scope blocks nothing (tried with a deployment), while an unknown project gives `One or more referenced projects do not
exist: "Projects-999999" provided for ProjectEnvironmentScope` and an empty environment list gives
`ProjectEnvironmentScope must contain the id of at least one environment for each project to freeze`.

Validation: the new `TestAccDeploymentFreezeRecurringSchedule` (offset derived from `start`, then written
explicitly, then `end_on_date` as the same instant in UTC, then a no-op plan, then the schedule removed,
with the document read back through the API) is green on that instance; the pre-existing freeze tests in
both `resource_deployment_freeze_test.go` and `datasource_deployment_freeze_test.go` are commented out and
remain so. The snippet ran apply (three freezes) → empty re-plan → in-place update of every schedule
field → empty re-plan → destroy, each step confirmed through `GET /api/deploymentfreezes/{id}`; every
fixture was deleted afterwards, leaving only two `repro-freeze-*` documents left by earlier sessions.

### `octopusdeploy_deployment_freeze_project`, measured through Terraform

The project scope is not a record: the resource reads the freeze, sets one key of
`freeze.ProjectEnvironmentScope` and `PUT`s the whole document, so its Terraform id is the pair joined by a
colon (`DeploymentFreezes-110:Projects-914`) and `Delete` only removes that key, leaving the freeze.

* **A scope entry must name at least one environment.** `environment_ids = []` is refused while planning
  (`Attribute environment_ids list must contain at least 1 elements, got: 0`), while *omitting* the
  attribute reaches Octopus and is refused there with `ProjectEnvironmentScope must contain the id of at
  least one environment for each project to freeze`. The published snippet claimed the opposite ("a scope
  that names no environments covers every environment of the project") and has been corrected: a
  freeze without any scope blocks nothing.
* **Ids are existence-checked, but the check crosses spaces** (`ProjectEnvironmentsExistQuery` with
  `CrossSpaces = true`): `Projects-999999` gives `One or more referenced projects do not exist:
  "Projects-999999" provided for ProjectEnvironmentScope` and `Environments-999999` the matching
  environments text, yet a project from `Spaces-273` and an environment from `Spaces-273` were both
  accepted into a freeze of `Spaces-1`, as was the mixed pair (project in one space, environment in
  another). Nothing checks that the project deploys to the environment - the server's own comment there is
  `// TODO: Check if project is connect to environment, maybe?` (`DeploymentFreeze.cs:181`).
* **Order round-trips as written** (`[1871, 1872]` written reversed came back `[1872, 1871]`), matching the
  ordering audit's "safe — JSON document" row, so the `list` is sound here.
* **One entry per (freeze, project) pair.** A freeze holds one key per project and several resources
  cooperate: two scopes on one freeze coexisted and re-planned empty, and renaming the freeze left both keys
  (`resource_deployment_freeze.go:150-151` writes back the scopes it read). Two resources naming the *same*
  pair share one key - the later apply wins, the first configuration then carries the missing environment in
  every plan, and destroying either clears the scope for both; the survivor re-adds it on its next apply
  rather than dropping from state, because a missing key reads back as an empty `environment_ids`.
* **`OwnerId` restricts the whole freeze to one project.** A freeze carrying an owner - what the UI's
  per-project Deployment Freezes setting creates - refuses any other key with `Invalid freeze scope. When
  creating a project freeze for project 'Projects-914', all scope definitions must reference only this
  project. Multi-project scopes are not allowed.` No resource here sets `OwnerId`, so freezes created
  through this provider take many scopes.
* **The scope write never disturbs the rest of the document**, and `Description` cannot be cleared from here
  because `deploymentfreezes.DeploymentFreeze` in go-octopusdeploy has no `Description` field at all, so the
  `PUT` omits it and `if (command.Description is not null)` keeps whatever the instance holds (measured: a
  description written through the API survived three scope applies).

This resource had no version guard, so the `2025.1` minimum its page already advertised was unenforced; its
`Configure` now calls `EnsureResourceCompatibilityByVersion`, as `octopusdeploy_deployment_freeze` does.
All of this was measured through the CLI and the API, before the changes described in "Freeze scopes: several writers of one document".
Import exists now, two resources for the same pair with other environments are refused, and `environment_ids` is required.

## Platform Hub Generic OIDC account subject keys

Validating `octopusdeploy_platform_hub_generic_oidc_account` showed that its example could converge while
Octopus stored an empty subject-key list. Octopus's Platform Hub wire document calls the field
`DeploymentSubjectKeys`, but go-octopusdeploy v2.124.2's `PlatformHubGenericOidcAccount` serializes and
converts `ExecutionSubjectKeys` instead. The resource now uses the direct Platform Hub account helpers with
local request/response types so create, read, update and import all use the field Octopus actually stores.
Its acceptance tests verify `execution_subject_keys` through the API and import verifies them without an
ignore. The self-contained example was validated through apply, an in-place update, an API-created import and
destroy on the live `0.0.0-local` instance.

## Tags: the ID is the identity, and a tag set is written whole

`octopusdeploy_tag` has no endpoint of its own: every write is a `PUT` of the whole tag set. Octopus matches
the tags in it by `Id`. A tag sent without one is a new tag, and the one it replaces is removed, which is
refused while anything uses it and needs view permission on everything that could. Measured on `2027.1.1061`
(issue #304).

* A computed attribute is unknown in an update plan, so `ID.ValueString()` on the plan is `""`. Take the ID
  from the tag Octopus holds.
* Look a tag up by ID first and by name only when no tag has that ID (`findTagIndex`). Matching either one in
  a single pass lets a rename overwrite the sibling that already has the new name.
* Do not put `UseStateForUnknown` on `canonical_tag_name`, as the issue suggests. The name contains the tag
  set's name, so renaming the tag set and editing the tag in one apply would end in `Provider produced
  inconsistent result after apply`.
* Octopus renumbers the sort order only when every tag in the set has 0.
* Without `sort_order`, tags get their position in the order they are created, and Terraform creates independent tags in any
  order. Use `depends_on` in a test that expects a certain position.

## Team members: `[]` empties the team, leaving `users` out does not manage it

Measured on `2027.1.1061` (issue #319). `PUT /api/teams/{id}` replaces the membership, and takes null as "no members".

* An Optional+Computed attribute the configuration leaves out is unknown in every update plan. Expanding that to
  null or `[]` empties the collection in Octopus when something unrelated changes. `octopusdeploy_team` reads the team and
  sends its current members back instead. Check for the same trap in any resource whose write replaces a collection.
* `UseStateForUnknown` is not a safe alternative for `users`: the Everyone team answers every user of the instance, so a
  user created in the same apply would end it in `Provider produced inconsistent result after apply`.
* `expandStringSet` returns nil for a set holding a null element, because `ElementsAs` fails and the error is dropped.

## Project templates: Octopus cannot tell an omitted value from an empty one

Measured on `2027.1.1061` (issue #247). Octopus answers `DisplaySettings: {}`, `Label: ""`, `HelpText: null` and
`DefaultValue: ""` whether a template leaves the value out or names it empty.

* An Optional attribute that is not Computed must end the apply as the configuration writes it: null stays null, `""`
  stays `""` and `{}` stays `{}`. Writing always-null or always-empty breaks one of the two shapes, so
  `matchTemplatesToConfiguration` takes the shape from the plan, or from the state on a read. It matches templates by
  name, not position, because removing or reordering `template` blocks moves the positions.
* `ElementsAs` into a `map[string]string` fails on a null value and the expand drops that error, so one null in
  `display_settings` sent an empty map to Octopus, losing even `Octopus.ControlType = "Sensitive"`.
  `noNullMapValuesValidator` refuses it while planning.
* Still broken: Octopus trims a template's `name` and `label`, so a padded value ends in `Provider produced inconsistent
  result after apply`.
* An acceptance test must not end on an `ExpectError` step with an invalid configuration: the final destroy uses the last
  configuration, fails on it, and leaves the fixtures behind.

## Project deployment settings: where they live, and what each endpoint does with an empty value

Measured on `2027.1.1061` (issue #300).

* A version controlled project keeps its templates, guided failure mode, skip flag, connectivity policy and versioning
  strategy in the repository. The state describes one branch, so it says nothing about another: compare a plan with
  what the target branch holds (`writeGitDeploymentSettings`), and plan omitted values as unknown when the location changes.
* `PUT /projects/{id}` keeps a template that is null or left out and clears it on `""`; go-octopusdeploy's `omitempty`
  drops `""`, hence `projectUpdateRequest`. For a version controlled project it refuses any template that is not null, even `""`.
* `PUT /projects/{id}/{gitRef}/deploymentsettings` replaces the document. Send back what Octopus answered with the changes
  applied, because the client does not model `ForcePackageDownload` or `FailTargetDiscovery`. Null clears a template; `""`
  leaves an empty attribute in the user's repository.
* Converting to a repository that already has OCL under the base path keeps the repository's values, not the project's.
* Still open: selecting a protected branch that holds other values than the configured ones moves the default branch
  before Octopus refuses the settings write.

## Templated steps: what the plan can know about the template

Measured on `2027.1.1061` (issue #343). `octopusdeploy_process_templated_step` and its child step share
`process_templated_step_plan.go`.

* `template_version` is unknown whenever the step template changes in the same apply. An unknown `Int32` reads as `0`, and
  `GET …/actiontemplates/{id}/versions/0` answers the first version rather than an error. Check `IsUnknown()` before
  loading anything while planning.
* Everything copied from the template (`type`, `packages`, `git_dependencies`, `template_properties`,
  `unmanaged_parameters`) follows its version, so `UseStateForUnknown` alone is wrong for it. `packages` and
  `git_dependencies` are planned as unknown only when an update is coming and the template differs from the state.
  Doing it without an update would never reach an empty plan.
* Octopus does not store an action or step property whose value is empty. `keepConfiguredEmptyValues` keeps the configured
  `""` or null, and still shows a value that was changed or removed in Octopus as drift.
* A step template can't be deleted while a step uses it. Removing a template from the configuration in the same apply that
  moves its steps to another one fails, so move the steps in an apply of their own first.

## Git triggers: what Octopus does with a write

Measured on `2027.1.1061` (issue #261).

* `client.ProjectTriggers.GetByID` and `DeleteByID` always use the provider's space. Use `triggers.GetById` and
  `triggers.DeleteById`, which take the space.
* `PUT` keeps the description when the request leaves it out, and go-octopusdeploy leaves out an empty one
  (`omitempty`). It also clears the `FormValues` of a runbook action, which the client does not know. Update every kind of
  trigger with `internal.UpdateProjectTrigger`, which handles both.
* `PUT` refuses to move a trigger to another project, so `project_id` and `space_id` replace the trigger.
* Octopus trims the name and the description. `keepUntrimmedValue` keeps the configured value when only the surrounding
  white space differs.
* A channel can have only one Git trigger. Two created at the same time can both pass that check, so a fixture that breaks
  the rule sometimes works.

## Scheduled, webhook and built-in triggers

Measured on `0.0.0-local` (issue #264).

* `getTriggerSpaceIDResourceSchema` and `getTriggerProjectIDResourceSchema` declare the two IDs for the Plugin Framework triggers.
  `importFromTriggerSpace`, `keepIDCase` and `keepEqualIDSet` (`trigger_state.go`) handle the rest of what they share.
* Octopus adds the days of a schedule up as flags, so Monday twice is Tuesday. Remove repeated days before sending them.
* `filters.WeekdayString` and the other parsers of the client answer the first value together with their error. Use `expandEnum`.
* A `DiffSuppressFunc` has no effect inside a `TypeSet` block, because any difference makes it another element. Keep the configured
  spelling in the state instead, as `setProjectScheduledTrigger` does.
* `continuous_daily_schedule` takes `OnceHourly` and `OnceEveryMinute` only. Octopus refuses `OnceDaily`.

## Step template parameters: one default, two attributes

Measured on `2027.1.1061` (issue #160). Octopus holds one `DefaultValue` for each parameter, either plain text or a secret.

* A `Sensitive` parameter bound to a variable holds the binding as plain text, so it belongs in `default_value`. The portal
  treats every value containing `#{` as bound (`isBound.ts`).
* An empty secret (`{"HasValue": false}`) means "keep the default" on an update, even when that default is plain text
  (`PropertyValueMapping.ToModel`). Send an empty plain value to clear it.
* `AttributeBuilder.Default` takes a Go value for strings, booleans and numbers. It ignores `stringdefault.StaticString(...)`
  and the like without an error, which leaves the attribute without a default.
* Octopus trims the template's name and description and a parameter's name and label, but not its help text or default.

## SDK v2 resources: spaces, IDs and nested blocks

Measured while fixing `octopusdeploy_external_feed_create_release_trigger` (issue #25).

* `client.ProjectTriggers.GetByID` and `DeleteByID` use the provider's space. Pass `d.Get("space_id")` to `triggers.GetById` and
  `triggers.DeleteById`; an empty value falls back to the provider's space.
* `space_id` must be Optional, Computed and ForceNew. Without Computed, leaving it out is a change on every plan.
* Octopus accepts IDs in any case and answers its own spelling. Give a ForceNew ID `suppressCaseDifference`, or a configuration that
  uses another case replaces the resource on every apply.
* A nested block whose values are all empty arrives as `nil` in the list from `d.Get`, so check the type assertion.
* When an update fails, SDK v2 writes the planned values to the state unless `d.Partial(true)` was called.
* Octopus keeps a feed trigger's packages as a set and ignores the case of the package reference, so a repeated package disappears.
* `octopusdeploy_project_deployment_target_trigger` (issue #262): Octopus keeps event groups and categories in a set ordered by enum
  value, and roles and environment IDs in sets that ignore case. `keepOrderOfEqualSet` keeps the configured list while the members are
  the same, which avoids turning a released list attribute into a set.
* A trigger `PUT` without `IsDisabled: true` enables the trigger. A resource with no attribute for it must read the trigger first and
  change only what it manages.
* `importProjectTrigger` handles `<space-id>:<trigger-id>` for the SDK trigger resources.
* `client.<Service>.Update` uses the provider's space as well, and for accounts it also runs the client library's own validation,
  which create does not (issue #45). Use the package function, such as `accounts.Update(client, account)`.
* `importFromSpace` handles `<space-id>:<id>` for any SDK resource with a `space_id`. Of the SDK accounts, only
  `octopusdeploy_aws_openid_connect_account`, `octopusdeploy_azure_openid_connect` and `octopusdeploy_azure_service_principal` use it; the others can still only be imported from the provider's space.
* The acceptance tests in `octopusdeploy/` that read through `octoClient` panic, because nothing sets it. Put acceptance tests for SDK
  resources in `octopusdeploy_framework/`.

## Variables: values that depend on the caller, and finding what was created

Measured on `0.0.0-local` (issue #303).

* `IsEditable` says whether the calling user can edit the variable, and Octopus ignores it in a request. Do not copy such a value into the
  state of a resource. Planning with a view-only API key shows them.
* A `Default` on an Optional+Computed attribute plans a change whenever the state holds something else. For a value that has no effect, use
  `UseStateForUnknown` and no default.
* A variable set is written whole. Change one only through `writeVariableSet` (see "Variable sets: overlapping writes" below).
  `variables.MatchesScopeStrict` only checks that the first scope covers the second, so call it both ways to test for equality.
* Octopus trims a variable's name but not its description, value or prompt label. It keeps scopes as sets, sorted and without duplicates, in
  the case they were written in, and accepts IDs that do not exist. Tenant tags are the exception: they must exist, and Octopus answers its own
  spelling. `MapFromVariableScopeKeepingShape` keeps what the author wrote.
* A variable cannot move to another owner. `owner_id` and `project_id` name the same thing, so `ModifyPlan` compares the owner rather than
  the attributes.
* A role with `LibraryVariableSetView` and without `VariableView` can still read an unscoped variable of a library variable set.

## Lifecycles: retention units, and phases matched by position

Measured on `0.0.0-local` (issue #111).

* Octopus answers `Unit: Items` for `Forever` and `Default` retention whatever it is sent, and `core.NewRetentionPeriod` drops the unit too.
  `keepConfiguredSpelling` puts back what the author wrote.
* The defaults of `release_retention_policy` and `tentacle_retention_policy` depend on each other, because a quantity of 0 and
  `should_keep_forever` mean the same. A static default cannot express that, so `RetentionWithoutStrategyDefaults` serves both the plan and
  the request.
* Phases are a block list, so Terraform matches them by position. Give an attribute of a phase a default, not `UseStateForUnknown`, or a phase
  inserted at the front takes the values of the phase that was there.
* `lifecycles.NewLifecycle` trims the name.
* Every lifecycle needs a phase that is not optional, and only one phase may leave out its environments.

## Failed reads: only a 404 from Octopus means the entity is gone

Measured on `0.0.0-local` (issue #263).

* Report every other failure and leave the state alone. `errors.ProcessApiErrorV2` does both, and `errors.IsNotFound` is the test on its own.
  `TestEveryResourceReportsAFailedRead` runs every Framework resource against eight kinds of failure, so a new resource is covered without a
  test of its own. If its read needs an ID in a certain form, add it to `readFailureAttributes`.
* go-octopusdeploy takes a failure without a body as success: a read answers an entity with no values, and a delete succeeds. A load balancer
  answers like that while Octopus restarts, and the old build then planned to destroy resources. `errors.NewErrorBodyHTTPClient` gives such a
  response a body. Both halves of the provider use it.
* Octopus deletes what belongs to a project, runbook, tenant or step together with it. A read that loads the parent first must also treat a
  missing parent as "gone", or the plan fails until the resource is removed from the state by hand. For processes,
  `handleProcessReadDiagnostics` does this.
* `parentEnvironments` answers 400 `The SpaceId field is required.` for a space that does not exist. The other endpoints answer 404.

## Entities that share a collection: check the type, and the constructor's error

Measured on `0.0.0-local` (issue #283).

* Accounts, Platform Hub accounts and worker pools each hold every type in one collection, so a read by ID can answer any of them. Use
  `internal.AsAccount`, `internal.AsPlatformHubAccount` or `internal.AsWorkerPool` instead of a type assertion. Feeds use
  `internal.AsFeed` (#282), and deployment targets and workers `internal.AsEndpoint` (#286).
* `TestReadReportsAnEntityOfAnotherType` and `TestEveryAccountResourceReportsAnotherAccountType` cover every such resource, and fail when a
  new one is not in their list.
* The client's constructors, such as `accounts.NewTokenAccount`, answer nil for a blank name or secret. Return the error from the expand
  function; dropping it crashes the provider on the next line.
* Start the update of an SDK v2 resource with `d.Partial(true)`. Without it a refused update stores the planned secret in the state, and
  nothing ever writes it to Octopus.
* In `octopusdeploy_generic_oidc_account`, `audience`, `execution_subject_keys` and `custom_claims` are not computed, so the flatten keeps
  null or empty as the author wrote it.

## Feeds: what the client and Octopus do with the values

Measured on `0.0.0-local` (issue #282). The 14 feed resources share `feed_state.go` and `schemas/feed_attributes.go`. A new one has to be
added to `feedFixtures` in `resource_feed_failures_test.go`, which then covers it.

* `NpmFeed` and `PyPiFeed` in go-octopusdeploy declare a `Username` and `Password` that hide the embedded ones. Create sends the outer pair
  and update the embedded pair, so set both, and read with `GetUsername()`.
* Changing the URI of a Docker, Azure or Google registry makes Octopus clear `ApiVersion`, so the update is sent
  again. Octopus also stores the version it detects when none is configured, so a read ignores that one when it is `v1` or `v2`.
* S3 feeds have no username or password in Octopus. The two attributes do nothing and only keep what is configured.
* The client's response conversion runs the constructors again, so it can refuse a feed Octopus has just created. Check such rules before
  the request, or the feed is left behind.
* Octopus drops `oidc_authentication` from an Azure or Google registry with a username, and from an AWS registry with an access key.
* `package_acquisition_location_options` is fixed for each type of feed. `fixedAcquisitionLocationsValidator` refuses any other value for the
  Artifactory Generic and AWS registries. For the others it still ends in `Provider produced inconsistent result after apply`.
* A download backoff of 0 is imported as 10, because the client also answers 0 for servers that do not send it.

## Deployment targets and workers: endpoints, blocks and what can be missing

Measured on `0.0.0-local` (issue #286).

* All deployment targets share one collection, and so do all workers. Read the endpoint of an SDK target with
  `deploymentTargetEndpoint`. The client leaves the endpoint nil for a communication style it does not know, and the authentication of a
  Kubernetes target nil when Octopus answers none. A new resource has to be added to `endpointResources` in `endpoint_test.go`.
* SDK v2 passes nil for a block whose values are all empty, such as `authentication {}`. Read a block with `firstBlock` and `blockValue`.
* Do not make blocks that exclude each other Computed. Removing one block and adding another is then not planned, because the state keeps the
  removed one. The read has to clear the blocks that are not in use.
* A plan check can change Octopus between the plan and the apply (`betweenPlanAndApply`). It is the only way for an acceptance test to
  reach a delete of something that is already gone.
* Give `util.SplitCompositeId` the names of the parts. It refuses an import ID with parts that are missing, empty or left over.
* A version controlled project has no `VersioningStrategy` in the database, so `octopusdeploy_project_versioning_strategy` refuses it. The
  `versioning_strategy` of `octopusdeploy_project` writes to the repository.
* A validator must skip unknown values. Terraform validates again during the apply, when they are known.

## Values that never reach Octopus, or are removed by an update

Measured on `0.0.0-local` (issue #277).

* An Optional and Computed attribute without a default is unknown in every update plan when the configuration leaves it out. Octopus
  replaces the whole document, so send back the value it holds: from the entity the update has read, or with `keepUnmanagedList` from the state.
  `TestAccUpdateKeepsWhatTheConfigurationLeavesOut` covers eight resources; add a new one to its list.
* Write SDK v2 state with `setAttributes`, or check the error of `d.Set`. A failed write is only logged, and panics when `TF_ACC` is set.
  Call `d.SetId` before it in a create, so a failed write does not lose the entity.
* `util.StringElements` reads a list or set of strings and survives a null element. Pair it with `noNullElementsValidator` or
  `noNullListElementsValidator`, because Octopus cannot store the null.
* Use `ignoreConfiguredValues` for an SDK attribute that Octopus reports and never reads. Removing it from the schema would break configurations.
* `allow_deployments_to_no_targets` and `discrete_channel_release` of `octopusdeploy_project` are old names for other attributes.
  `resource_project_deprecated_attributes.go` keeps both names equal. The first changes only its own value in the connectivity policy.
* Octopus has no step package ID on a step template. `step_package_id` is kept for old configurations and does nothing.
* Octopus accepts an empty slug and answers one of its own, so `GetSlugResourceSchema` refuses it while planning.
* A tag assigned outside Terraform has no edge in the graph. Now that updates keep it, destroying its tag set fails until it is unassigned.

## Service account OIDC identities: two IDs, and an issuer Octopus rewrites

Measured on `0.0.0-local` (issue #326).

* The routes have no space, and an identity is only found together with its service account. The import ID is
  `<service-account-id>:<identity-id>`.
* Octopus stores the issuer as a .NET `Uri` and answers it rewritten. `isSameOIDCIssuer` keeps what the author wrote when both mean the same.
* An import has only the IDs in its state. `Read` uses the missing name to tell it from a refresh, and then takes the service account ID as
  Octopus writes it instead of keeping the case it was typed in.
* `claim_conditions` needs `UseStateForUnknown`: without it, leaving the attribute out while Octopus holds conditions is a change in every plan.
  An update then has to answer the planned conditions, even when Octopus holds newer ones. The next refresh reads those.
* Save the entity in the state before the read that follows a create. If that read fails, the entity is otherwise lost.

## Crashes and half-finished creates

Measured on `0.0.0-local` (issue #275).

* SDK v2 passes an empty string in a list as nil. Use `expandArray`, and never assert the type of an element without checking it.
* `listvalidator.SizeAtLeast` skips a block that is left out. A required block of the Framework half also needs `listvalidator.IsRequired()`.
* The client holds addresses as `*url.URL` and drops the parse error, so an address it cannot parse crashes when the request is written. Put
  `parsableURLValidator` (Framework) or `validateParsableURL` (SDK v2) on every such attribute, and create SSH endpoints with
  `internal.NewSSHEndpoint`. In an SDK v2 schema use `ValidateDiagFunc`: data sources share the schema, and `setDataSchema` clears only that one.
* Octopus stores an SSH port above 65535 and a host with a space. It answers the first as invalid JSON, for the whole list of workers, and the
  second with a URI the client cannot read.
* Call `recordCreatedEntity` right after the request that creates an entity when another request follows. If the read or delete needs a parent ID,
  store that as well. Add the resource to `TestAccCreatedEntityStaysInTheStateWhenTheCreateFails`.
* `projects.DeleteByID` does not fall back to the provider's space, unlike most functions of the client. Pass the space Octopus answered.

## Secrets: step template parameters and data sources

Measured on `0.0.0-local` (issue #273).

* A step property is a secret only when it is sent as one. Octopus does not look at the control type of the template parameter, and stores a plain
  value as it is. A value containing `#{` stays plain text, as in the portal. `newTemplateParameterValue` decides.
* `{"HasValue": true}` without a value keeps the stored secret. When the property is left out, Octopus fills in the secret default of the
  template, but only when the step uses the latest version. `useTemplateSecretDefaults` relies on that.
* `readConfiguredParameter` leaves a parameter out of the state when Octopus holds a secret as plain text, so that the next plan writes it again.
* Terraform cannot mask one entry of a map, nor one attribute in the computed list of an SDK data source. Mark the whole map as sensitive, and do
  not answer the secret from a data source (`flattenEndpointWithoutSecrets`).
* Never log an entity with `%#v`. It hides values behind a nested pointer, but prints a secret in a plain string field, such as `Variable.Value`.

## Variable sets: overlapping writes

Measured on `0.0.0-local` (issue #29).

* Octopus checks the version of a variable set when it reads the set, not when it saves it (`VariableSetEntityTypeConfiguration` turns the
  concurrency token off). A write based on an older version is refused with a 400. Two writes handled at the same moment both succeed, get the
  same version, and the last one removes the other. Octopus also writes the set itself when an environment, channel, runbook or target is deleted.
* `writeVariableSet` repeats a refused write, and reads the set again after 0.5 seconds to see whether the change is still there. When another
  client changed the set it looks again 2.5 seconds later: with eight clients that never pause, a change disappeared up to 0.9 seconds after its write.
  `internal.Mutex` is not held while it waits, so 40 variables take about 6 seconds with the default parallelism.
* Octopus keeps the ID a client gives a new variable. The provider chooses it, because "the variable that was not there before" can be that of another
  client.
* Judge a write by the answer to the `PUT`. `variables.Update` drops that answer and reads the set again, which can already hold another write.
* A lost secret cannot be seen, because Octopus never returns it. It is written again, up to three times, when another client changed the set. Two
  clients that change only secrets at the same moment are not detected, and nothing here protects a change made in the portal: that needs a fix in Octopus.
* Tenant variables do not have this problem: six overlapping writes to one tenant were all kept.

## Building objects: `util.ObjectValue`, never `types.ObjectValueMust`

Measured on `0.0.0-local` (issue #245).

* `types.ObjectValueMust` crashes the provider when the values and the declared attributes differ. After a create, the entity is then in Octopus and
  not in the state. `util.ObjectValue` uses null for an attribute that is missing or has the wrong type, and logs a `[WARN]` that names it. For a
  value the configuration sets, Terraform then reports an inconsistent result and keeps the entity in the state.
* A computed attribute has no such check, so there the log is the only sign. That is why the tests require the log to stay empty.
  `TestEveryObjectIsBuiltWithoutPanicking` refuses `ObjectValueMust`, and a new mapper that is not in `objectMappers` (`object_value_mappers_test.go`).
  `objectMappers` calls each mapper with an empty and with a filled answer. A mapper that switches on a type also needs its kinds listed.
* Do not answer an unknown object for a mistake, as `types.ObjectValue` does. A create reports it, but in a refresh OpenTofu only prints
  `Failed to marshal plan to json: value is not known`.
* `types.ListValueMust`, `SetValueMust` and `MapValueMust` still panic for an element of another type or a nil element. The same tests cover the
  ones inside a mapper.
* `GET /api/deploymentfreezes` refuses a request without `skip` or `take`, and the client leaves out a `take` of 0.
* The acceptance tests of the rate limiting policies and of Platform Hub version control change the server for good. Skip them in a full run, or read
  the old values back from `GET /api/events?documentTypes=RateLimitingPolicies`.

## Project icons, and Optional and Computed nested objects

Measured on `0.0.0-local` (issue #117).

* `PUT /projects/{id}` ignores `Icon`. `POST /projects/{id}/logo/icon` writes it, deletes an uploaded logo, and refuses an unknown ID (case-sensitive) or
  a color that is not `#` and six digits. `Icon` is null for a project with an uploaded logo. A new project gets `rocket` on `#1A77CA`.
* go-octopusdeploy drops `Icon`. Read projects for the state with `getProject` and `queryProjects`, which keep it. A type that embeds `projects.Project`
  needs its own `UnmarshalJSON`, or the one of the project hides its other fields.
* Do not put `Required` attributes in an Optional and Computed `SingleNestedAttribute`. Terraform then takes a left-out object for a removed one and plans
  an update every time, which appears as another computed attribute being `(known after apply)`. Make them Optional and Computed, and check them with an
  object validator (`projectIconValidator`).
* With `UseStateForUnknown`, the plan of a left-out attribute is the value in the state. When a value has a request of its own, decide from `req.Config`
  whether to send it, and answer the planned value.

## Requests to the wrong space: two guards

Measured on `0.0.0-local` (issue #265).

* `client.<Service>.GetByID` and similar methods use the space of the provider. It works until an entity is in another space. Use the function of the
  package that takes a space ID. `TestNoCallIsBoundToTheSpaceOfTheProvider` finds such calls by type. Add one that is right to `callsOfAnySpace`,
  with the reason.
* `TestEveryRequestGoesToTheSpaceOfTheResource` runs every resource and data source against a fake Octopus and checks the paths. It also finds an empty space ID
  and `client.GetSpaceID()`. A new resource is covered by itself. When it needs a special value, add it to `spaceRequestValues`.
* Neither runs on a pull request, because no workflow runs `go test` there.
* An Optional and Computed space ID without `UseStateForUnknown` is unknown in an update. Take it from the state (`resource_tag.go`).
* The same goes for a slug: Octopus refuses the update of a feature flag that has none.
* A nested list with `Required` attributes that is Optional and Computed is planned as removed when the configuration leaves it out. `ModifyPlan` of
  `octopusdeploy_insights_report` puts back what the state holds, except the tenants of a report that becomes untenanted.
* A model field for an attribute that can be unknown must be a `types.List`. A Go slice ends in `Value Conversion Error`.

## Script modules: a library variable set with two variables

Measured on `0.0.0-local` (issue #341).

* A script module is a library variable set with `ContentType: ScriptModule`. The script and its language are the variables
  `Octopus.Script.Module[<name>]` and `Octopus.Script.Module.Language[<name>]`, so creating or renaming one takes two writes.
* `scriptmodules.Add` and `Update` do not say which write failed, and `Update` skips a variable that is missing. The provider sends the requests
  itself, and stores the script with `writeVariableSet`.
* Library variable sets and script modules share a collection. Check `ContentType` when reading one by ID.
* Octopus ignores case and surrounding white space when it compares names, across both kinds. It trims the name of the module but not the name
  inside the brackets, so take that from the answer to the first write.

## Projects from a Platform Hub project template

Measured on `0.0.0-local` (issue #311). `resource_project_project_template.go` holds all of it.

* go-octopusdeploy does not know `ProjectTemplateDetails`, so the provider sends and reads it itself (`projectUpdateRequest`, `projectDocument`).
  Octopus keeps the link when a `PUT` leaves it out. It never removes a link, and refuses another slug.
* The values are written with `PUT /projects/{id}/template/parameters`, which replaces all of them. Octopus refuses a missing required value, a
  name the version does not define, and a value of another type. `mergeProjectTemplateValues` sends back what the configuration does not name.
* A plain value for a sensitive parameter is stored as plain text without an error, so the provider refuses it unless it contains `#{`.
* The template decides `TenantedDeploymentMode`, and Octopus ignores the one in the request. When the template manages the channels and
  lifecycles, `LifecycleId` is a slug from the template and the one in the request is ignored. The first update to a version that no longer
  manages them picks a lifecycle itself, so it needs a second `PUT`.
* A new project can only use the latest version. A project can't move to an older one.
* A version controlled project keeps the values in `templated_project_values.ocl`, and refuses secrets there. A project that holds a secret
  cannot be converted.
* A project with values is not empty, so Octopus refuses to connect it to a repository that already holds a configuration. The create then starts
  again without the values. It writes them first otherwise, so that a refused value leaves nothing in the repository.
* Once a template is no longer shared, its values cannot be read and Octopus refuses every update. A refresh gives a warning and keeps the state.
* Platform Hub works without a network: point it at `git http-backend`, as `newTestProjectTemplate` does. A template needs a step with a worker
  pool parameter before it can be published, and a managed one also an `Environments` parameter, a lifecycle and a channel. Two writes to Platform
  Hub at the same time can fail with a 404. The acceptance tests skip when they could not put the Platform Hub settings back.
* The default branch of a new version controlled project cannot be protected, with or without a template: the conversion has to commit to it.
* Octopus 2027.0.13668 matches the slug case-sensitively, so `updateProject` must not send a slug that only differs in case from the one held.
* On 2027.0.13668 managed lifecycles need the toggle `project-template-lifecycles`, and with it on Octopus refuses to publish any template without an
  `Environments` parameter. No set of toggles passes every template test there, so `TestAccProjectTemplateManagesLifecycles` skips while the server lists the toggle as disabled.

## Dependencies: scanners, and the container libraries of the tests

Measured on 2026-12-24 (issue #281).

* `github.com/docker/docker` has open advisories and gets no fixed version. Its client moved to `github.com/moby/moby/client`, which
  `testcontainers-go` uses since v0.42.0. `internal/dependencies_test.go` fails when the old module comes back.
* The `exclude` in `go.mod` is there because `OctopusTerraformTestFramework` v2.0.3 names the module without using it. Remove it when a release of the
  framework no longer does. `go install <module>@<version>` refuses a module with an `exclude`; building from a checkout and the released binaries are not affected.
* Only `golang.org/x/crypto`, `exp`, `net`, `sys` and `text` of the updated modules are in the provider binary. Compare `go version -m` of two builds to see what
  an update changes for users.
* Set `OCTOTESTIMAGEURL`, `OCTOTESTVERSION` and `OCTO_MSSQLTAG` to test the container path with other images. The real ones do not run on arm64.

## Approval rules: hidden rules, deletes and values that are left out

Measured on `0.0.0-local` (adversarial test of `octopusdeploy_approval_rule`).

* A 404 does not mean that the rule is gone. Octopus also answers it for every rule while Octopus Approvals is disabled, and for a rule with version 2 scopes.
  `findHiddenApprovalRule` tells them apart. `Read` then keeps the state and gives a warning. An error would block the apply that enables approvals again.
* `GET …/approvalrules/{id}/v2` answers 404 for a rule with version 1 scopes, so the provider cannot use it to see whether a rule has more than one approval group.
* Of 30 concurrent deletes, 2 to 9 succeed and the others deadlock, and `RetryOnTransientFailure` alone runs out. `Delete` holds a lock, so one provider sends one at a time.
  Concurrent creates and updates did not deadlock.
* The approvers and scopes default to an empty set, unlike the `users` of a team. An approver that is no longer in the configuration must not be able to approve.
* Octopus can hold the same scope twice, or a tag twice in one scope. The framework refuses a set with repeated elements, so remove them before building one.

## Argo CD gateways: an empty scope means everything

Measured on `0.0.0-local` (adversarial test of `octopusdeploy_argocd_gateway`).

* A gateway without environments can deploy to every environment, and one without tenants serves every tenant (read from `ArgoCDApplicationRepository`, not tried with a deployment). Octopus
  removes a deleted environment from the gateway, so deleting the last one opens it. That is why `environment_ids` has no empty default, and why the
  provider warns when a scope becomes empty and refuses a replacement that would lose it.
* The credential belongs to the client ID (`dbo.GrpcClient`), not to the gateway, and is shared by all spaces. It goes away with the last gateway. Take
  `lockArgoCDGatewayClient` around every registration and removal.
* Nothing in the API says whether Octopus knows a client ID. `Create` therefore registers with `PreserveAuthenticationToken: true` first. An answer without a
  token means that the client existed, and only then a second registration replaces the token.
* The modify endpoint has no tenants. Registering again removes the old gateway in the same request and gives a new ID, so `Update` does that when the token
  must be preserved. `ModifyPlan` then plans `id` as unknown.
* The environments and tenants accept a slug and answer an ID, so slugs are refused while planning.
* `webURLValidator` is for addresses the portal shows as a link. Octopus accepts any absolute URI, including `javascript:`.

## Artifactory Generic feeds: addresses, layouts and passwords

Measured on `0.0.0-local` with a mock Artifactory (adversarial test of `octopusdeploy_artifactory_generic_feed`).

* Octopus appends `/artifactory/api/search/aql` to the text of `feed_uri`, so the URI must not end in `/artifactory` or have a query. It ignores a user name in the URI.
* Octopus sends credentials only when the password is not blank. A username alone means anonymous access. A password alone is sent with an empty username.
* A layout needs the named groups `module` and `baseRev`, and the file name has to contain the `module`. Octopus answers without versions otherwise, not with an error.
* Octopus trims `feed_uri` only. Compare the other values of this feed with `feedExactString`, not `feedOptionalString`.
* `feedStoredPassword` shows a password that was removed in Octopus. `feedPasswordUpdate` keeps one that Terraform does not know, and `checkUnnamedPassword` refuses to send that one to another server. The other feeds do not use these yet, so
  an update after an import should still remove their password (read from the code, not tested).
* Octopus deletes a feed that a deployment process uses, without an error.

## Audit stream: one setting, and a connection that is built later

Measured on `0.0.0-local` with a mock collector (adversarial test of `octopusdeploy_audit_stream_configuration`).

* `PUT /api/audit-stream` answers 200 before Octopus builds the connection (`TheAuditStreamerIsUpdated`). When that fails, nothing is streamed and only the server log says so. The checks in
  `audit_stream_configuration_validators.go` are what .NET and gRPC refuse in a header. .NET also parses other known headers, such as `Accept` and `Date`, which are not checked.
* Octopus keeps the Splunk token when a request names none, also for a new endpoint. A `NewValue` of `""` removes it. `HasValue` is always true for Splunk and Sumo Logic, so it says nothing.
* Terraform does not order the create and the destroy of a renamed resource. `Config.auditStreamWritten` makes the destroy leave the settings alone, and a second write fail, within one run. Check any other
  resource that clears a setting there is only one of when it is destroyed for the same problem.
* `AuditStreamConfigurationConverter` reads the body with `JObject`, which turns texts that look like dates into another form and drops `$id` and similar names.
* Octopus adds `/v1/logs` (`HttpProtobuf`) or `/services/collector/event` (Splunk) to the text of the endpoint unless it ends with it. A `#` at the end of the endpoint keeps that out of a query.
* These tests write the one setting of the server, so do not run them twice at the same time.

## Authentication settings, and guards for every configuration section

Measured on `0.0.0-local` (adversarial test of `octopusdeploy_authentication_configuration`). `resource_configuration_section_guards.go` holds the guards.

* `ConfigurationSettingsProvider.ModifyFromResource` changes the cached document before all checks have run. A refused write is therefore in effect, but not in the database and not audited, until the
  next write or a restart. Describe limits between two fields in `Ordered` so that such a write is never sent. `restoreConfigurationSection` puts the settings back after any other refusal.
* `trusted_redirect_urls` is compared with `url.StartsWith(entry)`, by culture. An entry needs a `/` after its host, and an invisible character matches everything.
* `cookie_domain` goes into the `Set-Cookie` header as it is. Kestrel refuses a control or non-ASCII character there, and then nobody can sign in.
* `Validators` of a `ConfigurationField` check a string, or each element of a list of strings.
* The private state holds the settings that the last apply named, so that the plan can warn about one that was removed. A plan without changes does not store it, so the warning stays until the next update.
* `Config.configurationClaims` holds the value each setting gets in this run, so two resources that disagree fail while planning. Do not write a setting twice in one run on purpose.

## Authorization server settings: a list that needs a switch

Measured on `0.0.0-local` (adversarial test of `octopusdeploy_authorization_server_configuration`).

* Octopus ignores `AllowedRedirectUriIdnHosts` while `IsRedirectUriAllowlistEnabled` is false, and then allows every host. Describe such a pair in `Switched` of the section, and the plan
  warns when the configuration names the list while the switch is off, also when the switch is only off in Octopus.
* `redirectHostValidator` follows `AllowedRedirectUriIdnHost.Validate`, including the old IPv4 spellings of .NET (`127.1`, `0x7f.1`). It does not decode `xn--` names, so Octopus refuses a bad one during the apply.
* Octopus names every bad host in one refusal, so one write can compare thousands of them with the validator.
* A server with an outbound proxy cannot resolve OAuth clients (`CimdClientResolver`), so `/oauth/authorize` answers `The client could not be resolved.` there.

## AWS accounts: what an empty scope means

Measured on `0.0.0-local` (adversarial test of `octopusdeploy_aws_account`). What a deployment may use was read from `ValidatingAccountRetriever` and
`TenantTagsScopingValidator`, not tried with a deployment.

* An account without environments can be used in every environment. An account without tenants can be used for no tenant. `Untenanted` allows only deployments
  without a tenant, so a change from `Tenanted` to `Untenanted` opens an account for them.
* Octopus refuses to delete an environment, tenant or tag that an account uses, so a scope only becomes empty through an edit.
* The tenants, tags and mode are Optional and Computed. `Update` sends what Octopus holds now for the ones the configuration leaves out, and answers what was planned.
* Octopus turns `Untenanted` into `Tenanted` when there are tenants, and refuses `Tenanted` without any. `accountTenantedMode` plans the result when no mode is named.
* With `ignore_changes = [secret_key]` the plan of an imported account has no secret, although the attribute is required. Send `{"HasValue": true}` then.
* A diagnostic with an attribute path makes Terraform print that line of the configuration. For a sensitive attribute, use one without a path.
* `octopusdeploy_framework/account_guards.go` holds this for Plugin Framework accounts. The AWS and Azure subscription accounts use it. The other ones have not been checked for these problems.

## ECS cluster targets: guards every SDK deployment target could use

Measured on `0.0.0-local` (adversarial test of `octopusdeploy_aws_ecs_cluster_deployment_target`). `deployment_target_guards.go` holds the guards. Only
the ECS, Azure cloud service, Service Fabric, Azure web app and cloud region targets use them so far. To add another target, call `guardDeploymentTargetSchema` for its resource schema, not for the one of its data source, and
use the plan, update and write functions as well.

* A target `PUT` replaces the whole document, and in SDK v2 `d.Get` answers the state for what the configuration leaves out. `keepUnnamedTargetValues` uses
  `d.GetRawConfig()` to tell the two apart and takes the rest from Octopus.
* A `DiffSuppressFunc` on a list is called for each element and for the count. Compare the whole lists with `d.GetChange`, and do not suppress while the
  configured list is unknown, because it then looks empty.
* `CustomizeDiff` can plan Optional and Computed attributes with `SetNew`. A value that follows from an unknown list needs `SetNewComputed`.
* `CustomizeDiff` cannot give warnings, and the SDK version in use has no validator for the whole resource. A `ValidateDiagFunc` can warn while planning, but only sees one attribute.
* Octopus turns roles into tags of a tag set and looks them up in a cache. Concurrent writes with new roles are refused with ``Unable to find matching tag … `TagSets-1/Tags-2` ``.
  `writeDeploymentTarget` repeats such a write. A message with the name of a tag instead of its ID is a real error.
* Octopus requires `AccountId` unless `UseInstanceRole` is true, and does not use the account when it is. It has no default machine policy for this kind of target.
* A step that needs a worker pool that does not exist fails. Octopus does not fall back to the default pool (`WorkerLeaserService`).

## Elastic Container Registry feeds: one of three kinds of credentials

Measured on `0.0.0-local` (adversarial test of `octopusdeploy_aws_elastic_container_registry`).

* Octopus uses the credentials of the worker when `UseMachineCredentials` is true, then an access key, then OIDC. It ignores the others without an error. The provider
  cannot express the first one, and a write from it switches that off.
* The client's `NewAwsElasticContainerRegistry` refuses an answer without credentials, so `feeds.GetByID` fails for a feed that uses those of the worker or has lost its secret.
  That blocked every plan and destroy. The resource therefore uses `newclient` with `feeds.FeedResource`. `feeds.Get` answers an empty list when it cannot convert one of the
  feeds, so `octopusdeploy_feeds` finds nothing at all when there is such a feed.
* A create stores the access key as it was sent, but every answer trims it. Send it trimmed.
* `AwsElasticContainerRegistryFeedDetailsValidator` is in the source, but Octopus accepted what it refuses: a feed without a secret or without a role.
* `GetKeys` in `OidcSubjectGenerator` drops subject keys other than `space` and `feed`, case-sensitively, and uses both when none is left.
* Terraform does not apply `ignore_changes` to a replacement, so the new entity gets the configured secret. Only an update of an imported entity has none.
* Validators and `ValidateConfig` run again during the apply, so they also catch values that were unknown while planning.

## AWS OpenID Connect accounts: what ends up in the token

Measured on `0.0.0-local` (adversarial test of `octopusdeploy_aws_openid_connect_account`). The subjects come from the compiled
`OidcSubjectGenerator`, called from a small program. No token was sent to AWS. `account_guards.go` holds the guards. Only this
account, `octopusdeploy_azure_openid_connect` and `octopusdeploy_azure_service_principal` use them so far; to add another SDK account, call `planAccountScope` from `CustomizeDiff`, and `keepUnnamedAccountScope`, `checkAccountTenantedMode` and
`warnAboutOpenedAccount` from the update.

* Octopus leaves a subject key it does not know out of the subject, case-sensitively, so `["space", "projct"]` gives `space:<slug>` for every project. Without
  a valid key it uses its defaults. `project-group` is valid for deployments.
* `tenant` and `runbook` are left out when there is none, so a list with only these gives an empty subject. The same goes for `target` during cloud target discovery.
* The body of an account is read with `JObject`. Any text in it that is a date and time comes back as `01/01/2024 00:00:00`, also the name and the description, and the
  claims `$id`, `$ref` and `$type` disappear. A date inside JSON text stays as it is. This should apply to every type of account.
* SDK v2 answers `""` in a list as nil, and `getSliceFromTerraformTypeList` drops it. For a scope that means `[""]` becomes "everything". Put `refuseBlankText` on
  the element; it also runs during the apply. The other SDK accounts do not have it yet.
* A validator on the element of an SDK v2 list can give a warning while planning. The list itself cannot have one, and an element does not see the others.
* Octopus only uses `Region` for the account test. The AWS client refuses a value that cannot be part of a host name, so it cannot send the token elsewhere.
* An SDK v2 map cannot hold the keys `%` and `#`.

## Azure cloud service targets: a type that Octopus removed

Measured on `0.0.0-local` behind a proxy that puts the type back (adversarial test of `octopusdeploy_azure_cloud_service_deployment_target`). What older
servers do was read from the git history of the server. `azure_cloud_service_retirement.go` holds what is special about it.

* Octopus refuses to create these targets since 2024.4.4851, but updates existing ones. 2026.2.4271 removed the type, and `Script0726MigrateAzureCloudService`
  turned the targets into cloud regions (`CommunicationStyle` `None`) with the same ID.
* When Octopus can no longer create something, a replacement destroys it for good. `CustomizeDiff` sees `-replace` and a taint as a new resource
  (`d.Id()` is empty), so it has to refuse every create.
* `terraform destroy` makes a normal plan first, so an error from `CustomizeDiff` or a validator blocks it. `-refresh=false` avoids that. Only refuse in the
  plan what does damage or can never work, and let the rest fail during the apply.
* `ResourceDiff.HasChange` ignores `DiffSuppressFunc`. Use `movesToAnotherSpace` for `space_id`.
* A read that finds another kind of target fails, except when Octopus made the change itself. The state then keeps the old attributes, with a warning.
* `azureCloudServiceOctopus` in the framework tests is the proxy. It fits other types that the server no longer has. Get their rules with
  `git show <commit>^:<file>` in the server repository.
* The account must be an `AzureSubscription` account. The published example used a service principal, which no version accepted.

## Azure Container Registry feeds: where the address and the credentials end up

Measured on `0.0.0-local` with a mock registry (adversarial test of `octopusdeploy_azure_container_registry`). The OIDC addresses come from the
compiled code of the server. No token was requested from Azure.

* `RegistryPath` is the host that deployments pull `<RegistryPath>/<package>:<version>` from, and the credentials go there too. A value without a host, such as
  `team/image`, means Docker Hub. The Google example still has this mistake.
* A feed without credentials cannot work, because Octopus then tries OIDC with an empty client. The same URI works as a Docker feed.
* Octopus adds `/oauth2/exchange` to the text of `FeedUri` for OIDC, so a slash or a path at the end breaks it.
* `ApiVersion` has to be exactly `v1` or `v2`, also with OIDC. Anything else is stored and then fails with `Unrecognised Docker API Version`.
* A create stores the username as it was sent, and an update trims it. Send it trimmed.
* `feeds.GetByID` refuses an answer with a username and no password, which blocked every plan and destroy. The resource uses `newclient` with
  `feeds.FeedResource`. `octopusdeploy_feeds` finds nothing at all when there is such a feed. Google registries still use `feeds.GetByID` (not tested). Docker registries do too, where the client does not refuse it.
* Octopus sends the stored password to a new `FeedUri`. `azureContainerRegistryPasswordProblem` finds an update that would do that with a password Terraform does not
  know. It is a warning in the plan, because an error there blocks `terraform destroy`, and an error in the update.
* Octopus stores `OidcAuthentication` only for a feed without a username, and answers an empty one for a feed without credentials.
* A server refuses to change the type of a feed, so a Docker feed from an old version of the provider has to be created again.

## Azure DevOps connections: Octopus rewrites the key, and one bad URL breaks the others

Measured on `0.0.0-local` with a mock Azure DevOps (adversarial test of `octopusdeploy_azure_devops_issue_tracker_configuration`).

* `GetMostQualifiedConnection` adds a slash to every `BaseUrl` in the cached settings when Octopus reads work items, and `GET` answers it from then on. Give a `Key` field
  whose value has several spellings a `NormalizeKey`. Without it, the element gets a new Id and loses its secret.
* Octopus tries the connections from the longest URL to the shortest. One that .NET cannot parse ends the search, so the shorter ones lose their token, and `GetReleaseNote` turns it into a 500.
* It uses only the most specific connection. One without a token hides the token of its organization.
* `Uri.IsBaseOf` ignores a query and a fragment, and with them the last part of the path, so the token is sent for more than the URL says. The path is case-sensitive.
* To see this, post build information with `BuildEnvironment: "Azure DevOps"` and a `BuildUrl` on a mock at `localhost`. Octopus then calls the mock.
* `UseStateForUnknown` in a list goes by position. `planConfigurationElementsByKey` takes the values from the element with the same key.
* `forgetChangedConfigurationSecrets` compares `HasValue` with the state on a read, for every configuration section. A new section with a secret must answer `HasValue` truthfully,
  which Splunk and Sumo Logic, for example, do not.
* Give no attribute path to a diagnostic about a list that holds secrets, or about anything inside it. Terraform prints the line of the configuration, and that can be the whole element.
* Go's `url.Parse` drops the text in front of an IPv6 address (`https://a[::1]`). Compare the host with the text when .NET has to parse it too.

## Azure OpenID Connect accounts: what Octopus does with the endpoints

Measured on `0.0.0-local` (adversarial test of `octopusdeploy_azure_openid_connect`). The URLs come from the compiled code of the server and Calamari,
with MSAL behind a fake HTTP client. No token was sent to Azure. `getOpenIDConnectAccountSchema` holds what this account and the AWS one share.

* Octopus adds `/<tenant>/v2.0` to the text of `ActiveDirectoryEndpointBaseUri`, and a slash when there is none. With a query or a fragment MSAL refuses the
  result. It ignores a path, except for `/adfs` and `/tfp`. The token goes to whatever host is named, so a change of it must show in the plan.
* `AzureEnvironment` needs both endpoints in every write. All three are Optional and not Computed, because a value that stays in the plan when the
  configuration leaves it out makes Octopus refuse the write.
* Octopus does not compare the environment with the endpoints. An account without one uses `AzureCloud`. `GET /api/accounts/azureenvironments` lists the
  endpoints of each cloud.
* `accounts.Update` leaves out empty fields, and Octopus resets what is missing. A field of the API that the schema does not have is therefore removed by every
  update, as the custom claims were. Compare `<Type>AccountResource.cs` with the schema of the other accounts.
* Terraform prints the line of the configuration for every error of a `ValidateDiagFunc`. SDK v2 adds the attribute path when the function leaves it out.

## Service Fabric targets: a certificate that is not a variable, and modes that are numbers

Measured on `0.0.0-local` with real deployments and health checks, but without a cluster (adversarial test of
`octopusdeploy_azure_service_fabric_cluster_deployment_target`). What a step does with the mode was read from the script in Calamari.

* `ClientCertVariable` must be the exact ID of a certificate. With another text, also the name of a certificate variable, every step and health check of
  the target fails with `Could not find certificate with ID`, even in `Unsecure` mode. An ID in lower case is found, but its thumbprint is then empty.
* Octopus stores any number as `SecurityMode`, and `"A, B"` as the sum of both. Its validator skips the credentials of a mode it does not know, and the
  script then connects without security. The client library cannot read a number, so `serviceFabricTarget` turns it into text first. The data source does not do that.
* `DefaultWorkerPoolId` is not in the client library, so every update removed it. Embed the client's type and add the field, as `serviceFabricTarget` does.
* An Optional and Computed attribute of SDK v2 ignores a configured `""`: nothing is planned, and `d.Get` answers the state. Plan it with `SetNew(name, "")`
  and read `d.GetRawConfig()` in the update.
* What the plan derives from an attribute that is only known during the apply needs `SetNewComputed`, or the apply ends in `Provider produced inconsistent final plan`.
* The credentials of the previous mode are cleared when the mode changes, as in the portal.
* Octopus keeps a stored password when the endpoint changes. The cluster decides where Octopus signs in, so the provider refuses that for a password it does not know.

## Azure service principal accounts: where the password goes

Measured on `0.0.0-local` with real deployments (adversarial test of `octopusdeploy_azure_service_principal`). The sign-in was tried with the compiled
code of the server and MSAL behind a fake HTTP client. No password was sent to Azure. `azure_account_guards.go` holds what this account and the OpenID
Connect one share, and `getScopedAccountSchema` the limits of any SDK account.

* The server adds the tenant ID directly to `ActiveDirectoryEndpointBaseUri`, so without a slash at the end the account test and the lists of Azure
  resources fail. Calamari adds the slash, so steps work. For the OpenID Connect account the server adds it too.
* The password goes to whatever host the endpoint names. `keepUnknownAzurePassword` keeps a password that Terraform does not know, but not for a new host
  outside Microsoft's clouds.
* Octopus requires a password in every write and accepts a blank one. `{"HasValue": true}` keeps the stored one.
* A password that is a date and time is stored in another form, which only a deployment shows. `octopusDate` matches the forms that Octopus rewrites.
* A script step that only reads the variable of a `Tenanted` account gets its password in a deployment without a tenant. An Azure script step is refused.
  The script step was refused in an environment the account does not allow.
* `AzureEnvironment` needs both endpoints, and all three are Optional and not Computed, as for the OpenID Connect account.
* Octopus requires the three IDs as GUIDs with hyphens. It checks neither the endpoints nor the name of the environment, and does not contact Azure when
  the account is saved.

## Azure subscription accounts: an update can replace the certificate

Measured on `0.0.0-local` (adversarial test of `octopusdeploy_azure_subscription_account`). `GET /api/{space}/accounts/{id}/pk` downloads the public part of
the certificate, which shows which one Octopus holds. The SDK copy of this resource in `octopusdeploy/` is dead code.

* A write without `CertificateBytes`, or with `HasValue: false`, makes Octopus generate a certificate (`PopulateCertificateIfNeeded`). The stored one is
  then gone. Send `{"HasValue": true}` in an update to keep it. The Platform Hub resource has not been checked for this.
* Octopus never returns the certificate, but it returns the thumbprint. `Read` forgets the certificate in the state when the thumbprint has changed, so
  that the next plan writes the configured one. This can work for any secret that has a fingerprint.
* Octopus stores any `CertificateThumbprint` that comes with a kept certificate, so the provider never sends one and only compares it.
* A generated certificate is named `cn=Octopus Deploy - <name>`, without escaping. A `,`, `+`, `"` or `\` in the name is refused, except that `,O=x` adds a
  field to the subject. The whole name can have 64 UTF-16 units, which leaves 47. None of this applies once the account has a certificate.
* `AzureEnvironment` needs both endpoints. All three are Optional and not Computed, as for the other Azure accounts. No current step of Octopus uses the
  endpoints, but a script can read them as variables.
* Octopus adds each certificate, with its private key, to the certificate store of the user it runs as (`CertificateEncoder`), and leaves it there when the
  account is deleted. On Linux that is `~/.dotnet/corefx/cryptography/x509stores/my`.

## Azure web app targets: the slot decides what is production

Measured on `0.0.0-local` with real deployments and health checks, but without Azure (adversarial test of
`octopusdeploy_azure_web_app_deployment_target`). What a step does with the names comes from `AzureTargetSite` in the Calamari that the server ships.
`azure_web_app_target.go` holds what is special about it.

* A target without a slot deploys to production. Octopus trims a blank slot to an empty one.
* A step splits `site/slot` and `site(slot)` in `WebAppName`, and then ignores `WebAppSlotName`. `shop/` with the slot `staging` deploys to production.
  A health check does not split the name.
* `production` is not special: Octopus looks for a slot with that name. The `Deploy an Azure App Service` step creates a slot that it does not find.
* Octopus stores an `AccountId` in any case, but a deployment and a health check only find the exact ID. An account that is stored in lower case can also be
  limited to other environments, which Octopus otherwise refuses. `resolveTargetAccount` corrects the ID and fits other targets with an account. They have not
  been checked for this.
* `usableAccountID` answers nothing for an ID that Octopus cannot find, so that the next plan writes it again.
* `ToEndpointResource` of the client drops `DefaultWorkerPoolID` for this kind of endpoint only. Read it from `AzureWebAppEndpoint`.
* The names of a target are read with `JObject`, so a date changes its form. The display name is not affected.
* A user needs `AccountView` to store a target with an account, so nobody can use an account they cannot see.

## Certificates: a delete that restores the old one

Measured on `0.0.0-local` with real deployments (adversarial test of `octopusdeploy_certificate`). `certificate_guards.go` holds the guards. The
older section "Certificate replacement, the archive Octopus keeps, and what the replace endpoint accepts" has the messages of Octopus.

* A `DELETE` of a certificate that was replaced answers 200 and puts the previous certificate and its key back under the same ID, archived, also while a
  project uses it. Deployments then succeed with the old certificate. `deleteCertificateAndCopies` deletes the copies first and checks for a 404. Without
  copies, Octopus refuses to delete a certificate that a variable uses.
* With more than one copy, the one that comes back is arbitrary: in 16 tries on 2027.0.13668 it was the older copy 7 times and the newer one 9 times. A test that needs a certain one has to delete the others first.
* A `PUT` ignores the certificate data and clears environments, tenants and tags that it leaves out. A certificate without environments can be used in all of them.
* Send the `PUT` before the replacement. A refused `PUT` after it leaves the new certificate in use, while the state has the old one.
* Octopus never returns the certificate, but it returns the thumbprint. `Read` forgets `certificate_data` when another certificate is held.
* Octopus uses the first certificate in PEM text and the last key, and does not check that they belong together. `inspectPEM` does.
* Octopus refuses to replace an archived certificate, but deployments can use one. The update unarchives it first.
* A copy keeps the environments of its time, and Octopus refuses to delete those. Terraform also deletes an environment before it updates the certificate that
  no longer names it, so use two applies.
* `GET /certificates/{id}` also takes a thumbprint. Store the ID that Octopus answers.

## Channels: rules that never apply

Measured on `0.0.0-local` with real releases (adversarial test of `octopusdeploy_channel`). `channel_guards.go` holds the guards. The older section
"Channel: rules are references into the deployment process" has the messages of Octopus.

* A package without a rule may have any version. Octopus stores a rule with a `PackageReference` that the step does not have, or without one for a step that
  has only named packages, and never applies it. `channelPackageProblem` finds these. It cannot for a version controlled project, whose process depends on the branch.
* `[1.0,2.0)` allows `2.0.0-beta`, and `1.0` allows everything from 1.0. `Tag` and `VersionTagRegex` match anywhere in the text. Git rules are compared with the
  full name of a reference, so `main` matches nothing and blocks every release.
* A `PUT` clears the description, lifecycle and `IsDefault` when it leaves them out, but keeps the lists. It ignores `ProjectId` and `Type`, so changes to these
  must replace the channel.
* go-octopusdeploy leaves out empty lists and `false`. Use `Clear` of `newclient.UpdateRequest` to send them.
* Octopus refuses to delete the default channel, and with that `terraform destroy` of a whole project failed. `deleteChannel` waits for the other channels to go,
  makes the last one the default, and then deletes. Do not hold `internal.Mutex` while waiting, because the others need it.
* Deleting a channel also deletes the steps and variables that are only for that channel. Terraform deletes before it updates, so changing the channels of a step
  and deleting the channel needs two applies.
* Deleting a step removes the rules for it. After Terraform replaces a step, the channel has no rule until the next apply.
* An ephemeral channel needs a template only while `AutomaticEphemeralEnvironmentDeployments` is true, so removing the template has to switch that off.
* Creating a parent environment also creates a lifecycle with the same name.

## Cloud region targets: the worker pool decides where the steps run

Measured on `0.0.0-local` with real deployments (adversarial test of `octopusdeploy_cloud_region_deployment_target`). `cloud_region_target.go` holds what
is special about it. The older section "Cloud region deployment targets: the endpoint style is `None`, and nothing runs on the target" was written before
these guards, so the plans that never become empty in it are gone.

* Without `DefaultWorkerPoolId`, or with a blank one, a step runs on the default worker pool of the space. When that pool has no workers, this is the Octopus
  Server itself, as the user of the server. Treat a pool that gets lost like a limit that gets lost.
* A step uses the pool of the target when it names no pool or the default one. A step that names another pool ignores the target.
* Octopus finds a pool in any case, also when it checks who uses it. White space around the ID, `WorkerPools-01`, the name of a pool and a pool of another space
  are stored, and then every such step fails with `Unable to find a pool with ID`.
* Octopus does not delete a pool that a target uses. Terraform deletes before it updates, so changing the pool and deleting the old one needs two applies.
* When a broken value can already be in the state, do not trim it in the read or in the `DiffSuppressFunc`. The next plan has to show it. Refuse the white space in the
  configuration instead.
* Octopus refuses to change the kind of an existing target (`Model Endpoint type does not match incoming type`).

## Community step templates: a script from outside

Measured on `0.0.0-local` with the synchronised library (adversarial test of `octopusdeploy_community_step_template`). `community_step_template_guards.go`
holds the guards. The older section "Community step templates: one library copy per instance, ids local to it" has the messages of Octopus.

* The library only holds the latest version of an entry, and Octopus installs whatever it holds when the request arrives. A plan without `version` cannot show the
  script. With `version`, the provider plans what the library holds, and uninstalls the step template again when Octopus installed another version.
* Octopus copies an entry as it is, except for the `Octopus.Action.Package.*` properties and the white space around the description. Of the 604 entries, two can never be
  installed, because Octopus refuses their packages. The plan matched the other 602.
* An installation or upgrade without a space goes to the default space, not to the space of the provider. A blank space ID did the same. `..` and `?` in an ID also changed
  the address, so both IDs are checked.
* A replacement uninstalls first. `ModifyPlan` refuses what can never be installed. It only warns about an entry that is already installed and about a name that is taken, because the
  same apply can remove the other step template.
* A renamed resource installs and uninstalls at the same time, so `Create` waits up to five seconds for the other one to go.
* Community and custom step templates share a collection. An imported custom one was deleted by the next apply, so `Read` refuses it.
* An update in Octopus past the configured `version` is a warning in the plan and an error in the apply. An error in the plan would also stop `terraform destroy`.
* `octopusdeploy_process_templated_step` loads the version of the template while planning. That version may only be created by the same apply, so a missing one is a
  warning there, and the apply fails when it is still missing.
* `communityOctopus` in the tests is a proxy that holds the library in memory, to change an entry between the plan and the apply. A data source that reads all entries makes a plan slow
  when many instances refer to it (19 to 49 seconds for 20), so filter it by `website`.

## Dashboard filters: what Octopus stores and does not report

Measured on `0.0.0-local` (adversarial test of `octopusdeploy_dashboard_configuration`). `dashboard_configuration_guards.go` holds the guards. The older
section "Dashboard configuration: one document per space per user, and which filters Octopus prunes" has the messages of Octopus.

* Octopus keeps filtering by a deleted tag, and leaves it out of `GET …/dashboardconfiguration`. `IsFiltered` of `GET …/dashboard` shows it. Creating the tag again does not
  help, because it gets a new ID. `Read` stores null for a tag list that lost a tag, so that the next plan writes it.
* Lists are stored as `|A|B|`. A free text tag with a `|` is accepted, and then neither the configuration nor the dashboard can be read until the next `PUT`. Other tags are
  stored by ID, so a `|` in their name is fine. This should apply to other lists of tags as well (not tested).
* Deleted projects and project groups stay in the filters. A destroy that left the filters behind therefore left the user with an empty dashboard, so `Delete` clears them,
  unless the same run has written them.
* `ProjectLimit` has no effect. `HideInactiveProjects` hides disabled projects, only in the portal.
* The first write of a user adds a row. Of ten at the same moment, eight failed on `IX_DashboardConfiguration_SpaceId_UserId`. `putDashboardConfiguration` repeats them.
* To force a destroy to come last in a test, let a `terraform_data` with a slow destroy provisioner depend on the old resource, and replace it. Removing it does not run the provisioner.

## Deployment freezes: a lost offset, and one freeze that blocks everything

Measured on `0.0.0-local` with real deployments, and with the compiled `RecurringSchedule` called from a small program (adversarial test of
`octopusdeploy_deployment_freeze`). `deployment_freeze_guards.go` and `schemas/deployment_freeze_validation.go` hold the guards. The older section
"Deployment freezes: one document, three Terraform types" has the messages of Octopus.

* A `PUT` that changes neither the start nor the end sets the UTC offset of the schedule to 0, so adding a scope moved a freeze to another day.
  `updateDeploymentFreeze` sends such a write twice, first with an end that is one second later. Use it, with `getDeploymentFreeze`, for every write of a
  freeze. `octopusdeploy_project_deployment_freeze` does not use it yet, and should lose the offset in the same way (read from the code, not tested).
* Send times that end in `Z`. A server that does not run in UTC converts `+00:00` and `+10:00` to its own zone, and then shifts the schedule by it.
  `updateDeploymentFreeze` corrects such a freeze of another client, because it sends the times in UTC.
* Octopus evaluates every freeze for each deployment, also one without a scope. A Weekly `unit` of 2^29, `end_on_date` in the year 9999 or 5,000,000 occurrences are accepted while
  the start is in the future. Once it has passed, all deployments fail, and so do the list and the `GET`. Only a `DELETE` by ID works. So a read must not
  block the plan (`isUnusableDeploymentFreeze`), and a delete must not read first.
* A Weekly freeze ends at midnight between Saturday and Sunday, and a Monthly one at the end of the month when `start` and `end` are in the same month. Daily with
  `unit = 7` has no such limit. `deploymentFreezeWarnings` agrees with the compiled code for 887 random schedules over ten years. Pass UTC times to
  `IsWithinSchedule` in such a program, because it adds the offset itself.
* A freeze without a scope blocks nothing.
* Octopus refuses every change to a freeze without a schedule that has ended, except new dates. That includes removing a scope, so the scope resources only warn then.
* go-octopusdeploy leaves out `StartDate` of the schedule and `Description` of the freeze. A `PUT` without a description keeps it.

## Freeze scopes: several writers of one document

Measured on `0.0.0-local` with real deployments (adversarial test of `octopusdeploy_deployment_freeze_project`). `deployment_freeze_scope.go` holds the
guards. The older section "Deployment freezes: one document, three Terraform types" has the messages of Octopus.

* Every scope is a write of the whole freeze. Octopus only finds a conflict when two writes overlap in the server (`submitted data was out of date`), and one that is
  based on an older read removes the scopes of others without an error. `changeDeploymentFreeze` repeats a refused write, and reads the freeze again after 0.5 seconds.
  `octopusdeploy_deployment_freeze` does not use it yet.
* Octopus stores IDs in its own case, so find a scope with `projectFreezeScope`. It accepts an ID in any case, but no slugs.
* An environment of another space is accepted and blocks nothing. An entity can only be looked up within a space, so `warnAboutOtherSpace` compares what the space of the provider holds.
* Octopus hides a scope from a user who cannot view the project, and refuses every write of that user. `Read` therefore keeps a missing scope in the state, without environments. Otherwise a
  destroy would report success and leave the project frozen.
* Terraform does not order the resources of one freeze. `Config.freezeScopeWrites` keeps a destroy from removing a scope that the same run has written.
* Deleting an environment or project removes it from the freezes, and an entry without environments goes away. Octopus can refuse that delete while the freeze is written.
  A project delete also failed with `You are attempting to modify environments that you do not have permission to view` while an environment of the same freeze was deleted. `errors.IsHiddenReference` makes
  the deletes repeat that a few times. A user who really lacks the permission gets the same message, about 5 seconds later.
* Do not run more than one `go test` build at a time on a machine with 8 GB. Five at once made the kernel kill the database container of Octopus. `docker start octopusmssql` brings it back, and Octopus
  reconnects after about a minute.

## Tenant scopes of a freeze: a check that can be off, and one tenant that blocks every write

Measured on `0.0.0-local` with real deployments (adversarial test of `octopusdeploy_deployment_freeze_tenant`). `deployment_freeze_tenant_scope.go` holds the
guards. It uses `changeDeploymentFreeze` from the section above.

* Octopus answers 201 for a deployment of a frozen tenant. With the feature toggle `deployment-freeze-precondition` on, its task then fails. With the toggle off, which is the default of a source
  build, the deployment succeeds: `EnsureDeploymentFreezeCompliance` throws in an event handler and nothing reads the failure. The provider can only warn. A project scope is refused with either setting.
  Start the server with `OCTOPUS__FeatureToggles__DeploymentFreezePreconditionFeatureToggle=true` to test it, and wait for the end of the task.
* Octopus checks every tenant scope in every write of a freeze (`ValidateTenantConnections`). After a tenant is disconnected, its scope stays, and Octopus refuses every change to the freeze, also a rename or a new project scope.
  Two such scopes cannot be removed one after the other, so `releaseTenantScopes` removes all scopes that the run destroys in one write. Deleting the tenant removes its scopes.
* `connectTime` of a `freezeChange` repeats a write that is refused for this reason, because Terraform can connect the tenant at the same moment. A real mistake is therefore reported after about 5 seconds.
* With `-parallelism=1`, a destroy with many disconnected tenants can fail for a project scope of the same freeze. The second destroy works.
* Give a scope its `tenant_id` from the `octopusdeploy_tenant_project`. Without that edge, the published example failed in 7 of 12 applies.
* Octopus stores the same scope twice when the IDs are in another case. `freezeTenantScope.removeFrom` removes all copies.
* Octopus only checks deployments, so runbook runs are not frozen (read from the code, not tested).

## Deployment target tags: a list that Octopus no longer uses

Measured on `0.0.0-local` (adversarial test of `octopusdeploy_deployment_target_tag`).

* `/api/{space}/deploymenttargettags` writes to `dbo.DeploymentTargetTag`. Nothing has connected it to deployment targets since July 2024 (`db0b4accfa78`). The tags of targets
  are in the tag set `Default Target Tags`, which `octopusdeploy_tag` manages. `TestAccOctopusDoesNotUseDeploymentTargetTags` fails when Octopus uses the list again. Remove the warning in
  `ModifyPlan` then.
* A create with a character that is not ASCII is stored and then answers 500 (`Invalid non-ASCII or control character in header`), because Octopus puts the tag into the `Location` header. `registerTag`
  reads the tag after this error. Other endpoints that put a name into that header should have the same problem (not tested).
* The tag is the ID and part of the address. Tags with `/`, and `.` and `..`, can be created, but only be removed in the database.
* The database compares tags without case and spaces at the end, and treats `ß` as `ss`.
* go-octopusdeploy sets the status code of an `APIError` only for a 404. Recognise any other failure by its message.
* To switch off guards one at a time without a build for each, use `go test -c -overlay` with a copy of the file that reads the name of the guard from an environment variable. A test binary has 70 MB without
  `-ldflags='-s -w'`, and each build adds about 110 MB to the Go cache, which filled the disk of the VM.

## Deprecations settings: a date that every write moves, and a toggle that will disappear

Measured on `0.0.0-local` (adversarial test of `octopusdeploy_deprecations_configuration`). `resource_configuration_section_partial.go` holds what is
special about it.

* Every write of `true` sets `LastEnabledAt` again, and the portal counts 7 days from it. `writeChangedConfigurationFields` therefore sends only what differs. Nothing in the server turns
  a setting off after these 7 days.
* The endpoint keeps the fields that a write leaves out, but Octopus does not notice that two writes overlap. Both answer 200, and one is lost. The provider reads the settings again after 0.5 seconds.
* A 404 means that the feature toggle is off. `FeatureToggle` of a section only counts as off when Octopus lists it as disabled. Do not use `EnsureResourceCompatibilityByFeature` for a
  section: it also refuses a toggle that Octopus no longer lists.
* No current version of Octopus reads any of the three settings. Set `RemovedIn` of a `ConfigurationField` to the first version without the feature, which `git tag --contains <commit>` in the server repository shows,
  and the plan warns about `true`.
* The acceptance tests need `OCTOPUS__FeatureToggles__DeprecationsConfigurationFeatureToggle=true` in the environment of the server. They skip without it.

## Docker feeds: the name of the image, and a login script without quotes

Measured on `0.0.0-local` with a mock registry and real deployments (adversarial test of `octopusdeploy_docker_container_registry`). No pull succeeded,
because the mock has no TLS. The login scripts come from the Calamari that the server ships.

* A deployment pulls `<RegistryPath>/<package>:<version>`. Without `RegistryPath` it uses `FeedUri` with its path, so `https://host/v2` pulls `host/v2/<package>`. Only the path of
  `index.docker.io` is ignored. Looking up versions works with `/v2` at the end, so only the deployment shows the mistake.
* Octopus puts `https://` in front of a `RegistryPath` that does not start with `http`. The host `httpd.example.org` therefore fails with `is not a valid URI`.
* Octopus neither trims nor checks the username. With white space around it, looking up versions fails while `docker login` works. The other registries trim it in an update.
* A username without a password stops the deployment. A password without a username makes it pull without logging in.
* `DockerLogin.sh` does not quote the username and the password. With a space in the username the script fails, Octopus ignores that, and the image is pulled anonymously. Repeated spaces in a
  password become one, and `*` becomes the names of files. The provider warns about the first two only.
* An update without a password removes the one in Octopus. `passwordProblem` keeps one that Terraform does not know, and refuses to use it with another server or username.
* The username is sensitive too, so give its diagnostics no path either.

## Dynamic worker pools: a mock of Octopus Cloud, and one default for each space

Measured on `0.0.0-local` with a mock and real deployments (adversarial test of `octopusdeploy_dynamic_worker_pool`).
`octopusdeploy/dynamic_worker_pool_guards.go` holds the guards, and `worker_pool_guards.go` the ones that static pools share.

* Octopus gets the images from `GET <LeaserHost>/api/worker-types`. `PUT /api/configuration/dynamicworkerpool/values` sets `LeaserHost`, a `LeaserApiKey` and
  `PoolTemplates`, and works on a self-hosted server, although the section is not listed. `enableDynamicWorkers` in the tests does this and restores it. While it is set, every new space
  gets the pools of the templates instead of the `Default Worker Pool`. The tests skip when Octopus cannot reach the mock, such as in a container.
* A deployment sends `POST <LeaserHost>/api/leases/v2` with the `workerImage` of the pool. Answer `{"Success": false}` with status 200 to end it at once. After an error status Octopus tries for 5 minutes.
* Octopus checks `WorkerType` in every write that names it, also when it did not change. Leave it out to keep a retired image. An unreachable service looks like an empty list.
* Two pools that are created with `IsDefault` at the same moment both keep it. Steps then use the first one that Octopus finds, and only a third pool that becomes the default repairs it. Send every
  write of a worker pool through `writeWorkerPool`.
* Octopus refuses `IsDefault: false` for the default pool and its deletion. `writeWorkerPool` waits for the other resource of the run that takes over.
* `SortOrder` only counts in a create, and 0 or less means the end of the list.
* The list of images is not checked against a space: the endpoint also answers for a space that does not exist.
* The list of images belongs to Octopus. Do not put it into a validator, which refuses new images until the provider is updated.

## Entra ID settings: a refused write that takes effect, and a secret that follows the issuer

Measured on `0.0.0-local` with a mock Entra ID (adversarial test of `octopusdeploy_entra_id_authentication_configuration`). The real Entra ID was not
tried. `schemas/entra_id_authentication_validators.go` holds what is special about it.

* `AzureADConfigurationMapper` changes the cached settings before it refuses `ScimEnabled` with `AllowAutoUserCreation`, which is on by default. Describe such a pair in
  `Exclusive` of the section, and it is never sent. Putting the settings back after a refusal does not help with a secret: that write stores the refused one.
* Octopus sends the stored `ClientSecret` to any new `Issuer`. `SecretAddress` of a section refuses such a write unless the configuration names the secret. Okta, Google, generic
  OIDC and Octopus ID do not have it yet, and should have the same problem (not tested).
* `Review` of a section gets the settings as they will be in Octopus, and gives warnings in the plan.
* The API checks neither the issuer nor the client ID. The issuer check exists only in the command line of the server.
* While `RequireEmailDomainVerifiedClaim` is off, Octopus matches a token without `xms_edov` to the user with the same email address. `Script0845` turns it off for servers that already used Entra ID.
* The names of the role claim and the client ID are case-sensitive. SCIM does not depend on `IsEnabled`.
* The sign-in starts with a `POST` to `/users/authenticate/AzureAD`, without `/api`. Octopus only offers the sign-in when the issuer is an absolute URL.

## Upgrade tests: an override replaces the old release without an error

Measured on `2027.0.13671`.

* `build.yml` writes `dev_overrides` for `octopusdeploylabs/octopusdeploy`. Terraform then ignores `VersionConstraint` and runs the current build, so an upgrade test upgrades nothing. Most of them
  pass anyway. Call `RequireRegistry` in every test with `ExternalProviders`, because it takes the override out of the configuration (`ignoreDevOverrides`).
* Octopus refuses to change a Docker feed into an Azure or Google one, whatever its URI or credentials. When a container registry upgrade test gets no error, its first step did not run 0.39.0.
* Without the registry, build the old releases from their tags into a `filesystem_mirror`, and set `TEST_REQUIRED_SERVICES=registry`.
