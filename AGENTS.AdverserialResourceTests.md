# Adversarial resource tests

This file captures the state of adversarial tests performed against the resources and data sources
exposed by this provider. An adversarial test deliberately tries to break a resource or data source,
for example with unusual or invalid input, out-of-band changes made in Octopus, reordered
collections, imports, and edge cases in create, update and delete. It goes beyond checking the
happy path. Record in the "Verified" column whether an entry has been tested this way. Use "Notes"
for what was tried and what was found.

The lists were taken from the provider's registered schema: 170 resources and 114 data sources.
A name that appears in both tables is a separate resource and data source, and each is tested on its own.

## Resources

| Resource | Verified | Notes | Judge Results | Judge Notes |
|---|---|---|---|---|
| `octopusdeploy_approval_rule` | ✓ | **Tested 2026-12-25** on the local server (`http://localhost:8081`, `0.0.0-local`): about 60 cases, run with Terraform against a build of the old code and one of the new, plus direct API probes.<br>**Security relevant, fixed:** (1) an approver removed from the configuration (`approving_user_ids` or `approving_team_ids` left out) planned no change and **could still approve**, and an approver added in Octopus was not shown. Leaving out the approvers or the scopes now means "none", so both appear in the plan and are removed. (2) While Octopus Approvals is disabled, Octopus answers 404 for every rule: a refresh dropped them all from the state, and after approvals were enabled again the apply failed because the names were taken. The same happened to a rule whose scopes were edited with version 2 of the API. The rule now stays in the state with a warning, and a destroy, update, create or import says what is wrong.<br>**Other defects fixed:** (3) destroying 50 rules with `-parallelism=40` failed with 26 to 33 errors in three of three runs, because concurrent deletes deadlock in Octopus and the retries ran out; deletes are now sent one at a time (0 errors, 16 s instead of 35 to 40 s); (4) two identical scopes, or a tag named twice, made import and refresh fail with `Duplicate Set Element`; (5) a changed `space_id` planned an update that Octopus refuses, it now replaces the rule; (6) `Provider produced inconsistent result after apply`, with the rule left in Octopus, for a padded `name` or `description`, for IDs in another case and for a blank `space_id`; (7) the same for tag names, which are now refused while planning; (8) destroying a rule that was already deleted failed; (9) a rule in another space could not be imported, now `<space-id>:<id>` works; (10) importing `../projects/Projects-1` stored a project as a rule.<br>**Earlier or clearer errors:** null, blank and empty values, a rule without approvers, an enabled rule without scopes and scopes that contradict `scoping_strategy` are refused while planning. `scoping_strategy` is known in the plan.<br>**Behaviour change:** a configuration that relied on approvers or scopes set outside Terraform now plans their removal.<br>**No defect found:** names that are too long, `all`, repeated or with emoji; tags of the wrong scope; projects and teams of another space; a deleted project, which disables the rule in Octopus and is shown as drift; switching between ID and tag scopes; concurrent creates and updates. IDs in another case still gate deployments (checked with the approval preview of Octopus).<br>**Not fixed:** the resource cannot express version 2 scopes or more than one approval group. Octopus accepts a rule that needs more approvals than it has approvers, so nothing can be approved; this is documented on `minimum_approvers_required`. Worth reporting upstream: the deadlock of concurrent deletes, and a blank tag in a scope, which is answered with `Object reference not set to an instance of an object`.<br>**Tests:** `octopusdeploy_framework/resource_approval_rule_adversarial_test.go`; its tests for the defects fail on the old code. All approval rule tests pass, and the documented example went through apply, update, import and destroy. Failing in the wider run, and not because of this change: 18 `UpgradeFromSDK` tests, which cannot download the old provider, and `TestEveryRequestGoesToTheSpaceOfTheResource` for `octopusdeploy_project`, which fails on the old code too. | | |
| `octopusdeploy_archive_limit_configuration` | ✓ | **Tested 2026-12-25** on the local server (`http://localhost:8081`, `0.0.0-local`): about 30 cases, run with Terraform against a build of the old code and one of the new, plus direct API calls.<br>**Security relevant, fixed:** Octopus multiplies the gigabytes by 2^30 without checking for overflow. `17179869185` was stored as a limit of 1 GB, and `17179869189` as 5 GB, and only then did the apply fail with an inconsistent result. Other large numbers, `0` and `-1` were refused during the apply. Both attributes now accept 1 to 8589934591 and refuse the rest while planning, or before the write when the value is only known during the apply.<br>**Fixed for every configuration section:** (1) Two resources that each manage one of the limits overwrote each other in every apply (8 of 8), and the apply failed. The provider now locks the section while it reads and writes it. (2) A limit that the configuration leaves out was written back from the state, which undid a change made in Octopus between the plan and the apply, or with `-refresh=false`. It is no longer written.<br>**Held up:** both ends of the range, a number as text, `null`, an empty resource, removing an attribute, drift, import, import of a wrong ID, destroy (keeps the limits), a wrong API key, and state written by the old build.<br>**Not fixed:** two Terraform runs at the same moment can still lose a write (8 of 8 when started together), because Octopus has no version check here. The run that lost fails, and the next plan shows the difference. The overflow itself is a defect in Octopus (`ArchiveLimitConfigurationSettings.ModifyModel`).<br>**Not tried through Terraform:** a user without `AdministerSystem`. The provider already failed to load for the test users, which had no access to a space. The API answers them 403 and changes nothing.<br>Tests: `resource_archive_limit_adversarial_test.go`. The three acceptance tests fail on the old code. | | |
| `octopusdeploy_argocd_gateway` | ✓ | **Tested 2026-12-25** on the local server (`http://localhost:8081`, `0.0.0-local`): about 60 cases, run with Terraform against a build of the old code and one of the new, plus direct API calls and a look at the credentials in the database.<br>**Security relevant, fixed:** (1) The documentation said that a gateway without environments "can serve no deployment". It is the opposite: Octopus lets it deploy to **every** environment (`GatewayCanDeployToEnv`), so `environment_ids = []` opened a gateway that the author meant to close. The documentation is corrected, and the plan warns when a gateway is created without environments or loses all of them. (2) Deleting the last environment of a gateway, or clearing the scope in Octopus, opens it the same way, and the plan said `No changes` when the configuration does not name the environments. A refresh now warns, for tenants too. (3) A replacement (`client_id`, `space_id` or `tenant_ids` changed) silently dropped a scope that the configuration does not name. It is now refused until the scope is written down. (4) Destroying two gateways that share a client ID at the same time left the token of that client in Octopus, still stored, with no gateway. (5) Turning on `preserve_authentication_token` replaced the gateway and therefore the token it is there to keep, and so did changing `tenant_ids` while it was on. The first is now an update that leaves the token alone, the second registers the gateway again in place with the same token. (6) Registering a client ID that Octopus already knew, for example in another space, replaced the token of the other registration without a word. The provider now detects this and warns. (7) `web_ui_uri` accepted `javascript:`, `data:` and `file:` addresses, which the portal shows as a link, and addresses with a password. Only `http` and `https` without a user name or password are accepted.<br>**Other defects fixed:** (8) registering one client in two spaces in one apply failed in 5 of 5 runs without `depends_on`; (9) `Provider produced inconsistent result after apply`, with the gateway left behind, for a `client_id` in upper case, IDs in lower case, slugs, and a `space_id` that is blank or in lower case; (10) a gateway in another space could not be imported, now `<space-id>:<id>` works, and an ID that changes the path (`ArgoCDGateways-1?x=1`) is refused; (11) each create read every gateway of the space again.<br>**Earlier errors:** null and blank IDs (`Object reference not set to an instance of an object`), blank or too long names and URLs are refused while planning.<br>**Behaviour change:** configurations with a slug, or with a `web_ui_uri` that is not a plain web address, are now refused.<br>**Held up:** 40 gateways at once, a gateway deleted under a destroy or an update, a gateway that its installation registered again (the message names the gateway to import), environments of another space, state written by the old build.<br>**Not fixed:** two Terraform runs at the same moment can still leave a credential behind. When the registration that preserves the token is applied first, the other one replaces the token that the first got, with a warning, so keep the `depends_on`. An existing gateway with `environment_ids = []` gets no warning, because its plan does not change.<br>**Defects in Octopus, worth reporting:** a user who may only use one environment can register the client ID of a gateway they cannot see **in the same space**. Octopus gives them a new token for that client, which invalidates the old one, and then holds two gateways for one client. Only other spaces are checked (`AssertCanRegisterGatewaysInOtherSpacesUsingClientId`). Also: deleting a space leaves its gateways and their credentials in the database, two deletes at the same moment leave the credential behind, and `WebUIUri` accepts any absolute URI. The tokens were compared in the database. No gateway installation was connected and nothing was deployed, so what an empty scope allows comes from the server source and the portal, which shows "all environments".<br>**Tests:** `octopusdeploy_framework/resource_argocd_gateway_adversarial_test.go`; all ten fail on the old code. All gateway and approval rule tests pass, and the documented example went through apply, update, import and destroy. `TestEveryRequestGoesToTheSpaceOfTheResource` fails for `octopusdeploy_project`, on the old code too. | | |
| `octopusdeploy_artifactory_generic_feed` | ✓ | **Tested 2026-12-25** on the local server (`http://localhost:8081`, `0.0.0-local`): about 70 cases, run with Terraform against a build of the old code and one of the new, plus a mock Artifactory that recorded the requests and credentials Octopus sends.<br>**Security relevant, fixed:** (1) A password that was removed in Octopus planned `No changes`, so the feed stayed anonymous. It is now planned again. (2) The first change after an import, such as a new name, removed the stored password from Octopus, and the plan showed only the name. An update now keeps a password that neither the configuration nor the state names. (3) Because it is kept, such a password can't follow the feed: changing `feed_uri` to another scheme, host or port, or changing `space_id`, is refused until `password` is set. This is also checked during the apply, when the address was unknown while planning. (4) `feed_uri` accepted a user name and password, which Octopus stores and shows as plain text and never sends. That is now refused, as are file paths (`/etc/passwd`), `file:`, `javascript:` and `ftp:` addresses, and a query or fragment, which Octopus puts in front of the API path.<br>**Other defects fixed:** (5) `Provider produced inconsistent result after apply`, with the feed left behind, for any `package_acquisition_location_options` other than `["Server", "ExecutionTarget"]`, and for `space_id = ""` (fixed for all feeds that share the attribute). Both are refused while planning. (6) A change of only the surrounding white space of `username` or `layout_regex` in Octopus was not shown, although Octopus uses the value as it is. (7) A blank password is refused, because Octopus sends no credentials then.<br>**Wrong documentation, fixed:** the example used `https://artifactory.example.org/artifactory`, but Octopus adds `/artifactory/api/search/aql` itself, so every search failed with a 404. A URL that ends in `/artifactory` now gives a warning. The example `layout_regex` found `lib-1.0.0` instead of `1.0.0` as the version; it is replaced by one that was checked against the mock. A `layout_regex` without the groups `module` and `baseRev` finds no versions and now gives a warning.<br>**Held up:** names that are too long, repeated, padded or with emoji; quotes in `repository` (no AQL injection); a malformed `layout_regex`; removing each optional attribute; a slug set in Octopus; imports by ID, `<space-id>:<id>`, in lower case, of another type and with IDs that change the path; a feed deleted between the plan and the apply; 40 feeds with `-parallelism=40`; state of the old build; the password in a `TRACE` log (absent).<br>**Behaviour change:** a configuration with one of the refused addresses no longer plans. Changing the server of an imported feed needs its password.<br>**Not fixed:** the other feed resources still have defects 1 and 2 (read from the code, not tested). A password that is added in Octopus to a feed without one is not shown. Octopus sends a username only together with a password, which is now documented. Octopus deletes a feed that a deployment process uses, so destroying or replacing one breaks that process. The URL that Octopus builds was checked for searches and version lists only, not for a download on a target.<br>**Unrelated failure:** `TestEveryRequestGoesToTheSpaceOfTheResource` fails for `octopusdeploy_project/update`, on the old code as well.<br>Tests: `resource_artifactory_generic_feed_adversarial_test.go`. Its four acceptance tests fail on the old code. | | |
| `octopusdeploy_audit_stream_configuration` | ✓ | **Tested 2026-12-25** on the local server (`http://localhost:8081`, `0.0.0-local`): about 60 cases with Terraform and about 70 direct API calls, against a build of the old code and one of the new, with a mock collector that recorded what Octopus sends.<br>**Security relevant, fixed:** (1) Renaming the resource, or replacing it with `create_before_destroy`, **stopped the audit stream while the apply reported success** (5 of 5 renames): the destroy of the old address ran after the create of the new one and cleared the settings. The destroy now leaves them in place when another resource wrote them in the same run. (2) Octopus keeps the Splunk token when a request names none. After removing `event_collector_token`, after an import, or when creating the resource over an existing Splunk stream, a changed `endpoint` sent the **old token to the new server**. Removing the token now removes it in Octopus. A token that Terraform does not know is kept only while scheme, host and port stay the same, and is otherwise removed with a warning. (3) Octopus answers 200 to values that its sink cannot use, and then **streams nothing**, with only a line in the server log. These are now refused while planning: a line break or a non-ASCII character in a token or header, header names that are invalid or describe the content (`Content-Type`), an `Authorization` value without a scheme, `-bin` names with gRPC, and white space around the endpoint. (4) Removing `active = true` planned nothing and Octopus went on streaming, and a stream or protocol that was changed in Octopus was not shown when the configuration left it out. `active` now defaults to `false` and `protocol` to `HttpProtobuf`. (5) Creating the resource replaced a destination that somebody else had configured without a word. The plan now warns. (6) A user name and password in an endpoint, which Octopus stores as plain text and does not send, are refused.<br>**Other defects fixed:** (7) two resources for the one setting both applied and undid each other for ever, the second one now fails; (8) `Provider produced inconsistent result after apply`, or `Object reference not set to an instance of an object`, for a blank token, secret or Sumo Logic endpoint, a null header, a header such as `$id`, and values that look like a date, which Octopus stores as `01/01/2024 00:00:00`; (9) any ID could be imported; (10) a bad URL and a secret without its token, or the other way round, were only refused during the apply.<br>**Wrong documentation, fixed:** the page said that Octopus cannot drop a Splunk token. The OpenTelemetry example put the secret in a query, but Octopus adds `/v1/logs` to the end of the URL, so the collector received `token=<secret>/v1/logs`. The example no longer does that, and a query or fragment gives a warning.<br>**Behaviour change:** a configuration without `active` or `protocol` now plans a change when Octopus holds another value, and the refused values no longer plan.<br>**Held up:** switching from Splunk to Sumo Logic, a destination or token that is only known during the apply, blank descriptions, a cleared stream under a destroy, a refused update, state of the old build, a wrong API key, the token in a `TRACE` log (absent), and the documented example through apply, update, import and destroy. A user without `ConfigureServer` gets a 403 from the API, which does not drop the resource (the API was called directly, not through Terraform).<br>**Not fixed:** a Splunk token or Sumo Logic URL that was changed in Octopus is not shown, because Octopus always says that there is one. Two Terraform runs, or two provider aliases for one server, can still overwrite each other (read from the code, not tried). Destroying one of two resources in a run in which the other does not change still stops the stream (also not tried). Other headers that .NET parses (`Accept`, `Date`, `User-Agent`, `Range`) can still stop the stream with a malformed value. Header values are not masked, which is documented. gRPC was only checked for errors in the server log, not with a collector.<br>**Defects in Octopus, worth reporting:** it accepts a destination it cannot use and stops streaming, it reads strings as dates, it always reports the Splunk token as stored, and it sends that token to a new address.<br>**Tests:** `resource_audit_stream_configuration_adversarial_test.go`; its six acceptance tests fail on the old code. All audit stream tests pass. The warning for (5) has a unit test. A second session checked the result independently: the six tests on both builds, and an import, both kinds of replacement, unknown endpoints and the documented query form against mock collectors. It found no further defect. `TestEveryRequestGoesToTheSpaceOfTheResource` fails for `octopusdeploy_project/update`, on the old code too. | ✓ | |
| `octopusdeploy_authentication_configuration` | ✓ | **Tested 2026-12-25** on the local server (`http://localhost:8081`, `0.0.0-local`): about 45 cases with Terraform against a build of the old code and one of the new, about 40 direct API writes, 84 sign-in requests that try a redirect, and a look at the stored settings in the database.<br>**Security relevant, fixed:** (1) Octopus trusts every address that **starts with** the text of a `trusted_redirect_urls` entry. The published example, `https://octopus.example.com`, also trusted `https://octopus.example.com.evil.net` and `https://octopus.example.com@evil.net`, and `https://`, `h` or an invisible character (U+200B, U+00AD) trusted every site. An entry must now be an http(s) URL with a host, in ASCII, without credentials or wildcards; a host without a `/` after it gives a warning, and the example is corrected. (2) Octopus applies a write to its cached settings before it has checked all of it. An apply that failed because `api_key_default_expiry_days` or the session timeout was too large still put the other settings into effect, such as a trusted URL or `user_api_keys_enabled = false`, until the next write or a restart and without an audit event. The provider now checks both pairs of values itself, while planning when both are configured and otherwise before the write, and puts the settings back when Octopus refuses a write for another reason. (3) `cookie_domain` was not checked. A line break at the end (what `file()` returns) or a non-ASCII character made **every** sign-in fail with a 500, `example.com; SameSite=None` added attributes to the session cookie, and a URL or a port gives a cookie that browsers should drop. Only a domain name or `""` is accepted now. (4) Removing a setting such as `trusted_redirect_urls` from the configuration plans nothing and the URL stays trusted. That is documented, but nothing said so in the plan: it now warns. (5) Two resources that gave one setting different values both applied and undid each other in every apply. The plan now fails.<br>**Other defects fixed:** (6) a `null` in `trusted_redirect_urls` ended in `Provider produced inconsistent result after apply`; (7) an `oidc_issuer_url` that is blank, no URL, or has a query, fragment or credentials was stored and published in the discovery document; (8) numbers out of range were only refused during the apply, some with a JSON error of the server.<br>**Fixed for every configuration section:** the warning in (4), the refusal in (5), the null check in (6) and putting settings back in (2).<br>**Behaviour change:** the refused values no longer plan, also when Octopus already holds them and the configuration names them.<br>**Held up:** `[]`, `null`, `{}`, an empty resource, duplicates, a number as text, values that are only known during the apply, two resources with different settings, a rename, destroy (keeps the settings), import and import of a wrong ID, state of the old build, the corrected example through apply, update, import and destroy, a wrong API key, and a user without `ConfigureServer` (a 403, and the resource stays in the state).<br>**Not fixed:** a setting that the configuration leaves out is not compared, so a URL that somebody adds in Octopus is not shown (documented). The warning in (4) needs an apply with this version first. Creating the resource replaces what Octopus holds without a warning (documented). The provider does not check that `cookie_domain` matches the address of the portal. Two Terraform runs, or two provider aliases for one server, can still overwrite each other (read from the code, not tried). After a refused write to another section, a changed secret in the cache can't be seen or put back. The refusal of an issuer on Octopus Cloud is read from the source.<br>**Defects in Octopus, worth reporting:** a refused write takes effect in the cache; redirect URLs are compared by prefix and with culture rules (`StartsWith`); the cookie domain and the issuer are not checked, although the command line refuses a cookie domain that starts with `http`.<br>**Tests:** `resource_authentication_configuration_adversarial_test.go`; four of its five acceptance tests fail on the old code, and the fifth records that a removed setting stays in Octopus. The tests of the other configuration sections pass (the deprecations and license tests skip). The warning in (4) was checked with Terraform, because the test framework can't assert a warning. `TestEveryRequestGoesToTheSpaceOfTheResource` fails for `octopusdeploy_project/update`, on the old code too. | ✓ | |
| `octopusdeploy_authorization_server_configuration` | ✓ | **Tested 2026-12-25** on the local server (`http://localhost:8081`, `0.0.0-local`): 19 groups of cases with Terraform against the new build, 11 of them also against a build of the old code, one API write with 6754 different hosts, and the allowlist check of Octopus itself (`RedirectUriAllowlistPolicy` from the compiled server) with 20 redirects and every host it accepted.<br>**Security relevant, fixed:** `allowed_redirect_uri_idn_hosts` does nothing while `is_redirect_uri_allowlist_enabled` is off. A configuration that named only the hosts applied without a message when enforcement was off in Octopus, and planned `No changes` after somebody switched it off, while OAuth clients could redirect to **any** host. `[]` with enforcement off looks closed and is open. The plan now warns in all of these cases. It reads the setting from Octopus when the resource is not created yet, and stays silent when it knows that another resource in the same run switches enforcement on.<br>**Other defects fixed:** (1) a scheme, port, path, wildcard, trailing dot, line break, IP address (also `127.1` and `0x7f.1`), `localhost`, a non-ASCII or invisible character, and a repeated host were only refused during the apply. They are now refused while planning. The provider and Octopus agree on 6751 compared hosts, except for the `xn--` names below. (2) `""` was refused with a message about lower case. (3) Octopus stores a name that ends in `.localhost`, but refuses every redirect to it. The plan now warns. (4) The documentation quoted a refusal that Octopus no longer has (its MCP OAuth toggle was removed), and did not say that `[]` needs enforcement.<br>**Behaviour change:** only values that Octopus refuses anyway fail earlier. The rest are warnings.<br>**Held up:** the list matches whole hosts (`claude.ai.evil.net`, `a.claude.ai` and `claude.ai.` are refused); a refused write changes nothing; `null`, `[]`, an empty resource, a set, a bool as text, 1000 hosts, a changed order, values only known during the apply, drift, a setting changed in Octopus between plan and apply, three resources with one setting each (5 of 5), two that disagree (refused), a removed setting (warns), a rename, destroy (keeps the settings), import, import of a wrong ID, a wrong API key, state of the old build, and the example.<br>**Not fixed:** the warning does not stop an apply. A setting that the configuration leaves out is not compared, so `allow_loopback_redirect_uris` can change in Octopus without a message (documented). An `xn--` name that can't be decoded is still only refused by Octopus, during the apply. Creating the resource replaces the hosts that Octopus holds (documented). While another resource switches enforcement on, the plan can warn although nothing is wrong, depending on which one is planned first; the message says so.<br>**Not tried:** a real sign-in of an OAuth client. This server uses an outbound proxy, and Octopus does not fetch the metadata of a client through one. That a stricter setting ends the session of a client when it renews its access is read from the source (`RefreshAccessTokenCommandHandler`). A user without `ConfigureServer` gets a 403 when reading the settings; the write as that user was refused for its session, so it does not show the permission.<br>**Worth reporting to Octopus:** it accepts `*.localhost` names that can never match.<br>**Tests:** `resource_authorization_server_configuration_adversarial_test.go`; all three tests fail on the old code. The warning is checked with a unit test and with Terraform, because the test framework can't assert a warning. The tests of the other configuration sections pass (the deprecations and license tests skip). `TestEveryRequestGoesToTheSpaceOfTheResource` fails for the same cases on the old code. | ✓ | |
| `octopusdeploy_aws_account` | ✓ | **Tested 2026-12-25** on the local server (`http://localhost:8081`, `0.0.0-local`): about 110 cases, run with Terraform against a build of the old code and one of the new, plus direct API calls.<br>**Security relevant, fixed:** (1) Any update, such as a new description, removed the tenants and tenant tags that the configuration does not name, and turned a `Tenanted` account into `Untenanted`, which deployments without a tenant can use. The plan showed the lists going away, but the mode only as `(known after apply)`. They now stay, also when they are changed between the plan and the apply. (2) The documentation said that `environments = []` "clears the scope". Octopus then lets **every** environment use the account (`ValidatingAccountRetriever`). The documentation is corrected, and the plan warns when an account loses its last environment. (3) A `secret_key` with a line break at the end, as `file()` returns it, is stored as it is, while Octopus trims the access key. This now gives a warning, which does not show the secret. A blank secret was accepted and is now refused.<br>**Other defects fixed:** (4) `Provider produced inconsistent result after apply`, with the account left in Octopus, for a padded `name`, `access_key`, `region` or `description`, an empty `region`, a `space_id` that is empty or in lower case, IDs or tags in another case or repeated, and tenants together with `Untenanted`. The last one and an empty `space_id` are refused while planning, the others work. (5) A changed `space_id` planned an update that Octopus refuses each time. It now replaces the account, and is refused when that would lose tenants the configuration does not name. (6) An account in another space could not be imported, now `<space-id>:<id>` works. (7) An imported account with `ignore_changes = [secret_key]` could not be updated (`Secret Key is required`). (8) Destroying an account that was already deleted failed. (9) A blank name or access key, or the name `all`, only gave `Failed to expand account model`. (10) A different order of the scopes in Octopus was planned as a change.<br>**Earlier errors:** null and blank members, names that are too long, and `Tenanted` without tenants are refused while planning.<br>**Behaviour change:** removing `tenants` or `tenant_tags` from the configuration no longer removes them with the next update. Use `[]`, or `Untenanted`.<br>**Held up:** imports in lower case, of another account type and with IDs that change the path; an update that Octopus refuses; a slug set in Octopus; 50 accounts with `-parallelism=40`, twice; state of the old build; the secret in a `TRACE` log (absent); a user who may not see the account (the refresh fails with `Missing permission`, and the state stays).<br>**Not fixed:** a secret that is changed in Octopus cannot be shown, because Octopus never returns it. A replacement forced with `-replace` or a taint loses tenants that the configuration does not name, because the provider then sees a new account. The other account resources were not checked for these defects.<br>**Seen in Octopus:** a user limited to one environment can create an account without environments, which every environment can use. No deployment was run and AWS was not contacted, so what a scope allows, and that a secret with a line break fails, comes from the server source.<br>**Unrelated failure:** `TestEveryRequestGoesToTheSpaceOfTheResource` fails for `octopusdeploy_project/update`, on the old code as well.<br>Tests: `octopusdeploy_framework/resource_amazon_web_services_account_adversarial_test.go`. Its six acceptance tests fail on the old code. | ✓ | |
| `octopusdeploy_aws_ecs_cluster_deployment_target` | ✓ | **Tested 2026-12-25** on the local server (`http://localhost:8081`, `0.0.0-local`): about 100 cases, run with Terraform against a build of the old code and one of the new, plus direct API calls.<br>**Security relevant, fixed:** (1) An update wrote the values of the plan for everything the configuration leaves out. A target that was **disabled in Octopus after the plan was enabled again**, and one that was limited to a tenant became `Untenanted`. The update now reads the target first and keeps what the configuration does not name. (2) A new `space_id` replaces the target, and the new one silently lost tenants, tags and `is_disabled` that only Octopus held. This is now refused until the configuration names them. (3) `use_instance_role` together with `account_id`, and `assumed_role_arn` without `assume_role`, are stored without a word, and steps then run with other permissions than the configuration suggests. Both now give a warning during the apply.<br>**Other defects fixed:** (4) Plans that never became empty: lists in another order than the one of Octopus, repeated members, IDs, tags or roles in another case, white space around `name`, `cluster_name`, `region` or a role, a blank role, and an `endpoint` block, which is ignored. (5) A `space_id` in lower case **replaced the target on every apply**. (6) `Untenanted` with tenants never converged. It is now refused while planning, and removes tenants that only Octopus holds, which the plan shows. `tenants = []` on a `Tenanted` target without a mode was refused by Octopus, and now plans `Untenanted`. (7) Many targets that get new roles in one apply failed with ``Unable to find matching tag … `TagSets-3550/Tags-980` `` (50 targets with `-parallelism=30`: 5 of 6 runs, and 8 of 8 with the fix but without its retry). The write is now repeated: 0 of 13 runs. (8) A target in another space could not be imported, now `<space-id>:<id>` works. (9) Destroying a target that was already deleted failed.<br>**Earlier messages:** a missing `account_id` or `assumed_role_arn`, `Tenanted` without tenants, blank members, a pipe in a role and the name `all` are refused while planning. Warnings: a worker pool that does not exist, a session duration outside the 900 to 43200 seconds of AWS, and white space around the role values.<br>**Documentation corrected:** it said that the order of the lists matters, and that Octopus accepts a target with neither `account_id` nor `use_instance_role`.<br>**Behaviour change:** a configuration with a blank role was applied before and is now refused. The `endpoint` block is marked as deprecated.<br>**Held up:** imports in lower case, of another kind of target and with IDs that change the path; an update that Octopus refuses; state of the old build; tenants only known during the apply; deleting an account, worker pool, environment or tenant that a target uses (Octopus refuses); updates while Octopus checks the health of the targets; a user limited to one environment; a user without permissions (the state stays).<br>**Not fixed:** a replacement forced with `-replace` or a taint loses what the configuration does not name. Removing `is_disabled = true` or `machine_policy_id` changes nothing in Octopus, which is now documented. The warnings of (3) come during the apply, because the SDK version in use cannot give them while planning. The other deployment targets share the schema and have not been changed or checked. The guards in `deployment_target_guards.go` are written so that they can use them.<br>**Seen in Octopus:** a user without `TenantView` can add a tenant to a target. No deployment was run and AWS was not contacted: which credentials a step uses comes from the server source, and the limits for the duration from the AWS documentation.<br>**Unrelated failure:** `TestEveryRequestGoesToTheSpaceOfTheResource` fails for `octopusdeploy_project/update`, as noted for `octopusdeploy_aws_account`.<br>Tests: `octopusdeploy_framework/resource_aws_ecs_cluster_deployment_target_adversarial_test.go` and `octopusdeploy/deployment_target_guards_test.go`. Five of the six acceptance tests fail on the old code. The sixth covers a mistake in the first version of the fix. | ✓ | |
| `octopusdeploy_aws_elastic_container_registry` | ✓ | **Tested 2026-12-25** on the local server (`http://localhost:8081`, `0.0.0-local`): about 60 cases, run with Terraform against a build of the old code and one of the new, plus direct API calls and a look at the stored feeds in the database.<br>**Security relevant, fixed:** (1) When somebody removed the secret in Octopus, or switched the feed to the credentials of the worker, every refresh failed (`the required parameter, accessKey is nil or empty`). Nothing in that configuration could be planned, applied or destroyed, and the change was not shown. It is now planned back, and a feed that uses the worker's credentials can be imported. (2) With both `access_key` and `oidc_authentication`, Octopus uses the key and drops the OIDC settings without a word. The plan now warns. (3) A `secret_key` without an `access_key` was stored in Octopus, which never uses it. It is no longer sent, and the plan warns. (4) Octopus ignores subject keys other than `space` and `feed`, also `Feed`, so the token names something else than the configuration says. The plan now warns and says what the token names.<br>**Other defects fixed:** (5) An `access_key` with white space around it is stored like that by a create, although Octopus answers it trimmed, so nothing showed the difference. It is now sent trimmed. (6) An imported feed with `ignore_changes = [secret_key]` could not be updated. The update now keeps the secret, and refuses a new `access_key` that would be used with the old secret. (7) `Provider produced inconsistent result after apply`, with the feed left behind, for `session_duration = ""`, a null subject key and any `package_acquisition_location_options` other than the fixed ones. (8) An OIDC feed without a role, and a `region` that is a URL or has white space, were stored. The AWS client in Octopus refuses such a region each time. (9) A session duration that was changed in Octopus was not shown, and the next update reset it. It now defaults to `3600`.<br>**Earlier errors:** missing credentials, a missing or blank secret and a blank access key are refused while planning, or during the apply when they were not known yet. **More warnings:** a role that is not an ARN, a session duration AWS does not accept, and a secret with a line break at the end. No warning shows the secret.<br>**Behaviour change:** `role_arn` is required, also in a block that Octopus ignores, and the refused values no longer plan. A feed with an access key and an OIDC block without `session_duration` plans one update after the upgrade.<br>**Held up:** switching between key and OIDC, values only known during the apply, imports in lower case, of another type and with IDs that change the path, `space_id` in lower case, a new `space_id` and `-replace` with `ignore_changes`, a feed deleted between the plan and the apply, 40 feeds with `-parallelism=40`, state of the old build, the secret in a `TRACE` log (absent), and the documented example through apply, update, import and destroy. A `region` such as `x@127.0.0.1:9443/` did not make Octopus call that address.<br>**Not fixed:** an access key that the old version stored with white space stays that way until the next update or replacement, because Octopus does not show it. A secret that is changed in Octopus cannot be shown. The provider cannot configure the credentials of the worker. The name limit of 44 characters is only checked during the apply. **`octopusdeploy_feeds` answers an empty list, without an error, when one of the feeds uses the worker's credentials** (it found 0 feeds, although the space had at least two others); that data source has not been changed.<br>**Seen in Octopus, worth reporting:** the create does not trim the access key; the validator for these feeds is in the source, but what it refuses was stored; the cache of AWS tokens does not include the secret in its key, so a rotated secret with the same access key is not used until the old token expires (read from the code).<br>**Not tried:** AWS could not be reached, so no image was searched or pulled. Which credentials and subject are used comes from the server source, and the limits for the role and the duration from what AWS documents.<br>**Unrelated failures:** `TestEveryRequestGoesToTheSpaceOfTheResource` fails for `octopusdeploy_project/update`, on the old code too, and the two `UpgradeFromSDK` tests that ran cannot download the old provider.<br>Tests: `octopusdeploy_framework/resource_aws_elastic_container_registry_adversarial_test.go`. Its six acceptance tests fail on the old code. The trimmed access key and the warnings have unit tests. | ✓ | | 
| `octopusdeploy_aws_openid_connect_account` | ✓ | **Tested 2026-12-25** on the local server (`http://localhost:8081`, `0.0.0-local`): about 65 cases, run with Terraform against a build of the old code and one of the new, plus about 60 direct API calls. The subjects of the token were generated with the compiled `OidcSubjectGenerator` of the server.<br>**Security relevant, fixed:** (1) `environments = [""]`, for example from an empty variable, was dropped without a word, and the account could then be used in **every environment**. Blank members are now refused, also when they are only known during the apply. (2) An update wrote the values of the plan for what the configuration leaves out. An account that was limited to an environment and a tenant after the plan **was opened again**. The update now keeps what Octopus holds. (3) A new `space_id` created the replacement without limits that only Octopus held. This is refused until the configuration names them. (4) Octopus leaves a subject key it does not know out of the token, so `["space", "projct"]` names the space and **every project in it matches**. The plan now warns, also about keys in upper case. `["tenant"]` or `["runbook"]` can give an empty subject, and the apply warns about that. (5) A session duration that was changed in Octopus, for example to 12 hours, was not shown when the configuration left it out, and a text such as `1h` was never shown. The attribute now defaults to `3600`, and a refresh warns about such a text. (6) `environments = []` opens the account, which was not documented. The apply now warns.<br>**Other defects fixed:** (7) Custom claims that Octopus drops (`$id`, `$ref`, `$type`) or rewrites (`2024-01-01T00:00:00Z` becomes `01/01/2024 00:00:00`), so that the token had other claims and the plan never became empty. They are refused, as is a date in the name, description, role or region. (8) `Untenanted` with tenants never converged. It is refused, and removes tenants that only Octopus holds, which the plan shows. (9) `tenants = []` on a `Tenanted` account without a mode was refused by Octopus, and now plans `Untenanted`. (10) An import did not read `session_duration`.<br>**Earlier errors:** `Tenanted` without tenants, reserved claim names, more than ten claims, and a duration above 2147483647 are refused while planning. **More warnings:** a role that is not an ARN, a region that cannot be a host name, and a duration AWS does not accept.<br>**Documentation corrected:** `project-group` is a valid key, and what an empty scope and an unknown key mean.<br>**Behaviour change:** a configuration with a blank member, a blank claim name or one of the refused claims no longer plans, and because it is invalid it also has to be corrected before a destroy. A duration that was changed in Octopus is now planned back.<br>**Held up:** IDs in lower case and repeated, white space around texts, imports in lower case, from another space and with IDs that change the path, an update that Octopus refuses, an account deleted before the destroy, a slug set in Octopus, clearing every other attribute, 40 accounts with `-parallelism=40`, state of the old build, OpenTofu, and the documented example through apply, update, import and destroy. The AWS client in Octopus refuses a region such as `x@127.0.0.1:9443/`, so it does not send the token there.<br>**Not fixed:** a replacement forced with `-replace` or a taint loses limits that the configuration does not name. The warnings about an opened account and an empty subject only come during the apply, because the SDK version in use cannot give them while planning. The other SDK accounts have not been changed or checked; from the code, they drop blank members too. `account_guards.go` is written so that they can use it.<br>**Seen in Octopus, worth reporting:** it stores unknown subject keys, any text as the session duration, and rewrites dates in every text of an account.<br>**Not tried:** AWS could not be reached and no deployment was run, so what a scope allows comes from the server source. A user with limited permissions was not tried.<br>**Unrelated failures:** `TestEveryRequestGoesToTheSpaceOfTheResource` fails for `octopusdeploy_project/update`, and the legacy `TestAccAWSOIDCAccountBasic` panics because nothing sets its client. Both do so on the old code too.<br>Tests: `octopusdeploy_framework/resource_aws_openid_connect_account_adversarial_test.go` and `octopusdeploy/account_guards_test.go`. The five acceptance tests fail on the old code. The messages about the tenanted mode are shared with the ECS target and no longer say "target"; its tests pass. | ✓ | |
| `octopusdeploy_azure_cloud_service_deployment_target` | | | | |
| `octopusdeploy_azure_container_registry` | | | | |
| `octopusdeploy_azure_devops_issue_tracker_configuration` | | | | |
| `octopusdeploy_azure_openid_connect` | | | | |
| `octopusdeploy_azure_service_fabric_cluster_deployment_target` | | | | |
| `octopusdeploy_azure_service_principal` | | | | |
| `octopusdeploy_azure_subscription_account` | | | | |
| `octopusdeploy_azure_web_app_deployment_target` | | | | |
| `octopusdeploy_build_information` | | | | |
| `octopusdeploy_built_in_feed` | | | | |
| `octopusdeploy_built_in_rate_limiting_policy` | | | | |
| `octopusdeploy_built_in_trigger` | | | | |
| `octopusdeploy_certificate` | | | | |
| `octopusdeploy_channel` | | | | |
| `octopusdeploy_cloud_region_deployment_target` | | | | |
| `octopusdeploy_community_step_template` | | | | |
| `octopusdeploy_dashboard_configuration` | | | | |
| `octopusdeploy_deployment_freeze` | | | | |
| `octopusdeploy_deployment_freeze_project` | | | | |
| `octopusdeploy_deployment_freeze_tenant` | | | | |
| `octopusdeploy_deployment_target_tag` | | | | |
| `octopusdeploy_deprecations_configuration` | | | | |
| `octopusdeploy_docker_container_registry` | | | | |
| `octopusdeploy_dynamic_worker_pool` | | | | |
| `octopusdeploy_entra_id_authentication_configuration` | | | | |
| `octopusdeploy_environment` | | | | |
| `octopusdeploy_environment_sort_order` | | | | |
| `octopusdeploy_event_retention_configuration` | | | | |
| `octopusdeploy_external_feed_create_release_trigger` | | | | |
| `octopusdeploy_feature_configuration` | | | | |
| `octopusdeploy_feature_flag` | | | | |
| `octopusdeploy_gcp_account` | | | | |
| `octopusdeploy_gcp_openid_connect_account` | | | | |
| `octopusdeploy_gcs_storage_feed` | | | | |
| `octopusdeploy_generic_oidc_account` | | | | |
| `octopusdeploy_generic_oidc_authentication_configuration` | | | | |
| `octopusdeploy_git_commit_signing_configuration` | | | | |
| `octopusdeploy_git_credential` | | | | |
| `octopusdeploy_git_trigger` | | | | |
| `octopusdeploy_github_connection` | | | | |
| `octopusdeploy_github_issue_tracker_configuration` | | | | |
| `octopusdeploy_github_repository_feed` | | | | |
| `octopusdeploy_gitlab_connection` | | | | |
| `octopusdeploy_google_container_registry` | | | | |
| `octopusdeploy_google_workspace_authentication_configuration` | | | | |
| `octopusdeploy_guest_authentication_configuration` | | | | |
| `octopusdeploy_helm_feed` | | | | |
| `octopusdeploy_insights_report` | | | | |
| `octopusdeploy_jira_integration_configuration` | | | | |
| `octopusdeploy_jira_service_management_integration_configuration` | | | | |
| `octopusdeploy_kubernetes_agent_deployment_target` | | | | |
| `octopusdeploy_kubernetes_agent_worker` | | | | |
| `octopusdeploy_kubernetes_cluster_deployment_target` | | | | |
| `octopusdeploy_kubernetes_monitor` | | | | |
| `octopusdeploy_ldap_authentication_configuration` | | | | |
| `octopusdeploy_library_variable_set` | | | | |
| `octopusdeploy_license` | | | | |
| `octopusdeploy_lifecycle` | | | | |
| `octopusdeploy_listening_tentacle_deployment_target` | | | | |
| `octopusdeploy_listening_tentacle_worker` | | | | |
| `octopusdeploy_machine_configuration` | | | | |
| `octopusdeploy_machine_policy` | | | | |
| `octopusdeploy_machine_proxy` | | | | |
| `octopusdeploy_maintenance_configuration` | | | | |
| `octopusdeploy_maven_feed` | | | | |
| `octopusdeploy_mcp_configuration` | | | | |
| `octopusdeploy_npm_feed` | | | | |
| `octopusdeploy_nuget_feed` | | | | |
| `octopusdeploy_oci_registry_feed` | | | | |
| `octopusdeploy_octopus_approvals_configuration` | | | | |
| `octopusdeploy_octopus_id_authentication_configuration` | | | | |
| `octopusdeploy_offline_package_drop_deployment_target` | | | | |
| `octopusdeploy_okta_authentication_configuration` | | | | |
| `octopusdeploy_open_telemetry_trace_file_export_configuration` | | | | |
| `octopusdeploy_parent_environment` | | | | |
| `octopusdeploy_performance_configuration` | | | | |
| `octopusdeploy_platform_hub_aws_account` | | | | |
| `octopusdeploy_platform_hub_aws_openid_connect_account` | | | | |
| `octopusdeploy_platform_hub_azure_oidc_account` | | | | |
| `octopusdeploy_platform_hub_azure_service_principal_account` | | | | |
| `octopusdeploy_platform_hub_azure_subscription_account` | | | | |
| `octopusdeploy_platform_hub_certificate` | | | | |
| `octopusdeploy_platform_hub_feed` | | | | |
| `octopusdeploy_platform_hub_gcp_account` | | | | |
| `octopusdeploy_platform_hub_gcp_openid_connect_account` | | | | |
| `octopusdeploy_platform_hub_generic_oidc_account` | | | | |
| `octopusdeploy_platform_hub_git_credential` | | | | |
| `octopusdeploy_platform_hub_github_connection` | | | | |
| `octopusdeploy_platform_hub_ssh_key_git_credential` | | | | |
| `octopusdeploy_platform_hub_username_password_account` | | | | |
| `octopusdeploy_platform_hub_version_control_anonymous_settings` | | | | |
| `octopusdeploy_platform_hub_version_control_github_settings` | | | | |
| `octopusdeploy_platform_hub_version_control_library_settings` | | | | |
| `octopusdeploy_platform_hub_version_control_username_password_settings` | | | | |
| `octopusdeploy_polling_subscription_id` | | | | |
| `octopusdeploy_polling_tentacle_deployment_target` | | | | |
| `octopusdeploy_polling_tentacle_worker` | | | | |
| `octopusdeploy_process` | | | | |
| `octopusdeploy_process_child_step` | | | | |
| `octopusdeploy_process_child_steps_order` | | | | |
| `octopusdeploy_process_step` | | | | |
| `octopusdeploy_process_steps_order` | | | | |
| `octopusdeploy_process_templated_child_step` | | | | |
| `octopusdeploy_process_templated_step` | | | | |
| `octopusdeploy_project` | | | | |
| `octopusdeploy_project_auto_create_release` | | | | |
| `octopusdeploy_project_deployment_freeze` | | | | |
| `octopusdeploy_project_deployment_target_trigger` | | | | |
| `octopusdeploy_project_group` | | | | |
| `octopusdeploy_project_scheduled_trigger` | | | | |
| `octopusdeploy_project_versioning_strategy` | | | | |
| `octopusdeploy_pypi_feed` | | | | |
| `octopusdeploy_retention_default_configuration` | | | | |
| `octopusdeploy_retention_schedule_configuration` | | | | |
| `octopusdeploy_rollout_group` | | | | |
| `octopusdeploy_runbook` | | | | |
| `octopusdeploy_runbook_snapshot` | | | | |
| `octopusdeploy_s3_feed` | | | | |
| `octopusdeploy_scoped_user_role` | | | | |
| `octopusdeploy_script_module` | | | | |
| `octopusdeploy_server_configuration` | | | | |
| `octopusdeploy_server_node` | | | | |
| `octopusdeploy_service_account_oidc_identity` | | | | |
| `octopusdeploy_servicenow_integration_configuration` | | | | |
| `octopusdeploy_signing_key_configuration` | | | | |
| `octopusdeploy_smtp_configuration` | | | | |
| `octopusdeploy_space` | | | | |
| `octopusdeploy_space_default_lifecycle_release_retention_policy` | | | | |
| `octopusdeploy_space_default_lifecycle_tentacle_retention_policy` | | | | |
| `octopusdeploy_space_default_runbook_retention_policy` | | | | |
| `octopusdeploy_ssh_connection_deployment_target` | | | | |
| `octopusdeploy_ssh_connection_worker` | | | | |
| `octopusdeploy_ssh_key_account` | | | | |
| `octopusdeploy_ssh_key_git_credential` | | | | |
| `octopusdeploy_ssh_known_host` | | | | |
| `octopusdeploy_static_worker_pool` | | | | |
| `octopusdeploy_step_template` | | | | |
| `octopusdeploy_subscription` | | | | |
| `octopusdeploy_tag` | x | 2026-12-23, `2027.1.1061`, OpenTofu v1.13.12, with the fix for #304. IDs stay the same through colour, description, sort order, name and case-only edits, alone and in parallel, on tags used by a tenant, environment, project and deployment target. Also tried: omitted and zero `sort_order`, renaming the tag set in the same apply, transfer to another tag set, a tag set in another space, import then edit, import of an unknown ID, and rename, recreate and delete outside Terraform. Bad colours, names with `/`, empty names and duplicate names are refused by Octopus and change nothing. Swapping two names in one apply is refused, because tags are written one at a time; go through a temporary name. Not tried: an API key with restricted permissions. | | |
| `octopusdeploy_tag_set` | | | | |
| `octopusdeploy_tag_set_sort_order` | | | | |
| `octopusdeploy_team` | | | | |
| `octopusdeploy_telemetry_configuration` | | | | |
| `octopusdeploy_tenant` | | | | |
| `octopusdeploy_tenant_common_variable` | | | | |
| `octopusdeploy_tenant_project` | | | | |
| `octopusdeploy_tenant_project_variable` | | | | |
| `octopusdeploy_tentacle_certificate` | | | | |
| `octopusdeploy_token_account` | | | | |
| `octopusdeploy_upgrade_configuration` | | | | |
| `octopusdeploy_user` | | | | |
| `octopusdeploy_user_api_key` | | | | |
| `octopusdeploy_user_role` | | | | |
| `octopusdeploy_username_password_account` | | | | |
| `octopusdeploy_username_password_authentication_configuration` | | | | |
| `octopusdeploy_variable` | | | | |
| `octopusdeploy_web_portal_configuration` | | | | |
| `octopusdeploy_webhook_trigger` | | | | |
| `octopusdeploy_worker_pool_sort_order` | | | | |

