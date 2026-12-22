# Resource documentation

This document represents the updating of documentation for each resource and data source exposed by
this provider. Documentation is generated into `docs/` from the provider schema, the example snippets
under `examples/` and the templates under `templates/`, so updating an entry can touch any of these.
Record in the "Verified" column whether an entry's documentation has been reviewed and brought up to
date, including a working example snippet that has been validated against a running Octopus Deploy
instance. Use "Notes" for what was changed or what is still missing.

The lists were taken from the provider's registered schema: 170 resources and 114 data sources.
A name that appears in both tables is a separate resource and data source, each with its own page.

## Resources

| Resource | Verified | Notes |
|---|---|---|
| `octopusdeploy_approval_rule` | ✓ | Validated against Octopus 2027.1.1061: 11 cycles of apply → empty re-plan → import → destroy, with every fixture confirmed absent through the API. The example now selects the lifecycle by name (`partial_name = "Default Lifecycle"`); `partial_name = ""` plus `lifecycles[0]` can pick a lifecycle whose phases make the ID scope fail with `Invalid approval rule scope`. Its comment also now states the real rule: Octopus rejects an environment outside the project's lifecycle phases only when the lifecycle has phases - the space's default lifecycle has none. The first destroy hit Octopus's deadlock error (`likely due to a transient failure`), so `Delete` wraps the call in `errors.RetryOnTransientFailure`. |
| `octopusdeploy_archive_limit_configuration` | ✓ | Validated against Octopus 2027.1.1061 on `http://localhost:8081`: apply → empty re-plan → partial update → import → apply → empty re-plan → destroy, with the section read back through `GET /api/configuration/archive-limit/values` after every step. A config that names only one attribute keeps the other (`deployment_package_gigabytes` stayed at 500 while `octopus_server_gigabytes` moved 100 → 200) and still plans no changes, which is the behaviour the page describes. `terraform import` reads the server values and rejects any ID but `archive-limit`. Destroy leaves the settings, so the runs ended by restoring the defaults (1024 / 1048576) through the API. The field descriptions now carry the defaults and the real constraint, measured on the server: a write of 0 or a negative value answers 400 `Octopus server limit must be greater than zero.` (and the equivalent for the deployment package limit), and a body that omits one property fails the same way, which is why the provider always sends both. The snippet now says both limits are gigabytes and are greater than zero. Regenerated docs changed only these two pages. `TestAccArchiveLimitConfiguration` is green against the same instance. Not measured: the server restricts writes of this section to the `Administer system` permission, which cannot be exercised here because no user can be created (every `POST /api/users` fails with the LDAP error). |
| `octopusdeploy_argocd_gateway` | ✓ | Validated against Octopus 2027.1.1061 on `http://localhost:8081`: two clean cycles of apply (7 resources) → empty re-plan → destroy, an in-place update (rename, new `web_ui_uri`, two `environment_ids` written in reverse order) that kept the client ID, token and thumbprint, and `terraform import` of an API-created gateway followed by an empty plan. Measured and now stated in the schema: omitting `environment_ids` keeps the scope while `[]` clears it; an environment from another space is refused with `An environment '…' was not found`; a modify request naming different tenants is ignored, which is what makes `tenant_ids` replace the registration. Octopus ran its own health check and reported `health_status = Unavailable`, a `health_last_checked` and a finished `health_check_server_task_id` even though no installation ever connected, so the health descriptions and the snippet comment no longer claim they are null until it connects - `install_details` alone stays null. The second-space registration is answered without a token as documented, and the `is_task_queue_stopped = true` space destroyed with its health check still `Queued`. A repeated client ID in one space is refused with a message naming the gateway that holds it. Regenerated docs changed only `docs/resources/argocd_gateway.md` (generate with `GOFLAGS=-buildvcs=false` - tfplugindocs' own `go build` fails VCS stamping otherwise). All 12 gateway acceptance tests green on the same instance. Left behind by those tests: six `ArgoCDGatewayHealthCheck` tasks still `Executing` in `Spaces-1` against destroyed gateways - Octopus does not cancel them. |
| `octopusdeploy_artifactory_generic_feed` | ✓ | Validated against Octopus 2027.1.1061 on `http://localhost:8081`: two cycles of apply (three feeds) → empty re-plan → destroy, an in-place update (`repository`, `layout_regex`, password) and a `terraform import` of an API-created feed followed by an empty plan, each read back through `GET /api/spaces/Spaces-1/feeds/<id>`; every fixture confirmed absent afterwards. `feed_uri`, `repository` and `layout_regex` had no descriptions at all; they now carry the measured rules - the URI must be a valid URI (`The Feed URL must be a valid URI`), Octopus requires a repository (`The Repository field is required.`), and `layout_regex` is compiled when the feed is saved, so a malformed pattern is refused with `The Artifactory feed layout regex is not a valid regular expression: Invalid pattern '([unclosed' at offset 10. Unterminated [] set.`. The expression has to define the named groups `orgPath`, `module`, `baseRev` and `ext`, which are what Octopus reads out of each artifact path, and omitting it leaves Octopus's own Maven-style layout in force. Two provider defects found and left unfixed (stated in the schema and recorded under "Provider defects" in AGENTS.md): `package_acquisition_location_options` cannot be set - Octopus fixes this feed type to `Server` and `ExecutionTarget` and ignores whatever is sent, even a value outside that enum, so any other configuration ends with `Provider produced inconsistent result after apply … new element 1 has appeared`; and a `feed_uri` with a trailing slash fails the same way because the server trims it. The snippet's names respect the 44-character feed name limit that the previous snippet exceeded. Import answers the username but never the password. `TestAccOctopusDeployArtifactoryGenericFeed` green on the same instance; `TestArtifactoryGenericFeedResource_UpgradeFromSDK_ToPluginFramework` still cannot run here (registry unreachable). Regenerated docs changed only this page. |
| `octopusdeploy_audit_stream_configuration` | ✓ | Validated against Octopus 2027.1.1061 on `http://localhost:8081`: the snippet applied (one Splunk destination), re-planned empty, took an in-place description change and destroyed back to an empty configuration, each step read through `GET /api/audit-stream`; that endpoint was empty before the run and is empty again after it. Both commented destination forms were validated as written - an OpenTelemetry destination naming `#{Secret}` in its endpoint and a header value (the literal survives HCL and Octopus stores it unexpanded), and a Sumo Logic destination whose URL Octopus holds as a secret and never returns. `terraform import … audit-stream` adopts `active`, `description` and the destination URL but no credential, so the first plan after an import writes the configured credential back; the snippet now says so. Omitting `active` or `description` clears them, and naming a destination the instance does not hold replaces the old one credential and all. The refusals quoted in the schema are measured text: `A secret has been provided but it is not used in the endpoint URL or the header values`, `No secret has been provided but the endpoint URL or the header values have the secret substitution token`, `The provided Splunk endpoint URL is not a valid HTTP(S) URL.`, `The provided Sumo Logic endpoint URL is not a valid HTTP(S) URL.` and `Requested value 'Https' was not found.`; an omitted `protocol` reads back `HttpProtobuf`, no headers reads back `{}`, and `headers = {}` is refused here with `map must contain at least 1 elements`. Schema corrections: `splunk.event_collector_token` claimed Octopus refuses a Splunk destination naming no token - measured instead that a destination without one is accepted and stores no token while Octopus still reports `HasValue: true`; the endpoint, token, `headers`, `protocol` and Sumo Logic descriptions now carry the measured rules. Two Octopus defects found and worked around in code, recorded under "Octopus defects the provider works around" in AGENTS.md. All 14 audit-stream tests (5 acceptance, 2 data-source acceptance, the rest unit) green on the same instance. Regenerated docs changed only this page. |
| `octopusdeploy_authentication_configuration` | ✓ | Validated against Octopus 2027.1.1061 on `http://localhost:8081`: the snippet applied → re-planned empty → destroyed, and the same snippet with the commented `oidc_configuration_settings` block uncommented did the same, each step read through `GET /api/configuration/authentication/values`; `terraform import … authentication` of an API-written section (every attribute pushed off its default) planned empty. Omitting an attribute keeps the server value (`cookie_domain` and `trusted_redirect_urls` came into state untouched and planned empty), `[]` clears the list, `cookie_domain = ""` clears the domain. The measured refusals are now in the schema: `Session Timeout (seconds) must be 5 minutes or longer.` (300 is the floor, 1200 the default), `Maximum session duration cannot be lower than session timeout.`, `API key default expiry days cannot be less than 1`, `API key default expiry days cannot be greater than API key maximum expiry days` and `API key default expiry days cannot be greater than 1096` - Octopus's wording for the maximum, which it accepts at 1096 and refuses at 1097; the defaults are 180 and 366, and neither can be cleared, because a write that omits them means "leave unchanged". `UserApiKeysEnabled` is only consulted when a key is created (`ApiKeyCreator.cs:251`), so turning it off does not invalidate existing keys. Provider defect found and fixed: Octopus discards blank entries from `TrustedRedirectUrls` as it saves them, so `["", "https://b.example.com"]` failed with `Provider produced inconsistent result after apply … .trusted_redirect_urls[0]: was cty.StringVal(""), but now …` - the field is now `NoBlankItems` and the engine rejects a blank element while planning (`TestAccAuthenticationConfigurationRejectsBlankRedirectUrl`, and the same refusal seen through the CLI). Not measured: the Cloud-only refusal to change the OIDC issuer URL, quoted from `AuthenticationConfigurationSettingsProvider.ModifyModel`. The section was snapshotted before the run and is byte-identical to that snapshot afterwards; `TestAccAuthenticationConfiguration` and `TestAccAuthorizationServerConfiguration` green; regenerating docs changed only this page and the data source's. |
| `octopusdeploy_authorization_server_configuration` | ✓ | Validated against Octopus 2027.1.1061 on `http://localhost:8081`: the snippet applied (seven hosts) → re-planned empty → took an in-place update (`allow_loopback_redirect_uris` off, punycode, underscore and single-label hosts added) → re-planned empty → destroyed, leaving the settings in place as documented, each step read through `GET /api/configuration/authorization-server/values`; the section was snapshotted before the run and is identical to that snapshot afterwards. `terraform import … authorization-server` adopts all three settings - one the configuration leaves out is taken from the server and plans no change - and any other ID is refused with `There is only one set of Authorization server settings per Octopus Server.` Omitting a setting keeps the server value; `[]` empties the allowlist; order round-trips, because Octopus keeps the section as one JSON document. Provider defect found and fixed: Octopus lower-cases ASCII letters in `allowed_redirect_uri_idn_hosts` as it saves them, so `["Tools.Example.com"]` failed with `Provider produced inconsistent result after apply … .allowed_redirect_uri_idn_hosts[0]: was cty.StringVal("Tools.Example.com"), but now cty.StringVal("tools.example.com")` - the field is now `LowercaseItems` and the engine rejects that element while planning (`TestAccAuthorizationServerConfigurationRejectsUppercaseHost`, and the same refusal seen through the CLI). The measured refusals are now in the schema: `'…': not a valid host name. Enter the host name only, without spaces, wildcards, a scheme, port, path or trailing dot.` for a scheme, port, path, wildcard, space, trailing dot or host over 253 characters, `'…': IP addresses are not supported, enter a host name.`, `'…': already in the list.` for a host the list already holds (compared case-insensitively), `'localhost': loopback hosts are controlled by the localhost setting, not the allowlist.`, and `enter the ASCII form 'xn--bcher-kva.example' instead.` for a domain written with non-ASCII letters. The snippet now writes the six hosts a new instance is seeded with plus one of the author's, because the list is written whole, so an entry left out is removed. Not measured: the refusal to change anything while the `mcp-oauth` feature is off, quoted from `AuthorizationServerConfigurationSettingsProvider.ModifyModel` - the toggle is enabled here and is not exposed to this provider. `TestAccAuthorizationServerConfiguration` and the new rejection test green; regenerating docs changed only this page and the data source's. |
| `octopusdeploy_aws_account` | ✓ | Validated against Octopus 2027.1.1061 on `http://localhost:8081`: two cycles of apply (five resources) → empty re-plan → destroy, an in-place update of every attribute (rename, new description, access key, secret and region, two `environments` written in reverse order, `tenants = []`, `tenant_tags = []`, mode → `Untenanted`) that re-planned empty, and a `terraform import` of an API-created account, which adopts everything except `secret_key` and needs one apply to write that back before the plan is empty; each step read through `GET /api/spaces/Spaces-1/accounts/<id>` and every fixture confirmed absent afterwards. Naming `space_id` was probed in a throwaway space created with the task queue stopped: the account lands there, re-plans empty and destroys with the space, but an account in another space cannot be imported by a provider pointed at a different space (`Cannot import non-existent remote object`), which the import snippet now says. Measured refusals are in the schema: `Access Key is required.` (a whitespace-only key counts as empty), `The following resources were not found: Environments-…` / `… Tenants-…` for ids that do not exist in the account's space, `Resource is not found or it doesn't exist in the current space context.` for a foreign-space id, `'…' is not a valid tag. Tags must be in the form 'TagSetName/TagName' …` and `Unable to find matching tag from canonical tag name …` for `tenant_tags`, and the secret is required on modify as well as create (`Secret Key is required.` when none is sent, unlike the `{"HasValue": false}` keep-the-secret path other account types get). Octopus does not call AWS when the account is saved - `AmazonWebServicesAccountVerifier` runs only for the UI's Test action - so a placeholder key pair stores fine, and `region` is stored unvalidated (`not-a-region` round-trips). `environments`, `tenants` and `tenant_tags` come back in the order written, matching the ordering audit's "safe - JSON document" classification. Two provider defects found and left unfixed (stated in the schema, recorded under "Provider defects" in AGENTS.md): Octopus trims name, access key and region, so a padded value fails with `Provider produced inconsistent result after apply`; and `region = ""` fails the same way (`.region: was cty.StringVal(""), but now null`) - leave the attribute out instead. The snippet now carries the scope fixtures the attributes need (two environments, a tag set with a Tenant-scoped tag, a tenant), the 200-character and unique-in-space name rule, and a note that a tag the account uses cannot be deleted before the account. All four acceptance tests (`…Basic`, `…Minimal`, `…Update`, `…Import`) green on the same instance; `TestAmazonWebServicesAccountResource_UpgradeFromSDK_ToPluginFramework` still cannot run here (registry unreachable). Regenerated docs changed only this page. |
| `octopusdeploy_aws_ecs_cluster_deployment_target` | ✓ | Validated against Octopus 2027.1.1061 on `http://localhost:8081`: the snippet applied (five resources) → re-planned empty → took an in-place update of every attribute (rename, new `cluster_name` and `region`, `assume_role` off with the ARN, session, external id and duration removed, `account_id` → `use_instance_role`) that re-planned empty, then destroyed back to nothing, each step read through `GET /api/spaces/Spaces-1/machines/<id>`, and every fixture confirmed absent afterwards. `terraform import … <machine-id>` of an API-created target adopted everything and planned empty, and applying after it changed nothing. The snippet now also sets `assume_role_external_id` and `assume_role_session_duration_seconds`, and comments carry the two rules it depends on (unique name, roles in the order Octopus reports them). Measured refusals are now in the schema: `Cluster name is required.` / `Cluster name must be between 1 and 255 characters.` / `Cluster name can only contain alphanumeric characters and hyphens.`; `Region is required. Please enter a valid AWS region format (e.g., 'us-east-1').`; `Role ARN cannot be empty.`; `The ARN must be a valid AWS ARN starting with 'arn:'.`; and `The account type 'UsernamePassword' isn't supported for this endpoint. Supported account types are: 'AmazonWebServicesAccount', 'AmazonWebServicesOidcAccount'`. The region is checked by format only (`us-foo-1` stores fine; `eu-west-99`, `us-east-1a`, `US-EAST-1` and `us east 1` are refused), the ARN is never checked against a role, `default_worker_pool_id` is never checked against a pool, and Octopus insists on neither `account_id` nor `use_instance_role` - a target with neither is created and only fails when a step runs. Provider defect stated in the page and left in code: `roles`, `environments` and `tenants` are `TypeList` over relational tables, and although the create and modify responses echo the order sent, a plain read answers `roles` alphabetically ignoring case and the ids numerically, so writing any other order leaves that attribute in every plan forever (`roles = ["zeta-role","alpha-role"]` never reaches an empty plan); `tenant_tags` keeps its order. Octopus defect found while measuring it: a role name differing from one another target in the space already uses only in case is refused with the entity-tracking failure `The instance of entity type 'TargetTag' cannot be tracked …`, reproduced every time with `["zeta-role","Alpha-role"]` after `alpha-role` had been used. `TestAccOctopusDeployAwsEcsClusterDeploymentTargetImport` failed `ImportStateVerify` because Octopus health-checks a new target within seconds (`health_status` `Unknown` → `Unhealthy`, `status_summary`, `has_latest_calamari`), so it now ignores those three as every sibling deployment-target import test does; all five ECS acceptance tests plus the data-source test are green on the same instance. Regenerated docs changed only this page. |
| `octopusdeploy_aws_elastic_container_registry` | ✓ | Validated against Octopus 2027.1.1061 on `http://localhost:8081`: apply (two feeds) → empty re-plan → in-place update of every attribute (new region, new key pair, every `oidc_authentication` field, `subject_keys` written in reverse order, which round-trips as written) → empty re-plan → a swap of the two authentication modes that also re-planned empty → destroy, each step read through `GET /api/spaces/Spaces-1/feeds/<id>` with every fixture confirmed absent afterwards. `terraform import` of an API-created feed needs one apply to write `secret_key`, which Octopus never returns, then plans empty - the import snippet now says so. The schema descriptions carry the measured rules: the name is capped at 44 (`The field Name must be a string with a maximum length of 44.`), `region` only has to be non-empty (`not-a-region` stores), `role_arn`, `session_duration` (omitting it leaves the server default 3600) and the subject-key names are never validated, `oidc_authentication` is ignored wholesale when `access_key` is set, and a modify naming an access key but no secret clears the stored secret. Two provider defects fixed: `Create` returned with no diagnostic when go-octopusdeploy refused the feed, so `region = ""` and a feed with neither key pair nor OIDC failed as `Missing Resource State After Create` - both now report `the required parameter, region is nil or empty` / `… accessKey …`; and `oidc_authentication.subject_keys` was Optional-only while the read always answers a list, so any OIDC registry omitting it ended with `… .oidc_authentication.subject_keys: was null, but now cty.ListValEmpty(cty.String)` - it is now Optional+Computed with `UseStateForUnknown` (`TestAccOctopusDeployAwsEcrFeedWithOIDCDefaultedSubjectKeys`). The four schemas still sharing `GetOidcSubjectKeysSchema` (`azure_container_registry`, `gcs_storage`, `google_container_registry`, Platform Hub feeds) carry that defect. Left unfixed and stated in the schema: Octopus fixes `package_acquisition_location_options` to `ExecutionTarget` and `NotAcquired`, so any other value ends with `new element 1 has appeared`; a padded `access_key` fails the same way because Octopus trims it; and an `access_key` with no `secret_key` creates the registry then fails parsing the response (`the required parameter, secretKey is nil or empty`), leaving a feed Octopus holds and Terraform does not. Octopus's own-credentials ECR feeds (`UseMachineCredentials`) cannot be expressed here. All three ECR acceptance tests green; `TestAwsElasticContainerRegistryResource_UpgradeFromSDK_ToPluginFramework` still cannot run here (registry unreachable). Regenerated docs changed only this page. |
| `octopusdeploy_aws_openid_connect_account` | ✓ | Validated against Octopus 2027.1.1061 on `http://localhost:8081`: two cycles of apply (five resources) → empty re-plan → destroy, an in-place update of every attribute (rename, new description, role ARN, region, `session_duration` 3600 → 7200, all three subject-key lists rewritten, mode → `Tenanted`, then `tenants` and `tenant_tags` cleared to `[]` with the mode back to `TenantedOrUntenanted`) that re-planned empty after each step, and an import of an API-created account carrying every attribute, which needs one apply to write `session_duration` back and then plans empty; each step read through `GET /api/spaces/Spaces-1/accounts/<id>`, with every fixture confirmed absent afterwards. The snippet now creates the fixtures `tenant_tags` needs (tag set, tag, tenant) and comments carry the measured rules: the name is unique in the space (`This account name has already been used. Please choose a different name.`), Octopus trims the role ARN, region and session duration so a padded value never converges, the region is stored unvalidated (`not-a-region` round-trips), the subject keys are checked by nothing (`health_subject_keys = ["target", "project"]` is stored as written), and custom claims cap at ten with separate reserved-name and `https://octopus.com` refusals. Two provider defects found and fixed: `role_arn = ""` crashed the plugin (`nil pointer dereference` in `expandAmazonWebServicesOpenIDConnectAccount`, which threw away the constructor error) and now reports `the required parameter, roleArn is nil or empty`, covered by two new unit tests; and the flatten handed Octopus's text `SessionDuration` to a number attribute, which SDK v2 `d.Set` panics on (`session_duration: '' expected type 'int', got unconvertible type 'string', value: '3600'`) - in the plugin the error was merely discarded, so `session_duration` never reached state and an import could not read it. It is now converted and written only when the configuration names a duration, so omitting it still leaves Octopus's own 3600 in force and the attribute null in state. The four acceptance tests for this resource, all skipped citing that conversion, are un-skipped and green (`…Basic`, `…Update`, `…WithSubjectKeys`, `…Import`); running all four in one `go test` invocation trips this instance's burst limit (`l=100;rpm=1000`), so they pass individually and in pairs. Octopus behaviour now stated in the schema: an account scoped to tenants or tenant tags cannot be `Untenanted` - `SpaceAccount.ChangeTenantedDeploymentContext` rewrites the mode without an error, so `tenants = [...]` with `Untenanted` never reaches an empty plan (measured: `TenantedOrUntenanted` kept, `Untenanted` → `Tenanted`); `Tenanted` with neither is refused with `You must associate this item with tenants to use Tenanted deployment mode.`; an unknown environment or tenant id is refused with `The following resources were not found: …`; a tenant tag that is malformed or names no existing tag with `'…' is not a valid tag. Tags must be in the form 'TagSetName/TagName' …` or `Unable to find matching tag from canonical tag name …`; and a tenant an account still names cannot be deleted first (`The tenant is used on the following accounts: …`), which the snippet's destroy order already handles. Not touched: `TestAccAWSOIDCAccountBasic` in `octopusdeploy/` stays skipped by `SkipCI` and checks an `octopusdeploy_aws_account.` prefix against an `octopusdeploy_aws_openid_connect_account` config, so it would fail on the prefix even un-skipped. Regenerated docs changed only this page. |
| `octopusdeploy_azure_cloud_service_deployment_target` | ✓ | Validated against Octopus 2027.1.1061 on `http://localhost:8081` as far as the platform allows: the snippet plans (3 resources), its fixtures apply (`Accounts-397`, `Environments-1686`) and destroy back to nothing, both confirmed 404 through the API, but the target itself cannot be created - Azure cloud service deployment targets have been retired, so the create is refused with ``Unable to determine type to deserialize. CommunicationStyle `AzureCloudService` does not map to a known type. Valid values: AwsEcsCluster, Kubernetes, AzureServiceFabricCluster, AzureWebApp, None, KubernetesTentacle, TentaclePassive, OfflineDrop, TentacleActive, Ssh, StepPackage``. Nothing restores the type: the server has no `IDeploymentTargetTypeProvider` or `EndpointResource` for it, and `azure_cloud_service_legacy_mode` cannot be a way out because `GET /api/deprecationsconfiguration` answers 404 here (the feature is off) and no server code reads that flag. This is the one snippet that can only be validated by plan plus a fixture apply/destroy, not by apply of the resource itself. The page description now carries that finding with the measured message and the Azure target types a current server does accept; the snippet says the same and shows `slot`, `swap_if_possible`, `use_current_instance_count` and `default_worker_pool_id` as comments; `import.sh` says there is nothing to import on a current server. The seven undocumented attributes gained descriptions - states what they hold, not measured rules, because the create is refused before any of them is validated. `TestProvider` (SDK schema `InternalValidate`) green; regenerated docs changed only this page (nested data-source attributes never render descriptions, so the plural data source's page is untouched and stays unverified). Not done: the resource is not marked deprecated in the schema - a `DeprecationMessage` would warn on every plan and is a decision for a maintainer. |
| `octopusdeploy_azure_container_registry` | ✓ | Validated against Octopus 2027.1.1061 on `http://localhost:8081`: two cycles of apply (three registries - a registry user, an OIDC registry and an anonymous one) → empty re-plan → destroy, an in-place update of every attribute (rename, new `feed_uri`, new credentials, `download_attempts` 3 → 4, back off 15 → 20, `registry_path` dropped, `subject_keys` written in reverse order, and the anonymous registry switched to OIDC with `subject_keys` left out) that re-planned empty, and a `terraform import` of an API-created feed which adopts everything except `password` and needs one apply to write that back before the plan is empty; each step read through `GET /api/spaces/Spaces-1/feeds/<id>`, with every fixture confirmed absent afterwards. Measured and now in the schema: the name is capped at 44 (`The field Name must be a string with a maximum length of 44.`) and unique in the space (`A feed with this name already exists. Please choose a different name.`); `feed_uri` must be a non-empty valid URI (`The FeedUri field is required.`, `The Feed URL must be a valid URI`) and Octopus trims it, so a padded value fails the inconsistent-result way; `registry_path` and `api_version` are stored unvalidated and untrimmed; nothing contacts the registry while the feed is saved. Octopus honours `oidc_authentication` only for a registry that names no `username`, on create and on modify, so a configuration naming both lost the block and failed with `.oidc_authentication: was cty.ObjectVal(…) but now null` - the schema now refuses that combination while planning (`Attribute "username" cannot be specified when "oidc_authentication" is specified`), and switching between a username/password pair, OIDC and no credentials works when the old mode's attributes are all removed in the same apply. Four provider defects found and fixed: `subject_keys` was Optional-only while the read always answers a list (`was null, but now cty.ListValEmpty(cty.String)`); `Create` threw away the client-library error, so a username with no password failed as `Missing Resource State After Create` and now reports `the required parameter, password is nil or empty`; `Update` used the constructor's result before checking its error, so removing `password` from an authenticated registry **crashed the plugin**; and `download_attempts = 0` was never sent, so the server default answered and the apply failed - both download attributes now carry the measured bounds (1 to 5, 0 to 3600). Not fixed, and stated nowhere the author will see it: importing a Docker-typed feed warns that it will be converted, but the conversion always fails with `the required parameter, password is nil or empty` because it rebuilds the credentials from a read that never returns a secret, so the feed stays `Docker`. Seven acceptance tests green here (two existing, plus defaulted `subject_keys`, mode switching, and the three refusals); `TestAzureContainerRegistryResource_UpgradeFromSDK_ToPluginFramework` still cannot run here (registry unreachable). The destroy check helper filtered on the non-existent type `octopusdeploy_azure_container_registry_feed` and so verified nothing; it now names the real type. Regenerated docs changed only this page. |
| `octopusdeploy_azure_devops_issue_tracker_configuration` | ✓ | Validated against Octopus 2027.1.1061 on `http://localhost:8081`: the snippet applied (two connections) → re-planned empty → destroyed, leaving the settings as documented, each step read through `GET /api/configuration/issuetracker-azuredevops-v2/values`; a connection written through the API was imported with the ID `issuetracker-azuredevops-v2`, needed one apply to write its personal access token back and then planned empty, and any other import ID is refused (`There is only one set of Azure DevOps issue tracker settings per Octopus Server.`). The snippet now names two connections and carries the rules it depends on. Measured and now in the schema: Octopus gives every connection a 32-character Id and the provider matches configured connections by `base_url`, so naming a URL that already exists keeps that Id and its stored token - a configuration naming only `base_url` adopts the connection Octopus holds, prefix and all - while a new URL makes a new connection whose token is gone (`PersonalAccessToken.HasValue: false`); the list is written whole, so a connection left out of it is removed and `[]` removes them all; nothing checks the URL itself (`""`, an omitted value, `  https://dev.azure.com/slug  ` and `not a url` all store verbatim) and Octopus never contacts Azure DevOps when the section is saved, so a placeholder token only fails when a work item is read; `personal_access_token` is never returned, so leaving it out keeps the stored token while Terraform forgets it and `""` clears it; Octopus always answers a `ReleaseNoteOptions` object, so omitting it keeps the stored prefix, and a `release_note_prefix = ""` is stored as null while state keeps the empty string. The section read `{"Connections":[],"IsEnabled":false}` before the run and is byte-identical to that after it. Provider defect found and fixed: two connections naming the same `base_url` are accepted by Octopus and each gets its own Id, which the provider cannot match back to the configuration, so the apply failed with `Provider produced inconsistent result after apply … .connections: inconsistent values for sensitive attribute` - the engine now refuses a repeated key while planning (`configurationUniqueKey`, `TestAccAzureDevOpsIssueTrackerConfigurationRejectsDuplicateBaseUrl`), which covers the `connection_name` lists of the Jira Service Management and ServiceNow sections too; those two suites, the GitHub issue tracker suite and this section's test are green on the same instance, and all three sections were compared against pre-test snapshots and found unchanged. Regenerated docs changed this page, its data source's, and the wording of every configuration-section data-source preamble (see the data-source row). |
| `octopusdeploy_azure_openid_connect` | ✓ | Validated against Octopus 2027.1.1061 on `http://localhost:8081`: the snippet (the account plus its environment, tag set, tag and tenant fixtures) applied → re-planned empty → description, `azure_environment` (AzureCloud → AzureUSGovernment with both endpoints) and `execution_subject_keys` modified and read back through `GET /api/Spaces-1/accounts/{id}` → destroyed, leaving no account, tenant, environment or tag set in `Spaces-1`; an account created through the API imported by its own ID and the next plan was empty with the audience, environment, endpoints and scope all read back. Three provider defects found and fixed in `octopusdeploy/schema_azure_oidc_account.go`: `azure_environment` was in the schema but never written, so it did nothing and every plan asked for it (`+ azure_environment = "AzureChinaCloud"` forever); `audience` was never written either, so a configured audience was ignored and Octopus's own default landed in state - the legacy SDK test skipped with the reason `audience is not set on initial creation` no longer skips and is green, with a non-default audience in its config and no `ImportStateVerifyIgnore` on the import test; and `audience` was Optional-only while Octopus always answers a value, so omitting it never converged (`- audience = "api://AzureADTokenExchange" -> null` on every plan) - it is now Optional+Computed. Measured and now in the schema descriptions: Octopus GUID-checks the three identifiers (`Application ID should be a GUID in the format 'xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx'.`) and trims name, identifiers, endpoints and description; naming an environment makes Octopus require both endpoints and, while it holds one, refuse a write that drops either, and the environment cannot be cleared from Terraform at all - dropping it is a no-op; the environment name and the subject keys are stored unchecked (`AzureNotReal` and `nonsense` round-trip) and Octopus never contacts Azure; a name is unique per space, capped at 200; an account naming tenants or tenant tags cannot be `Untenanted` - Octopus rewrites it to `Tenanted` silently and the plan never empties - while `Tenanted` without either is refused; environment and tenant IDs and canonical tag names must exist and round-trip in the order written. Still not expressible here: Octopus's ten custom claims (`Custom claims must be 10 or fewer.`), which `octopusdeploy_aws_openid_connect_account` does accept. Regenerated docs changed only this page. |
| `octopusdeploy_azure_service_fabric_cluster_deployment_target` | ✓ | Validated against Octopus 2027.1.1061 on `http://localhost:8081`: three cycles of apply → empty re-plan → destroy (one environment plus the target for the main snippet, one more target for each commented variant), an in-place update of every attribute (rename, new endpoint, `SecureClientCertificate` → `Unsecure` with the thumbprint and certificate variable removed, `is_disabled`, `TenantedOrUntenanted`, then `SecureAzureAD` with a username and password), and a `terraform import` of an API-created target whose configuration mirrors what Octopus reports, which planned empty at once; each step read through `GET /spaces/Spaces-1/machines/<id>`, every fixture confirmed absent afterwards and a throwaway space (`Spaces-325`) emptied and deleted after the API probes. None of the ten endpoint attributes had a description; all ten now carry the measured rules, and the resource description carries the rest. Measured refusals: `ConnectionEndpoint: 'Connection Endpoint' must not be empty.`, `ServerCertThumbprint: 'Server Cert Thumbprint' must not be empty.` and `ClientCertVariable: 'Client Cert Variable' must not be empty.` for `SecureClientCertificate`, `AadCredentialType: 'Azure AD Credential Type' must be equal to 'UserCredential'.` plus the username and password refusals for `SecureAzureAD`, and `'Azure AD User Credential Password' must not be empty.` when a configured password is removed from a `SecureAzureAD` target. `security_mode` defaults to `Unsecure` and `aad_credential_type` to `ClientCredential` when omitted, a value outside either enum fails in JSON conversion, and nothing checks the endpoint as a URI (`not a uri!!` stores), the thumbprint as hex, the store location/name (`NotALocation`/`Bogus` round-trip; a step gets `LocalMachine`/`My` when empty) or that `client_certificate_variable` names an existing variable. Secrets run both ways: `aad_user_credential_password` is never returned so an import cannot read it, while `aad_client_credential_secret` is stored and answered as plain text, so an import puts it into state. Every other endpoint attribute is Optional+Computed, so removing one from the configuration does not clear it - an update that dropped the thumbprint left the old value in Octopus. The ordering defect of the SDK deployment-target family is now stated on this page with what the probes showed: `roles` always come back alphabetically ignoring case, so writing them any other way leaves the plan permanently non-empty, while the environment ids come back by number after a create and in the order a later modify sent them; a role differing only in case from one another target already uses reproduces the `TargetTag` entity-tracking failure here too. The server trims name, endpoint, thumbprint and the credential strings, and SDK v2 tolerates the difference instead of failing, so a padded value never reaches an empty plan. Octopus health-checks a new target within seconds (`Health` tasks, `health_status` `Unknown` → `Unhealthy`), and `machine_policy_id` is validated (`Resource is not found or it doesn't exist in the current space context.`) while an unknown environment is `The following resources were not found: Environments-…`. Provider defect found and left unfixed: the `endpoint` block the page documents cannot be written at all - `getEndpointSchema()` rejects `AzureServiceFabricCluster` as a `communication_style` during validation, before any call - and the resource ignores it anyway. The snippet now shows `SecureClientCertificate` with the two commented variants (`Unsecure` and `SecureAzureAD`) each validated by uncommenting them; `terraform fmt -check` is clean. All four acceptance tests (`…Basic`, `…Minimal`, `…Update`, `…Import`) green on the same instance; regenerating docs changed only this page. |
| `octopusdeploy_azure_service_principal` | ✓ | Validated against Octopus 2027.1.1061 on `http://localhost:8081`: the snippet applied (five resources) → re-planned empty → took an in-place update of every attribute (rename, new description, all three GUIDs, new password, mode → `TenantedOrUntenanted`) that re-planned empty → cleared the scope with `environments = []`, `tenants = []`, `tenant_tags = []` and `Untenanted`, which re-planned empty → destroyed, each step read through `GET /api/spaces/Spaces-1/accounts/<id>` and every fixture confirmed absent afterwards. The commented sovereign-cloud lines were validated by uncommenting them: apply → empty plan → remove all three, which Octopus answers `null` for → empty plan → put them back → empty plan → destroy. `terraform import` of the same account reads everything except `password` and needs one apply to write that back before the plan is empty, and an id naming another account type now reports `account Accounts-… is a UsernamePassword account, which this resource cannot manage` instead of crashing. Three provider defects found and fixed in `octopusdeploy/schema_azure_service_principal_account.go` and `octopusdeploy/resource_azure_service_principal_account.go`: `azure_environment` was in the schema but never sent, so Octopus stored no isolated cloud while every plan asked for `+ azure_environment = "AzureUSGovernment"` forever, and applying over an account that Octopus had configured cleared the environment it held; it is now written, and declared Optional rather than Computed, because the two endpoints are Optional-only so the Computed form left a permanently failing update (`Active Directory Endpoint Base Uri can't be empty if an isolated Azure Environment was selected`) once any configuration dropped them; the expand discarded the client constructor's error; and the read asserted the account type unchecked, which **crashed the plugin** on a wrong-type import (`panic: interface conversion: accounts.IAccount is *accounts.UsernamePasswordAccount, not *accounts.AzureServicePrincipalAccount`). Naming an environment without both endpoints is now refused while planning. Measured and now in the schema: the three IDs must be GUIDs (`… ID should be a GUID in the format 'xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx'.`, written without hyphens refused, mixed case accepted); the name is unique in the space (`This account name has already been used. Please choose a different name.`) and capped at 200 (`Name is too long. Maximum length is 200 characters.`); Octopus trims the name, description, the three IDs and both endpoints, so a padded value never reaches an empty plan; it checks neither endpoint as a URI (`not a uri` stores) nor the environment name (`AzureNotReal` round-trips), and never contacts Azure on save, so a placeholder password stores until a step runs; a scope id the space does not hold is refused (`The following resources were not found: Environments-…`) and one from another space with `Resource is not found or it doesn't exist in the current space context.`, while a `tenant_tags` entry must name an existing canonical tag; an account naming tenants or tenant tags cannot be `Untenanted` - Octopus rewrites it to `Tenanted` without an error, so that configuration never converges - and `Tenanted` with neither is refused; the password cannot be cleared (`Password: {"HasValue": false}` and a write naming no password both answer `Must provide a Azure Service Principal key/password.`, though a blank `NewValue` stores); the scope lists sit in the account document so they round-trip in the order written, `[]` clears them, and removing the attribute does not, because it is computed. Not measured, quoted from `AzureServicePrincipalAccountDetails`: the `https://login.windows.net/` authority default and the contributed `Octopus.Action.Azure.*` variables. Three new unit tests plus `TestAccOctopusDeployAzureServicePrincipalAccountAzureEnvironment` and `…EnvironmentNeedsBothEndpoints` green, as are the five existing Framework tests and the legacy SDK test; `terraform fmt -check` is clean on the snippet and regenerating docs changed only this page. |
| `octopusdeploy_azure_subscription_account` | | |
| `octopusdeploy_azure_web_app_deployment_target` | | |
| `octopusdeploy_build_information` | | |
| `octopusdeploy_built_in_feed` | | |
| `octopusdeploy_built_in_rate_limiting_policy` | | |
| `octopusdeploy_built_in_trigger` | | |
| `octopusdeploy_certificate` | | |
| `octopusdeploy_channel` | | |
| `octopusdeploy_cloud_region_deployment_target` | | |
| `octopusdeploy_community_step_template` | | |
| `octopusdeploy_dashboard_configuration` | | |
| `octopusdeploy_deployment_freeze` | | |
| `octopusdeploy_deployment_freeze_project` | | |
| `octopusdeploy_deployment_freeze_tenant` | | |
| `octopusdeploy_deployment_target_tag` | | |
| `octopusdeploy_deprecations_configuration` | | |
| `octopusdeploy_docker_container_registry` | | |
| `octopusdeploy_dynamic_worker_pool` | | |
| `octopusdeploy_entra_id_authentication_configuration` | | |
| `octopusdeploy_environment` | | |
| `octopusdeploy_environment_sort_order` | | |
| `octopusdeploy_event_retention_configuration` | | |
| `octopusdeploy_external_feed_create_release_trigger` | | |
| `octopusdeploy_feature_configuration` | | |
| `octopusdeploy_feature_flag` | | |
| `octopusdeploy_gcp_account` | | |
| `octopusdeploy_gcp_openid_connect_account` | | |
| `octopusdeploy_gcs_storage_feed` | | |
| `octopusdeploy_generic_oidc_account` | | |
| `octopusdeploy_generic_oidc_authentication_configuration` | | |
| `octopusdeploy_git_commit_signing_configuration` | | |
| `octopusdeploy_git_credential` | | |
| `octopusdeploy_git_trigger` | | |
| `octopusdeploy_github_connection` | | |
| `octopusdeploy_github_issue_tracker_configuration` | | |
| `octopusdeploy_github_repository_feed` | | |
| `octopusdeploy_gitlab_connection` | | |
| `octopusdeploy_google_container_registry` | | |
| `octopusdeploy_google_workspace_authentication_configuration` | | |
| `octopusdeploy_guest_authentication_configuration` | | |
| `octopusdeploy_helm_feed` | | |
| `octopusdeploy_insights_report` | | |
| `octopusdeploy_jira_integration_configuration` | | |
| `octopusdeploy_jira_service_management_integration_configuration` | | |
| `octopusdeploy_kubernetes_agent_deployment_target` | | |
| `octopusdeploy_kubernetes_agent_worker` | | |
| `octopusdeploy_kubernetes_cluster_deployment_target` | | |
| `octopusdeploy_kubernetes_monitor` | | |
| `octopusdeploy_ldap_authentication_configuration` | | |
| `octopusdeploy_library_variable_set` | | |
| `octopusdeploy_license` | | |
| `octopusdeploy_lifecycle` | | |
| `octopusdeploy_listening_tentacle_deployment_target` | | |
| `octopusdeploy_listening_tentacle_worker` | | |
| `octopusdeploy_machine_configuration` | | |
| `octopusdeploy_machine_policy` | | |
| `octopusdeploy_machine_proxy` | | |
| `octopusdeploy_maintenance_configuration` | | |
| `octopusdeploy_maven_feed` | | |
| `octopusdeploy_mcp_configuration` | | |
| `octopusdeploy_npm_feed` | | |
| `octopusdeploy_nuget_feed` | | |
| `octopusdeploy_oci_registry_feed` | | |
| `octopusdeploy_octopus_approvals_configuration` | | |
| `octopusdeploy_octopus_id_authentication_configuration` | | |
| `octopusdeploy_offline_package_drop_deployment_target` | | |
| `octopusdeploy_okta_authentication_configuration` | | |
| `octopusdeploy_open_telemetry_trace_file_export_configuration` | | |
| `octopusdeploy_parent_environment` | | |
| `octopusdeploy_performance_configuration` | | |
| `octopusdeploy_platform_hub_aws_account` | | |
| `octopusdeploy_platform_hub_aws_openid_connect_account` | | |
| `octopusdeploy_platform_hub_azure_oidc_account` | | |
| `octopusdeploy_platform_hub_azure_service_principal_account` | | |
| `octopusdeploy_platform_hub_azure_subscription_account` | | |
| `octopusdeploy_platform_hub_certificate` | | |
| `octopusdeploy_platform_hub_feed` | | |
| `octopusdeploy_platform_hub_gcp_account` | | |
| `octopusdeploy_platform_hub_gcp_openid_connect_account` | | |
| `octopusdeploy_platform_hub_generic_oidc_account` | | |
| `octopusdeploy_platform_hub_git_credential` | | |
| `octopusdeploy_platform_hub_github_connection` | | |
| `octopusdeploy_platform_hub_ssh_key_git_credential` | | |
| `octopusdeploy_platform_hub_username_password_account` | | |
| `octopusdeploy_platform_hub_version_control_anonymous_settings` | | |
| `octopusdeploy_platform_hub_version_control_github_settings` | | |
| `octopusdeploy_platform_hub_version_control_library_settings` | | |
| `octopusdeploy_platform_hub_version_control_username_password_settings` | | |
| `octopusdeploy_polling_subscription_id` | | |
| `octopusdeploy_polling_tentacle_deployment_target` | | |
| `octopusdeploy_polling_tentacle_worker` | | |
| `octopusdeploy_process` | | |
| `octopusdeploy_process_child_step` | | |
| `octopusdeploy_process_child_steps_order` | | |
| `octopusdeploy_process_step` | | |
| `octopusdeploy_process_steps_order` | | |
| `octopusdeploy_process_templated_child_step` | | |
| `octopusdeploy_process_templated_step` | | |
| `octopusdeploy_project` | | |
| `octopusdeploy_project_auto_create_release` | | |
| `octopusdeploy_project_deployment_freeze` | | |
| `octopusdeploy_project_deployment_target_trigger` | | |
| `octopusdeploy_project_group` | | |
| `octopusdeploy_project_scheduled_trigger` | | |
| `octopusdeploy_project_versioning_strategy` | | |
| `octopusdeploy_pypi_feed` | | |
| `octopusdeploy_retention_default_configuration` | | |
| `octopusdeploy_retention_schedule_configuration` | | |
| `octopusdeploy_rollout_group` | | |
| `octopusdeploy_runbook` | | |
| `octopusdeploy_runbook_snapshot` | | |
| `octopusdeploy_s3_feed` | | |
| `octopusdeploy_scoped_user_role` | | |
| `octopusdeploy_script_module` | | |
| `octopusdeploy_server_configuration` | | |
| `octopusdeploy_server_node` | | |
| `octopusdeploy_service_account_oidc_identity` | | |
| `octopusdeploy_servicenow_integration_configuration` | | |
| `octopusdeploy_signing_key_configuration` | | |
| `octopusdeploy_smtp_configuration` | | |
| `octopusdeploy_space` | | |
| `octopusdeploy_space_default_lifecycle_release_retention_policy` | | |
| `octopusdeploy_space_default_lifecycle_tentacle_retention_policy` | | |
| `octopusdeploy_space_default_runbook_retention_policy` | | |
| `octopusdeploy_ssh_connection_deployment_target` | | |
| `octopusdeploy_ssh_connection_worker` | | |
| `octopusdeploy_ssh_key_account` | | |
| `octopusdeploy_ssh_key_git_credential` | | |
| `octopusdeploy_ssh_known_host` | | |
| `octopusdeploy_static_worker_pool` | | |
| `octopusdeploy_step_template` | | |
| `octopusdeploy_subscription` | | |
| `octopusdeploy_tag` | | |
| `octopusdeploy_tag_set` | | |
| `octopusdeploy_tag_set_sort_order` | | |
| `octopusdeploy_team` | | |
| `octopusdeploy_telemetry_configuration` | | |
| `octopusdeploy_tenant` | | |
| `octopusdeploy_tenant_common_variable` | | |
| `octopusdeploy_tenant_project` | | |
| `octopusdeploy_tenant_project_variable` | | |
| `octopusdeploy_tentacle_certificate` | | |
| `octopusdeploy_token_account` | | |
| `octopusdeploy_upgrade_configuration` | | |
| `octopusdeploy_user` | | |
| `octopusdeploy_user_api_key` | | |
| `octopusdeploy_user_role` | | |
| `octopusdeploy_username_password_account` | | |
| `octopusdeploy_username_password_authentication_configuration` | | |
| `octopusdeploy_variable` | | |
| `octopusdeploy_web_portal_configuration` | | |
| `octopusdeploy_webhook_trigger` | | |
| `octopusdeploy_worker_pool_sort_order` | | |

## Data sources

| Data source | Verified | Notes |
|---|---|---|
| `octopusdeploy_accounts` | | |
| `octopusdeploy_approval_rules` | | |
| `octopusdeploy_archive_limit_configuration` | | |
| `octopusdeploy_argocd_gateways` | | |
| `octopusdeploy_audit_stream_configuration` | | |
| `octopusdeploy_authentication_configuration` | ✓ | Validated against Octopus 2027.1.1061 on `http://localhost:8081`: `data "octopusdeploy_authentication_configuration" "example" {}` with an output applied cleanly and re-planned empty, reporting every attribute exactly as `GET /api/configuration/authentication/values` had just answered it - `trusted_redirect_urls` in server order, `cookie_domain`, the expiry pair at 1 and 1096, and `oidc_issuer_url` null inside `oidc_configuration_settings`. The snippet was already self-contained, so nothing was changed for it; the descriptions are shared with the resource and now carry the same measured rules (see the resource row). |
| `octopusdeploy_authorization_server_configuration` | | |
| `octopusdeploy_aws_ecs_cluster_deployment_targets` | | |
| `octopusdeploy_azure_cloud_service_deployment_targets` | | |
| `octopusdeploy_azure_devops_issue_tracker_configuration` | ✓ | Validated in the same run as the resource against Octopus 2027.1.1061 on `http://localhost:8081`: `data "octopusdeploy_azure_devops_issue_tracker_configuration" "example" {}` planned the whole section - `connections = []`, `id = "issuetracker-azuredevops-v2"`, `is_enabled = false` against the empty section, and both live connections with their `base_url` and `release_note_options` once they existed. The data source has no `personal_access_token` attribute at all, so it cannot leak or lose a token; each connection's `base_url` and `release_note_options` descriptions now carry the rules measured for the resource. The preamble also read `Reads the azure DevOps issue tracker settings…`: the engine lower-cased the first letter of the section title, which mangles every brand name (`lDAP authentication`, `gitHub issue tracker`, `mCP settings`, `google Workspace authentication`), so it now uses the title as written. That changes only wording, on all 25 configuration-section data-source pages. |
| `octopusdeploy_azure_service_fabric_cluster_deployment_targets` | | |
| `octopusdeploy_azure_web_app_deployment_targets` | | |
| `octopusdeploy_build_information` | | |
| `octopusdeploy_built_in_feed` | | |
| `octopusdeploy_built_in_triggers` | | |
| `octopusdeploy_certificates` | | |
| `octopusdeploy_channels` | | |
| `octopusdeploy_cloud_region_deployment_targets` | | |
| `octopusdeploy_community_step_template` | | |
| `octopusdeploy_dashboard_configuration` | | |
| `octopusdeploy_deployment_freezes` | | |
| `octopusdeploy_deployment_target_tags` | | |
| `octopusdeploy_deployment_targets` | | |
| `octopusdeploy_deprecations_configuration` | | |
| `octopusdeploy_entra_id_authentication_configuration` | | |
| `octopusdeploy_environments` | | |
| `octopusdeploy_event_retention_configuration` | | |
| `octopusdeploy_external_feed_create_release_triggers` | | |
| `octopusdeploy_feature_configuration` | | |
| `octopusdeploy_feature_flags` | | |
| `octopusdeploy_feeds` | | |
| `octopusdeploy_gcp_openid_connect_accounts` | | |
| `octopusdeploy_generic_oidc_authentication_configuration` | | |
| `octopusdeploy_git_commit_signing_configuration` | | |
| `octopusdeploy_git_credentials` | | |
| `octopusdeploy_git_triggers` | | |
| `octopusdeploy_github_connections` | | |
| `octopusdeploy_github_issue_tracker_configuration` | | |
| `octopusdeploy_gitlab_connections` | | |
| `octopusdeploy_google_workspace_authentication_configuration` | | |
| `octopusdeploy_guest_authentication_configuration` | | |
| `octopusdeploy_insights_reports` | | |
| `octopusdeploy_jira_integration_configuration` | | |
| `octopusdeploy_jira_service_management_integration_configuration` | | |
| `octopusdeploy_kubernetes_agent_deployment_targets` | | |
| `octopusdeploy_kubernetes_agent_workers` | | |
| `octopusdeploy_kubernetes_cluster_deployment_targets` | | |
| `octopusdeploy_ldap_authentication_configuration` | | |
| `octopusdeploy_library_variable_sets` | | |
| `octopusdeploy_license` | | |
| `octopusdeploy_lifecycles` | | |
| `octopusdeploy_listening_tentacle_deployment_targets` | | |
| `octopusdeploy_machine` | | |
| `octopusdeploy_machine_configuration` | | |
| `octopusdeploy_machine_policies` | | |
| `octopusdeploy_machine_proxies` | | |
| `octopusdeploy_maintenance_configuration` | | |
| `octopusdeploy_mcp_configuration` | | |
| `octopusdeploy_octopus_approvals_configuration` | | |
| `octopusdeploy_octopus_id_authentication_configuration` | | |
| `octopusdeploy_offline_package_drop_deployment_targets` | | |
| `octopusdeploy_okta_authentication_configuration` | | |
| `octopusdeploy_open_telemetry_trace_file_export_configuration` | | |
| `octopusdeploy_parent_environments` | | |
| `octopusdeploy_performance_configuration` | | |
| `octopusdeploy_platform_hub_azure_subscription_accounts` | | |
| `octopusdeploy_platform_hub_certificates` | | |
| `octopusdeploy_platform_hub_feeds` | | |
| `octopusdeploy_platform_hub_gcp_openid_connect_accounts` | | |
| `octopusdeploy_platform_hub_github_connections` | | |
| `octopusdeploy_platform_hub_ssh_key_git_credentials` | | |
| `octopusdeploy_platform_hub_version_control_settings` | | |
| `octopusdeploy_polling_tentacle_deployment_targets` | | |
| `octopusdeploy_polling_tentacle_workers` | | |
| `octopusdeploy_project_deployment_target_triggers` | | |
| `octopusdeploy_project_groups` | | |
| `octopusdeploy_project_scheduled_triggers` | | |
| `octopusdeploy_projects` | | |
| `octopusdeploy_retention_default_configuration` | | |
| `octopusdeploy_retention_schedule_configuration` | | |
| `octopusdeploy_rollout_groups` | | |
| `octopusdeploy_runbook_snapshots` | | |
| `octopusdeploy_runbooks` | | |
| `octopusdeploy_script_modules` | | |
| `octopusdeploy_server_configuration` | | |
| `octopusdeploy_server_nodes` | | |
| `octopusdeploy_service_account_oidc_identity` | | |
| `octopusdeploy_servicenow_integration_configuration` | | |
| `octopusdeploy_signing_key_configuration` | | |
| `octopusdeploy_smtp_configuration` | | |
| `octopusdeploy_space` | | |
| `octopusdeploy_space_default_lifecycle_release_retention_policy` | | |
| `octopusdeploy_space_default_lifecycle_tentacle_retention_policy` | | |
| `octopusdeploy_space_default_runbook_retention_policy` | | |
| `octopusdeploy_spaces` | | |
| `octopusdeploy_ssh_connection_deployment_targets` | | |
| `octopusdeploy_ssh_key_git_credentials` | | |
| `octopusdeploy_ssh_known_hosts` | | |
| `octopusdeploy_step_template` | | |
| `octopusdeploy_tag_sets` | | |
| `octopusdeploy_teams` | | |
| `octopusdeploy_telemetry_configuration` | | |
| `octopusdeploy_tenant_projects` | | |
| `octopusdeploy_tenants` | | |
| `octopusdeploy_upgrade_configuration` | | |
| `octopusdeploy_user_api_keys` | | |
| `octopusdeploy_user_roles` | | |
| `octopusdeploy_username_password_authentication_configuration` | | |
| `octopusdeploy_users` | | |
| `octopusdeploy_variables` | | |
| `octopusdeploy_web_portal_configuration` | | |
| `octopusdeploy_webhook_triggers` | | |
| `octopusdeploy_worker_pools` | | |
| `octopusdeploy_workers` | | |