## Data sources

| Data source | Verified | Notes | Judge Results | Judge Notes |
|---|---|---|---|---|
| `octopusdeploy_accounts` | | | | |
| `octopusdeploy_approval_rules` | | | | |
| `octopusdeploy_archive_limit_configuration` | | | | |
| `octopusdeploy_argocd_gateways` | | | | |
| `octopusdeploy_audit_stream_configuration` | | | | |
| `octopusdeploy_authentication_configuration` | | | | |
| `octopusdeploy_authorization_server_configuration` | | | | |
| `octopusdeploy_aws_ecs_cluster_deployment_targets` | | | | |
| `octopusdeploy_azure_cloud_service_deployment_targets` | | | | |
| `octopusdeploy_azure_devops_issue_tracker_configuration` | | | | |
| `octopusdeploy_azure_service_fabric_cluster_deployment_targets` | | | | |
| `octopusdeploy_azure_web_app_deployment_targets` | | | | |
| `octopusdeploy_build_information` | | | | |
| `octopusdeploy_built_in_feed` | | | | |
| `octopusdeploy_built_in_triggers` | | | | |
| `octopusdeploy_certificates` | | | | |
| `octopusdeploy_channels` | | | | |
| `octopusdeploy_cloud_region_deployment_targets` | | | | |
| `octopusdeploy_community_step_template` | | | | |
| `octopusdeploy_dashboard_configuration` | | | | |
| `octopusdeploy_deployment_freezes` | | | | |
| `octopusdeploy_deployment_target_tags` | | | | |
| `octopusdeploy_deployment_targets` | | | | |
| `octopusdeploy_deprecations_configuration` | | | | |
| `octopusdeploy_entra_id_authentication_configuration` | | | | |
| `octopusdeploy_environments` | | | | |
| `octopusdeploy_event_retention_configuration` | | | | |
| `octopusdeploy_external_feed_create_release_triggers` | | | | |
| `octopusdeploy_feature_configuration` | | | | |
| `octopusdeploy_feature_flags` | | | | |
| `octopusdeploy_feeds` | | | | |
| `octopusdeploy_gcp_openid_connect_accounts` | | | | |
| `octopusdeploy_generic_oidc_authentication_configuration` | | | | |
| `octopusdeploy_git_commit_signing_configuration` | | | | |
| `octopusdeploy_git_credentials` | | | | |
| `octopusdeploy_git_triggers` | | | | |
| `octopusdeploy_github_connections` | | | | |
| `octopusdeploy_github_issue_tracker_configuration` | | | | |
| `octopusdeploy_gitlab_connections` | | | | |
| `octopusdeploy_google_workspace_authentication_configuration` | | | | |
| `octopusdeploy_guest_authentication_configuration` | | | | |
| `octopusdeploy_insights_reports` | | | | |
| `octopusdeploy_jira_integration_configuration` | | | | |
| `octopusdeploy_jira_service_management_integration_configuration` | | | | |
| `octopusdeploy_kubernetes_agent_deployment_targets` | | | | |
| `octopusdeploy_kubernetes_agent_workers` | | | | |
| `octopusdeploy_kubernetes_cluster_deployment_targets` | | | | |
| `octopusdeploy_ldap_authentication_configuration` | | | | |
| `octopusdeploy_library_variable_sets` | | | | |
| `octopusdeploy_license` | | | | |
| `octopusdeploy_lifecycles` | | | | |
| `octopusdeploy_listening_tentacle_deployment_targets` | | | | |
| `octopusdeploy_machine` | | | | |
| `octopusdeploy_machine_configuration` | | | | |
| `octopusdeploy_machine_policies` | | | | |
| `octopusdeploy_machine_proxies` | | | | |
| `octopusdeploy_maintenance_configuration` | | | | |
| `octopusdeploy_mcp_configuration` | | | | |
| `octopusdeploy_octopus_approvals_configuration` | | | | |
| `octopusdeploy_octopus_id_authentication_configuration` | | | | |
| `octopusdeploy_offline_package_drop_deployment_targets` | | | | |
| `octopusdeploy_okta_authentication_configuration` | | | | |
| `octopusdeploy_open_telemetry_trace_file_export_configuration` | | | | |
| `octopusdeploy_parent_environments` | | | | |
| `octopusdeploy_performance_configuration` | | | | |
| `octopusdeploy_platform_hub_azure_subscription_accounts` | | | | |
| `octopusdeploy_platform_hub_certificates` | | | | |
| `octopusdeploy_platform_hub_feeds` | | | | |
| `octopusdeploy_platform_hub_gcp_openid_connect_accounts` | | | | |
| `octopusdeploy_platform_hub_github_connections` | | | | |
| `octopusdeploy_platform_hub_ssh_key_git_credentials` | | | | |
| `octopusdeploy_platform_hub_version_control_settings` | | | | |
| `octopusdeploy_polling_tentacle_deployment_targets` | | | | |
| `octopusdeploy_polling_tentacle_workers` | | | | |
| `octopusdeploy_project_deployment_target_triggers` | | | | |
| `octopusdeploy_project_groups` | | | | |
| `octopusdeploy_project_scheduled_triggers` | | | | |
| `octopusdeploy_projects` | | | | |
| `octopusdeploy_retention_default_configuration` | | | | |
| `octopusdeploy_retention_schedule_configuration` | | | | |
| `octopusdeploy_rollout_groups` | | | | |
| `octopusdeploy_runbook_snapshots` | | | | |
| `octopusdeploy_runbooks` | | | | |
| `octopusdeploy_script_modules` | | | | |
| `octopusdeploy_server_configuration` | | | | |
| `octopusdeploy_server_nodes` | | | | |
| `octopusdeploy_service_account_oidc_identity` | | | | |
| `octopusdeploy_servicenow_integration_configuration` | | | | |
| `octopusdeploy_signing_key_configuration` | | | | |
| `octopusdeploy_smtp_configuration` | | | | |
| `octopusdeploy_space` | | | | |
| `octopusdeploy_space_default_lifecycle_release_retention_policy` | | | | |
| `octopusdeploy_space_default_lifecycle_tentacle_retention_policy` | | | | |
| `octopusdeploy_space_default_runbook_retention_policy` | | | | |
| `octopusdeploy_spaces` | | | | |
| `octopusdeploy_ssh_connection_deployment_targets` | | | | |
| `octopusdeploy_ssh_key_git_credentials` | | | | |
| `octopusdeploy_ssh_known_hosts` | | | | |
| `octopusdeploy_step_template` | | | | |
| `octopusdeploy_tag_sets` | | | | |
| `octopusdeploy_teams` | | | | |
| `octopusdeploy_telemetry_configuration` | | | | |
| `octopusdeploy_tenant_projects` | | | | |
| `octopusdeploy_tenants` | | | | |
| `octopusdeploy_upgrade_configuration` | | | | |
| `octopusdeploy_user_api_keys` | | | | |
| `octopusdeploy_user_roles` | | | | |
| `octopusdeploy_username_password_authentication_configuration` | | | | |
| `octopusdeploy_users` | | | | |
| `octopusdeploy_variables` | | | | |
| `octopusdeploy_web_portal_configuration` | | | | |
| `octopusdeploy_webhook_triggers` | | | | |
| `octopusdeploy_worker_pools` | | | | |
| `octopusdeploy_workers` | | | | |

# Testing strategies

This section details successful adversarial testing strategies for the provider's resources and data sources. It is intended to be a living document, updated as new strategies are discovered and tested.

Each strategy below found a defect. The resource that it was found in is in brackets.

* **Remove an optional attribute from the configuration.** For an attribute that is Optional and Computed without a default, this plans nothing and the old value stays in effect. Check what Octopus holds, not only that the plan is empty. This matters most for attributes that grant access. (`octopusdeploy_approval_rule`)
* **Add a value in Octopus to an attribute the configuration leaves out**, then plan, and then change something unrelated. The first plan should show the value, or the second apply should keep it. (`octopusdeploy_approval_rule`)
* **Disable the feature in Octopus, then refresh, destroy and enable it again.** Look in the server source for handlers that throw `EntityNotFoundException` for something other than a missing entity: the provider takes a 404 as "deleted" and drops the resource. (`octopusdeploy_approval_rule`)
* **Edit the entity with a newer version of the API** (`/v2` routes), and then refresh with the version the provider uses. (`octopusdeploy_approval_rule`)
* **Destroy many of them at once**, for example 50 with `-parallelism=40`. The default of 10 can hide a deadlock that retries only just survive. (`octopusdeploy_approval_rule`)
* **Store the same member twice through the API** when the attribute is a set, and then import and refresh. (`octopusdeploy_approval_rule`)
* **Write a value that Octopus rewrites:** surrounding white space, an ID in lower case, the same ID in two spellings, or a name where Octopus answers an ID. (`octopusdeploy_approval_rule`)
* **Change `space_id`** of an existing resource, set it to `""`, and import from a space that is not the one of the provider. (`octopusdeploy_approval_rule`)
* **Delete the entity between the plan and the apply** (`betweenPlanAndApply` in the tests, or `terraform destroy -refresh=false`). (`octopusdeploy_approval_rule`)
* **Import an ID that changes the path**, such as `../projects/Projects-1` or `?skip=0&take=1`. (`octopusdeploy_approval_rule`)
* **Put `null`, `""` and `[]` in every collection**, also in nested ones. (`octopusdeploy_approval_rule`)
* **Find where Octopus converts the unit of a number** (gigabytes to bytes, days to ticks) and send values just past the overflow, including ones that wrap round to a small valid number, such as 2^34 + 1 GB. The largest `int64` alone does not show this, because it is refused. (`octopusdeploy_archive_limit_configuration`)
* **Give two resources the same singleton, each with other attributes,** and change both in one apply. Compare what Octopus holds with both configurations. (`octopusdeploy_archive_limit_configuration`)
* **Change an attribute that the configuration leaves out between the plan and the apply,** while the apply changes another one. A write of the whole document must not undo it. (`octopusdeploy_archive_limit_configuration`)
* **Look up what an empty scope means in the server source,** and compare it with the documentation. In Octopus an empty list usually means "all", so `[]` opens access. Then make a scope empty in every way there is: `[]`, a deleted environment or tenant, an edit in Octopus, and a replacement of a resource whose configuration leaves the scope out. (`octopusdeploy_argocd_gateway`)
* **Follow the credential, not only the entity.** Compare the stored hash before and after every change, and look for credentials without an owner after a destroy. A change that sounds harmless can replace a token. (`octopusdeploy_argocd_gateway`)
* **Turn on a flag that only matters while creating,** such as `preserve_…` or `skip_…`, on an existing resource. `RequiresReplace` on it can cause what it is meant to prevent. (`octopusdeploy_argocd_gateway`)
* **Let two resources share something outside the space,** such as a client ID, and create and destroy both in one apply without `depends_on`. (`octopusdeploy_argocd_gateway`)
* **Put `javascript:`, `data:` and `file:` addresses, and one with a password, in every URL** that the portal shows as a link. (`octopusdeploy_argocd_gateway`)
* **Repeat a refused or allowed write as a user with access to one environment only,** against an entity that this user cannot see. (`octopusdeploy_argocd_gateway`)
* **Remove a stored secret in Octopus, then plan.** Octopus never returns a secret, but it says whether there is one (`HasValue`), so a missing one can be shown. (`octopusdeploy_artifactory_generic_feed`)
* **Import an entity with a secret, change something else, and look at the secret in Octopus.** The state has no secret after an import, and an update can read that as "remove it". (`octopusdeploy_artifactory_generic_feed`)
* **Change the address an unknown secret is sent to,** also with an address that is only known during the apply. Keeping the secret must not send it to another server. (`octopusdeploy_artifactory_generic_feed`)
* **Run a mock of the external system and record the requests.** It shows the real URL, the credentials that are sent, and whether a value that Octopus stores works at all. Run the published example against it too. (`octopusdeploy_artifactory_generic_feed`)
* **Change only the white space of a value in Octopus** when Octopus does not trim it. A comparison that ignores white space hides the change. (`octopusdeploy_artifactory_generic_feed`)
* **Put a file path, a query, a fragment and a user name in every address,** also one that is not shown as a link. (`octopusdeploy_artifactory_generic_feed`)
* **Rename the resource, and replace it with `create_before_destroy`,** when it manages a setting there is only one of. The create and the destroy have no order, so the destroy can undo the create. Look at Octopus afterwards: the apply succeeds and the state looks right. (`octopusdeploy_audit_stream_configuration`)
* **Check that the setting works, not only that it is stored.** Octopus can answer 200 and build the connection later, in an event handler. Search the server log for exceptions, and let a mock receive the result. (`octopusdeploy_audit_stream_configuration`)
* **Put a line break at the end of every credential** (what `file()` returns), a character that is not ASCII in every header, and names such as `Content-Type`, `$id` and `a b` in every map of headers. (`octopusdeploy_audit_stream_configuration`)
* **Write a text that looks like a date,** such as `2024-01-01T00:00:00Z`, where the server reads JSON with a converter of its own (`JObject.Load`). Newtonsoft stores it in another form. (`octopusdeploy_audit_stream_configuration`)
* **Create the resource while Octopus already holds the setting,** with and without a credential in the configuration. What was there is replaced, and its credential can be reused. (`octopusdeploy_audit_stream_configuration`)
* **Send an empty value where the documentation says that a secret cannot be removed.** An absent value and an empty one can mean different things (`?? target.Token`). (`octopusdeploy_audit_stream_configuration`)
* **Find out what Octopus adds to a URL,** and then use a URL that ends in the full path, a query or a fragment. (`octopusdeploy_audit_stream_configuration`)
* **Read the settings back after a refused write.** Combine a bad value with a good one, and look at what Octopus answers and at the database. Octopus can apply the good one to its cache before it refuses the bad one. (`octopusdeploy_authentication_configuration`)
* **Find out how an allow list is compared.** With a prefix, try the entry with `.evil.net` and `@evil.net` behind it, `https://`, one letter, `/` and an invisible character (U+200B, U+00AD), which .NET ignores when it compares by culture. Then try the published example. (`octopusdeploy_authentication_configuration`)
* **Follow a value into the HTTP header it ends up in,** and use it: sign in after every change. A line break, a semicolon and a non-ASCII character each do something else. (`octopusdeploy_authentication_configuration`)
* **Compare the checks of the server's command line with those of the API.** A check that only one of them has shows what the other one forgot. (`octopusdeploy_authentication_configuration`)
* **Give two resources the same attribute with different values,** and apply three times. Each apply can succeed and undo the last one. (`octopusdeploy_authentication_configuration`)
* **Check pairs of values that limit each other,** with one of the two only held by Octopus, or in another resource. (`octopusdeploy_authentication_configuration`)
* **Switch off the setting that turns another one on,** in the configuration and in Octopus, and name only the other one. A list that is not enforced looks right in the plan, and an empty one looks closed. (`octopusdeploy_authorization_server_configuration`)
* **Send thousands of values in one write** when Octopus names each value it refuses. It shows exactly where the checks of the provider differ, without the rate limit. (`octopusdeploy_authorization_server_configuration`)
* **Call the compiled check of the server with every value it stores.** A small program that references `Octopus.Core.dll` shows values that are stored and can never match, also when the real flow can't run offline. (`octopusdeploy_authorization_server_configuration`)
* **Look up every server message that the documentation quotes.** One that is gone from the source points to behaviour that has changed. (`octopusdeploy_authorization_server_configuration`)
* **Limit the entity in Octopus, leave the limit out of the configuration, and change something else.** Look at the attributes that follow from each other, such as the tenants and the tenanted mode. Losing one can change what the other means. (`octopusdeploy_aws_account`)
* **Import an entity with a secret and use `ignore_changes` for the secret.** A required attribute is then null in the plan. (`octopusdeploy_aws_account`)
* **Search the output of the plan for the secret after every error and warning about it.** With an attribute path, Terraform prints the line of the configuration, also for a sensitive attribute. This was found in a fix, not in the old code. (`octopusdeploy_aws_account`)
* **Compare what the server trims for each value of a pair of credentials.** One can be trimmed and the other not. (`octopusdeploy_aws_account`)
* **Name values that contradict each other and that Octopus corrects without an error,** such as `Untenanted` with tenants, also with members that are only known during the apply. (`octopusdeploy_aws_account`)
* **Look up what an empty list means for each scope separately.** Without environments an account can be used everywhere, without tenants for no tenant. (`octopusdeploy_aws_account`)
* **Disable the entity in Octopus between the plan and the apply,** and let the apply change something else. An SDK v2 update takes what the configuration leaves out from the state, which is as old as the plan. (`octopusdeploy_aws_ecs_cluster_deployment_target`)
* **Give each of 50 entities a new role of its own next to one they all share,** and update them with `-parallelism=30`. One shared role alone did not show the defect. Then switch off only the retry and run it again, to know that the retry is what fixes it. (`octopusdeploy_aws_ecs_cluster_deployment_target`)
* **Write every ID in lower case, also `space_id`.** With `ForceNew`, a difference in case replaces the resource on every apply. (`octopusdeploy_aws_ecs_cluster_deployment_target`)
* **Write every list in the reverse order, with a repeated member and one in another case,** and plan again. SDK v2 does not report an inconsistent result, so only the second plan shows it. (`octopusdeploy_aws_ecs_cluster_deployment_target`)
* **Set credentials that exclude each other,** or a role without the switch that turns it on. Octopus stores both and uses one. (`octopusdeploy_aws_ecs_cluster_deployment_target`)
* **Move the entity to another space while Octopus holds a limit that the configuration does not name.** The replacement is created without it. (`octopusdeploy_aws_ecs_cluster_deployment_target`)
* **Take a list from a resource that changes in the same apply.** A value that the plan derives from it must be unknown, or the apply ends in `Provider produced inconsistent final plan`. This was found in a fix, not in the old code. (`octopusdeploy_aws_ecs_cluster_deployment_target`)
* **Change the entity in Octopus into a form the provider cannot express,** for example another kind of credentials, and then plan, destroy and import. The client library can refuse the answer, and that blocks everything. (`octopusdeploy_aws_elastic_container_registry`)
* **List the entities with the data source while one of them is in such a form.** The client library can drop the whole list without an error. (`octopusdeploy_aws_elastic_container_registry`)
* **Compare the database with what Octopus answers after a create, not only after an update.** One can trim a value that the other stores as it is, and the answer hides it. (`octopusdeploy_aws_elastic_container_registry`)
* **Import an entity with `ignore_changes` for its secret, and change the other half of the credentials,** also to a value that is only known during the apply. (`octopusdeploy_aws_elastic_container_registry`)
* **Find out what Octopus does with a list entry it does not know.** It can store the entry and leave it out where it counts, such as in the subject of a token. (`octopusdeploy_aws_elastic_container_registry`)
* **Change a nested Computed attribute in Octopus that the configuration leaves out,** plan, and then change something else. Without a default the plan shows nothing and the update resets it. (`octopusdeploy_aws_elastic_container_registry`)
* **Put `""` in every list that limits access,** directly and as a value that is only known during the apply, and look at what Octopus holds. SDK v2 drops it, and an empty list can mean "everything". (`octopusdeploy_aws_openid_connect_account`)
* **Generate the token with the compiled code of the server,** for every list of keys: a misspelled one next to a valid one, only misspelled ones, and only keys that can be missing. Compare the subject with what the configuration suggests. (`octopusdeploy_aws_openid_connect_account`)
* **Change every value in Octopus that the configuration leaves out, and plan.** Look for code in the read that only stores a value when the configuration names it. It hides the change, also in an import. (`octopusdeploy_aws_openid_connect_account`)
* **Store a text that is not a number in Octopus** where the provider has a number and the API has a text. (`octopusdeploy_aws_openid_connect_account`)
* **Name map keys that the JSON reader or the SDK uses itself,** such as `$type`, `$id`, `%` and `#`, and give a map value, a name and a description that are a date and time. (`octopusdeploy_aws_openid_connect_account`)

To know that a test covers a defect, run it against an export of the old code as well (`git archive HEAD`). One test for the deadlock passed there, and had to be replaced.
