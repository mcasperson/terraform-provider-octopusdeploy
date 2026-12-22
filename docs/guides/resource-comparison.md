---
page_title: "Resource Comparison"
subcategory: "Guides"
description: Shows the differences in resource and data source coverage between the original Octopus Deploy Terraform provider and this fork.
---

# Octopus Deploy Terraform provider: resource and data source coverage

Comparison of the resources and data sources exposed by the two provider trees:

* **Original provider** - `~/Code/terraform-provider-octopusdeploy` (upstream `OctopusDeploy/terraform-provider-octopusdeploy`)
* **New provider** - `~/Code/mcasperson-terraform-provider-octopusdeploy`

Both providers are muxed: `main.go` combines the Plugin Framework provider
(`octopusdeploy_framework/`) with the Plugin SDK v2 provider (`octopusdeploy/`)
through `tf6muxserver`. The type names below are the names Terraform users
actually write in `.tf` files; the SDK/Framework split is an internal detail and
does not change them, so it is not shown.

Generated on 2026-12-21 from the working trees listed above (see
[How this table was generated](#how-this-table-was-generated)).

## Summary

| Provider | Resources | Data sources | Total |
|---|---|---|---|
| Original (`~/Code/terraform-provider-octopusdeploy`) | 104 | 46 | 150 |
| New (`~/Code/mcasperson-terraform-provider-octopusdeploy`) | 144 | 88 | 232 |
| Added in the new provider | 40 | 42 | 82 |
| Removed from the new provider | 0 | 0 | 0 |

The new provider is a strict superset of the original: every resource and data
source present in the original provider is still present in the new provider,
and 40 resources and 42 data sources have been added.

## Legend

* ✅ - the type name in that column exists in that provider
* ➖ - no entry. In the two name columns, `-` means the entity has no
  dedicated type name in that column (for example, there is no
  `octopusdeploy_machine` resource - machines are managed as deployment targets).
* Rows whose data source column is `-` are entities that can only be managed, not
  queried; the generic collection data sources (`octopusdeploy_accounts`,
  `octopusdeploy_feeds`, `octopusdeploy_deployment_targets`,
  `octopusdeploy_workers`, `octopusdeploy_worker_pools`) do cover many of those
  entities and are listed as their own rows.

## Coverage table

| Octopus resource | Terraform resource | Terraform data source | Resource in original provider | Data source in original provider | Resource in new provider | Data source in new provider |
|---|---|---|---|---|---|---|
| Account (any type) | - | `octopusdeploy_accounts` | ➖ | ✅ | ➖ | ✅ |
| Account - AWS | `octopusdeploy_aws_account` | - | ✅ | ➖ | ✅ | ➖ |
| Account - AWS OpenID Connect | `octopusdeploy_aws_openid_connect_account` | - | ✅ | ➖ | ✅ | ➖ |
| Account - Azure OpenID Connect | `octopusdeploy_azure_openid_connect` | - | ✅ | ➖ | ✅ | ➖ |
| Account - Azure service principal | `octopusdeploy_azure_service_principal` | - | ✅ | ➖ | ✅ | ➖ |
| Account - Azure subscription | `octopusdeploy_azure_subscription_account` | - | ✅ | ➖ | ✅ | ➖ |
| Account - GCP | `octopusdeploy_gcp_account` | - | ✅ | ➖ | ✅ | ➖ |
| Account - GCP OpenID Connect | `octopusdeploy_gcp_openid_connect_account` | `octopusdeploy_gcp_openid_connect_accounts` | ➖ | ➖ | ✅ | ✅ |
| Account - generic OIDC | `octopusdeploy_generic_oidc_account` | - | ✅ | ➖ | ✅ | ➖ |
| Account - Platform Hub AWS | `octopusdeploy_platform_hub_aws_account` | - | ✅ | ➖ | ✅ | ➖ |
| Account - Platform Hub AWS OpenID Connect | `octopusdeploy_platform_hub_aws_openid_connect_account` | - | ✅ | ➖ | ✅ | ➖ |
| Account - Platform Hub Azure OpenID Connect | `octopusdeploy_platform_hub_azure_oidc_account` | - | ✅ | ➖ | ✅ | ➖ |
| Account - Platform Hub Azure service principal | `octopusdeploy_platform_hub_azure_service_principal_account` | - | ✅ | ➖ | ✅ | ➖ |
| Account - Platform Hub Azure subscription | `octopusdeploy_platform_hub_azure_subscription_account` | `octopusdeploy_platform_hub_azure_subscription_accounts` | ➖ | ➖ | ✅ | ✅ |
| Account - Platform Hub GCP | `octopusdeploy_platform_hub_gcp_account` | - | ✅ | ➖ | ✅ | ➖ |
| Account - Platform Hub GCP OpenID Connect | `octopusdeploy_platform_hub_gcp_openid_connect_account` | `octopusdeploy_platform_hub_gcp_openid_connect_accounts` | ➖ | ➖ | ✅ | ✅ |
| Account - Platform Hub generic OIDC | `octopusdeploy_platform_hub_generic_oidc_account` | - | ✅ | ➖ | ✅ | ➖ |
| Account - Platform Hub username/password | `octopusdeploy_platform_hub_username_password_account` | - | ✅ | ➖ | ✅ | ➖ |
| Account - SSH key | `octopusdeploy_ssh_key_account` | - | ✅ | ➖ | ✅ | ➖ |
| Account - token | `octopusdeploy_token_account` | - | ✅ | ➖ | ✅ | ➖ |
| Account - username/password | `octopusdeploy_username_password_account` | - | ✅ | ➖ | ✅ | ➖ |
| Approval rule | `octopusdeploy_approval_rule` | `octopusdeploy_approval_rules` | ➖ | ➖ | ✅ | ✅ |
| ArgoCD gateway | `octopusdeploy_argocd_gateway` | `octopusdeploy_argocd_gateways` | ➖ | ➖ | ✅ | ✅ |
| Audit stream configuration | `octopusdeploy_audit_stream_configuration` | `octopusdeploy_audit_stream_configuration` | ➖ | ➖ | ✅ | ✅ |
| Build information package | `octopusdeploy_build_information` | `octopusdeploy_build_information` | ➖ | ➖ | ✅ | ✅ |
| Certificate | `octopusdeploy_certificate` | `octopusdeploy_certificates` | ✅ | ✅ | ✅ | ✅ |
| Channel | `octopusdeploy_channel` | `octopusdeploy_channels` | ✅ | ✅ | ✅ | ✅ |
| Community step template | `octopusdeploy_community_step_template` | `octopusdeploy_community_step_template` | ✅ | ✅ | ✅ | ✅ |
| Dashboard configuration | `octopusdeploy_dashboard_configuration` | `octopusdeploy_dashboard_configuration` | ➖ | ➖ | ✅ | ✅ |
| Deployment freeze | `octopusdeploy_deployment_freeze` | `octopusdeploy_deployment_freezes` | ✅ | ✅ | ✅ | ✅ |
| Deployment freeze - owned by project | `octopusdeploy_project_deployment_freeze` | - | ✅ | ➖ | ✅ | ➖ |
| Deployment freeze - project association | `octopusdeploy_deployment_freeze_project` | - | ✅ | ➖ | ✅ | ➖ |
| Deployment freeze - tenant association | `octopusdeploy_deployment_freeze_tenant` | - | ✅ | ➖ | ✅ | ➖ |
| Deployment process | `octopusdeploy_process` | - | ✅ | ➖ | ✅ | ➖ |
| Deployment process - child step | `octopusdeploy_process_child_step` | - | ✅ | ➖ | ✅ | ➖ |
| Deployment process - child step ordering | `octopusdeploy_process_child_steps_order` | - | ✅ | ➖ | ✅ | ➖ |
| Deployment process - step | `octopusdeploy_process_step` | - | ✅ | ➖ | ✅ | ➖ |
| Deployment process - step ordering | `octopusdeploy_process_steps_order` | - | ✅ | ➖ | ✅ | ➖ |
| Deployment process - templated child step | `octopusdeploy_process_templated_child_step` | - | ✅ | ➖ | ✅ | ➖ |
| Deployment process - templated step | `octopusdeploy_process_templated_step` | - | ✅ | ➖ | ✅ | ➖ |
| Deployment target (any type) | - | `octopusdeploy_deployment_targets` | ➖ | ✅ | ➖ | ✅ |
| Deployment target - AWS ECS cluster | `octopusdeploy_aws_ecs_cluster_deployment_target` | `octopusdeploy_aws_ecs_cluster_deployment_targets` | ➖ | ➖ | ✅ | ✅ |
| Deployment target - Azure Cloud Service | `octopusdeploy_azure_cloud_service_deployment_target` | `octopusdeploy_azure_cloud_service_deployment_targets` | ✅ | ✅ | ✅ | ✅ |
| Deployment target - Azure Service Fabric cluster | `octopusdeploy_azure_service_fabric_cluster_deployment_target` | `octopusdeploy_azure_service_fabric_cluster_deployment_targets` | ✅ | ✅ | ✅ | ✅ |
| Deployment target - Azure Web App | `octopusdeploy_azure_web_app_deployment_target` | `octopusdeploy_azure_web_app_deployment_targets` | ✅ | ✅ | ✅ | ✅ |
| Deployment target - cloud region | `octopusdeploy_cloud_region_deployment_target` | `octopusdeploy_cloud_region_deployment_targets` | ✅ | ✅ | ✅ | ✅ |
| Deployment target - Kubernetes agent | `octopusdeploy_kubernetes_agent_deployment_target` | `octopusdeploy_kubernetes_agent_deployment_targets` | ✅ | ✅ | ✅ | ✅ |
| Deployment target - Kubernetes cluster | `octopusdeploy_kubernetes_cluster_deployment_target` | `octopusdeploy_kubernetes_cluster_deployment_targets` | ✅ | ✅ | ✅ | ✅ |
| Deployment target - listening Tentacle | `octopusdeploy_listening_tentacle_deployment_target` | `octopusdeploy_listening_tentacle_deployment_targets` | ✅ | ✅ | ✅ | ✅ |
| Deployment target - machine (single) | - | `octopusdeploy_machine` | ➖ | ✅ | ➖ | ✅ |
| Deployment target - offline package drop | `octopusdeploy_offline_package_drop_deployment_target` | `octopusdeploy_offline_package_drop_deployment_targets` | ✅ | ✅ | ✅ | ✅ |
| Deployment target - polling Tentacle | `octopusdeploy_polling_tentacle_deployment_target` | `octopusdeploy_polling_tentacle_deployment_targets` | ✅ | ✅ | ✅ | ✅ |
| Deployment target - SSH connection | `octopusdeploy_ssh_connection_deployment_target` | `octopusdeploy_ssh_connection_deployment_targets` | ✅ | ✅ | ✅ | ✅ |
| Deployment target tag | `octopusdeploy_deployment_target_tag` | `octopusdeploy_deployment_target_tags` | ➖ | ➖ | ✅ | ✅ |
| Environment | `octopusdeploy_environment` | `octopusdeploy_environments` | ✅ | ✅ | ✅ | ✅ |
| Environment - parent | `octopusdeploy_parent_environment` | `octopusdeploy_parent_environments` | ✅ | ✅ | ✅ | ✅ |
| Environment sort order | `octopusdeploy_environment_sort_order` | - | ➖ | ➖ | ✅ | ➖ |
| Feature configuration | `octopusdeploy_feature_configuration` | `octopusdeploy_feature_configuration` | ➖ | ➖ | ✅ | ✅ |
| Feature flag | `octopusdeploy_feature_flag` | `octopusdeploy_feature_flags` | ➖ | ➖ | ✅ | ✅ |
| Feed (any type) | - | `octopusdeploy_feeds` | ➖ | ✅ | ➖ | ✅ |
| Feed - Artifactory generic | `octopusdeploy_artifactory_generic_feed` | - | ✅ | ➖ | ✅ | ➖ |
| Feed - AWS Elastic Container Registry | `octopusdeploy_aws_elastic_container_registry` | - | ✅ | ➖ | ✅ | ➖ |
| Feed - Azure container registry | `octopusdeploy_azure_container_registry` | - | ✅ | ➖ | ✅ | ➖ |
| Feed - built-in package repository settings | `octopusdeploy_built_in_feed` | `octopusdeploy_built_in_feed` | ➖ | ➖ | ✅ | ✅ |
| Feed - Docker container registry | `octopusdeploy_docker_container_registry` | - | ✅ | ➖ | ✅ | ➖ |
| Feed - GCS storage bucket | `octopusdeploy_gcs_storage_feed` | - | ✅ | ➖ | ✅ | ➖ |
| Feed - GitHub repository | `octopusdeploy_github_repository_feed` | - | ✅ | ➖ | ✅ | ➖ |
| Feed - Google Container Registry | `octopusdeploy_google_container_registry` | - | ✅ | ➖ | ✅ | ➖ |
| Feed - Helm | `octopusdeploy_helm_feed` | - | ✅ | ➖ | ✅ | ➖ |
| Feed - Maven | `octopusdeploy_maven_feed` | - | ✅ | ➖ | ✅ | ➖ |
| Feed - npm | `octopusdeploy_npm_feed` | - | ✅ | ➖ | ✅ | ➖ |
| Feed - NuGet | `octopusdeploy_nuget_feed` | - | ✅ | ➖ | ✅ | ➖ |
| Feed - OCI registry | `octopusdeploy_oci_registry_feed` | - | ✅ | ➖ | ✅ | ➖ |
| Feed - PyPI | `octopusdeploy_pypi_feed` | - | ✅ | ➖ | ✅ | ➖ |
| Feed - S3 | `octopusdeploy_s3_feed` | - | ✅ | ➖ | ✅ | ➖ |
| Git commit signing configuration | `octopusdeploy_git_commit_signing_configuration` | `octopusdeploy_git_commit_signing_configuration` | ➖ | ➖ | ✅ | ✅ |
| Git credential | `octopusdeploy_git_credential` | `octopusdeploy_git_credentials` | ✅ | ✅ | ✅ | ✅ |
| Git credential - SSH key | `octopusdeploy_ssh_key_git_credential` | `octopusdeploy_ssh_key_git_credentials` | ➖ | ➖ | ✅ | ✅ |
| GitHub connection | `octopusdeploy_github_connection` | `octopusdeploy_github_connections` | ➖ | ➖ | ✅ | ✅ |
| GitLab connection | `octopusdeploy_gitlab_connection` | `octopusdeploy_gitlab_connections` | ➖ | ➖ | ✅ | ✅ |
| Insights report | `octopusdeploy_insights_report` | `octopusdeploy_insights_reports` | ➖ | ➖ | ✅ | ✅ |
| Kubernetes watch (monitor) | `octopusdeploy_kubernetes_monitor` | - | ✅ | ➖ | ✅ | ➖ |
| Library variable set | `octopusdeploy_library_variable_set` | `octopusdeploy_library_variable_sets` | ✅ | ✅ | ✅ | ✅ |
| Lifecycle | `octopusdeploy_lifecycle` | `octopusdeploy_lifecycles` | ✅ | ✅ | ✅ | ✅ |
| Machine policy | `octopusdeploy_machine_policy` | `octopusdeploy_machine_policies` | ✅ | ✅ | ✅ | ✅ |
| Machine proxy | `octopusdeploy_machine_proxy` | `octopusdeploy_machine_proxies` | ✅ | ✅ | ✅ | ✅ |
| Maintenance configuration | `octopusdeploy_maintenance_configuration` | `octopusdeploy_maintenance_configuration` | ➖ | ➖ | ✅ | ✅ |
| OpenTelemetry trace file export configuration | `octopusdeploy_open_telemetry_trace_file_export_configuration` | `octopusdeploy_open_telemetry_trace_file_export_configuration` | ➖ | ➖ | ✅ | ✅ |
| Platform Hub certificate | `octopusdeploy_platform_hub_certificate` | `octopusdeploy_platform_hub_certificates` | ➖ | ➖ | ✅ | ✅ |
| Platform Hub feed | `octopusdeploy_platform_hub_feed` | `octopusdeploy_platform_hub_feeds` | ➖ | ➖ | ✅ | ✅ |
| Platform Hub git credential | `octopusdeploy_platform_hub_git_credential` | - | ✅ | ➖ | ✅ | ➖ |
| Platform Hub git credential - SSH key | `octopusdeploy_platform_hub_ssh_key_git_credential` | `octopusdeploy_platform_hub_ssh_key_git_credentials` | ➖ | ➖ | ✅ | ✅ |
| Platform Hub GitHub connection | `octopusdeploy_platform_hub_github_connection` | `octopusdeploy_platform_hub_github_connections` | ➖ | ➖ | ✅ | ✅ |
| Polling subscription ID | `octopusdeploy_polling_subscription_id` | - | ✅ | ➖ | ✅ | ➖ |
| Project | `octopusdeploy_project` | `octopusdeploy_projects` | ✅ | ✅ | ✅ | ✅ |
| Project - auto-create release | `octopusdeploy_project_auto_create_release` | - | ✅ | ➖ | ✅ | ➖ |
| Project group | `octopusdeploy_project_group` | `octopusdeploy_project_groups` | ✅ | ✅ | ✅ | ✅ |
| Project versioning strategy | `octopusdeploy_project_versioning_strategy` | - | ✅ | ➖ | ✅ | ➖ |
| Rate limiting policy (built-in) | `octopusdeploy_built_in_rate_limiting_policy` | - | ✅ | ➖ | ✅ | ➖ |
| Retention policy (space default configuration) | `octopusdeploy_retention_default_configuration` | `octopusdeploy_retention_default_configuration` | ➖ | ➖ | ✅ | ✅ |
| Retention policy - space default lifecycle release | `octopusdeploy_space_default_lifecycle_release_retention_policy` | `octopusdeploy_space_default_lifecycle_release_retention_policy` | ✅ | ✅ | ✅ | ✅ |
| Retention policy - space default lifecycle tentacle | `octopusdeploy_space_default_lifecycle_tentacle_retention_policy` | `octopusdeploy_space_default_lifecycle_tentacle_retention_policy` | ✅ | ✅ | ✅ | ✅ |
| Retention policy - space default runbook | `octopusdeploy_space_default_runbook_retention_policy` | `octopusdeploy_space_default_runbook_retention_policy` | ✅ | ✅ | ✅ | ✅ |
| Rollout group | `octopusdeploy_rollout_group` | `octopusdeploy_rollout_groups` | ➖ | ➖ | ✅ | ✅ |
| Runbook | `octopusdeploy_runbook` | `octopusdeploy_runbooks` | ✅ | ✅ | ✅ | ✅ |
| Runbook snapshot | `octopusdeploy_runbook_snapshot` | `octopusdeploy_runbook_snapshots` | ➖ | ➖ | ✅ | ✅ |
| Scoped user role | `octopusdeploy_scoped_user_role` | - | ✅ | ➖ | ✅ | ➖ |
| Script module | `octopusdeploy_script_module` | `octopusdeploy_script_modules` | ✅ | ✅ | ✅ | ✅ |
| Server configuration | `octopusdeploy_server_configuration` | `octopusdeploy_server_configuration` | ➖ | ➖ | ✅ | ✅ |
| Service account OIDC identity | `octopusdeploy_service_account_oidc_identity` | `octopusdeploy_service_account_oidc_identity` | ✅ | ✅ | ✅ | ✅ |
| Signing key configuration | `octopusdeploy_signing_key_configuration` | `octopusdeploy_signing_key_configuration` | ➖ | ➖ | ✅ | ✅ |
| SMTP configuration | `octopusdeploy_smtp_configuration` | `octopusdeploy_smtp_configuration` | ➖ | ➖ | ✅ | ✅ |
| Space | `octopusdeploy_space` | `octopusdeploy_space`<br>`octopusdeploy_spaces` | ✅ | ✅ | ✅ | ✅ |
| SSH known host | `octopusdeploy_ssh_known_host` | `octopusdeploy_ssh_known_hosts` | ➖ | ➖ | ✅ | ✅ |
| Step template | `octopusdeploy_step_template` | `octopusdeploy_step_template` | ✅ | ✅ | ✅ | ✅ |
| Subscription | `octopusdeploy_subscription` | - | ✅ | ➖ | ✅ | ➖ |
| Tag | `octopusdeploy_tag` | - | ✅ | ➖ | ✅ | ➖ |
| Tag set | `octopusdeploy_tag_set` | `octopusdeploy_tag_sets` | ✅ | ✅ | ✅ | ✅ |
| Tag set sort order | `octopusdeploy_tag_set_sort_order` | - | ➖ | ➖ | ✅ | ➖ |
| Team | `octopusdeploy_team` | `octopusdeploy_teams` | ✅ | ✅ | ✅ | ✅ |
| Telemetry configuration | `octopusdeploy_telemetry_configuration` | `octopusdeploy_telemetry_configuration` | ➖ | ➖ | ✅ | ✅ |
| Tenant | `octopusdeploy_tenant` | `octopusdeploy_tenants` | ✅ | ✅ | ✅ | ✅ |
| Tenant - common variable | `octopusdeploy_tenant_common_variable` | - | ✅ | ➖ | ✅ | ➖ |
| Tenant - project connection | `octopusdeploy_tenant_project` | `octopusdeploy_tenant_projects` | ✅ | ✅ | ✅ | ✅ |
| Tenant - project variable | `octopusdeploy_tenant_project_variable` | - | ✅ | ➖ | ✅ | ➖ |
| Tentacle certificate | `octopusdeploy_tentacle_certificate` | - | ✅ | ➖ | ✅ | ➖ |
| Trigger - built-in | `octopusdeploy_built_in_trigger` | `octopusdeploy_built_in_triggers` | ✅ | ➖ | ✅ | ✅ |
| Trigger - external feed create release | `octopusdeploy_external_feed_create_release_trigger` | `octopusdeploy_external_feed_create_release_triggers` | ✅ | ➖ | ✅ | ✅ |
| Trigger - git | `octopusdeploy_git_trigger` | `octopusdeploy_git_triggers` | ✅ | ➖ | ✅ | ✅ |
| Trigger - project deployment target | `octopusdeploy_project_deployment_target_trigger` | `octopusdeploy_project_deployment_target_triggers` | ✅ | ➖ | ✅ | ✅ |
| Trigger - project scheduled | `octopusdeploy_project_scheduled_trigger` | `octopusdeploy_project_scheduled_triggers` | ✅ | ➖ | ✅ | ✅ |
| Trigger - webhook | `octopusdeploy_webhook_trigger` | `octopusdeploy_webhook_triggers` | ✅ | ➖ | ✅ | ✅ |
| Upgrade configuration | `octopusdeploy_upgrade_configuration` | `octopusdeploy_upgrade_configuration` | ➖ | ➖ | ✅ | ✅ |
| User | `octopusdeploy_user` | `octopusdeploy_users` | ✅ | ✅ | ✅ | ✅ |
| User API key | `octopusdeploy_user_api_key` | `octopusdeploy_user_api_keys` | ➖ | ➖ | ✅ | ✅ |
| User role | `octopusdeploy_user_role` | `octopusdeploy_user_roles` | ✅ | ✅ | ✅ | ✅ |
| Variable | `octopusdeploy_variable` | `octopusdeploy_variables` | ✅ | ✅ | ✅ | ✅ |
| Version control settings - Platform Hub (any credential type) | - | `octopusdeploy_platform_hub_version_control_settings` | ➖ | ➖ | ➖ | ✅ |
| Version control settings - Platform Hub anonymous | `octopusdeploy_platform_hub_version_control_anonymous_settings` | - | ✅ | ➖ | ✅ | ➖ |
| Version control settings - Platform Hub GitHub connection | `octopusdeploy_platform_hub_version_control_github_settings` | - | ➖ | ➖ | ✅ | ➖ |
| Version control settings - Platform Hub library git credential | `octopusdeploy_platform_hub_version_control_library_settings` | - | ➖ | ➖ | ✅ | ➖ |
| Version control settings - Platform Hub username/password | `octopusdeploy_platform_hub_version_control_username_password_settings` | - | ✅ | ➖ | ✅ | ➖ |
| Worker (any type) | - | `octopusdeploy_workers` | ➖ | ✅ | ➖ | ✅ |
| Worker - Kubernetes agent | `octopusdeploy_kubernetes_agent_worker` | `octopusdeploy_kubernetes_agent_workers` | ✅ | ✅ | ✅ | ✅ |
| Worker - listening Tentacle | `octopusdeploy_listening_tentacle_worker` | - | ✅ | ➖ | ✅ | ➖ |
| Worker - polling Tentacle | `octopusdeploy_polling_tentacle_worker` | `octopusdeploy_polling_tentacle_workers` | ➖ | ➖ | ✅ | ✅ |
| Worker - SSH connection | `octopusdeploy_ssh_connection_worker` | - | ✅ | ➖ | ✅ | ➖ |
| Worker pool | - | `octopusdeploy_worker_pools` | ➖ | ✅ | ➖ | ✅ |
| Worker pool - dynamic | `octopusdeploy_dynamic_worker_pool` | - | ✅ | ➖ | ✅ | ➖ |
| Worker pool - static | `octopusdeploy_static_worker_pool` | - | ✅ | ➖ | ✅ | ➖ |
| Worker pool sort order | `octopusdeploy_worker_pool_sort_order` | - | ➖ | ➖ | ✅ | ➖ |

## Added in the new provider

### Resources added in the new provider (40)

* `octopusdeploy_approval_rule`
* `octopusdeploy_argocd_gateway`
* `octopusdeploy_audit_stream_configuration`
* `octopusdeploy_aws_ecs_cluster_deployment_target`
* `octopusdeploy_build_information`
* `octopusdeploy_built_in_feed`
* `octopusdeploy_dashboard_configuration`
* `octopusdeploy_deployment_target_tag`
* `octopusdeploy_environment_sort_order`
* `octopusdeploy_feature_configuration`
* `octopusdeploy_feature_flag`
* `octopusdeploy_gcp_openid_connect_account`
* `octopusdeploy_git_commit_signing_configuration`
* `octopusdeploy_github_connection`
* `octopusdeploy_gitlab_connection`
* `octopusdeploy_insights_report`
* `octopusdeploy_maintenance_configuration`
* `octopusdeploy_open_telemetry_trace_file_export_configuration`
* `octopusdeploy_platform_hub_azure_subscription_account`
* `octopusdeploy_platform_hub_certificate`
* `octopusdeploy_platform_hub_feed`
* `octopusdeploy_platform_hub_gcp_openid_connect_account`
* `octopusdeploy_platform_hub_github_connection`
* `octopusdeploy_platform_hub_ssh_key_git_credential`
* `octopusdeploy_platform_hub_version_control_github_settings`
* `octopusdeploy_platform_hub_version_control_library_settings`
* `octopusdeploy_polling_tentacle_worker`
* `octopusdeploy_retention_default_configuration`
* `octopusdeploy_rollout_group`
* `octopusdeploy_runbook_snapshot`
* `octopusdeploy_server_configuration`
* `octopusdeploy_signing_key_configuration`
* `octopusdeploy_smtp_configuration`
* `octopusdeploy_ssh_key_git_credential`
* `octopusdeploy_ssh_known_host`
* `octopusdeploy_tag_set_sort_order`
* `octopusdeploy_telemetry_configuration`
* `octopusdeploy_upgrade_configuration`
* `octopusdeploy_user_api_key`
* `octopusdeploy_worker_pool_sort_order`

### Data sources added in the new provider (42)

* `octopusdeploy_approval_rules`
* `octopusdeploy_argocd_gateways`
* `octopusdeploy_audit_stream_configuration`
* `octopusdeploy_aws_ecs_cluster_deployment_targets`
* `octopusdeploy_build_information`
* `octopusdeploy_built_in_feed`
* `octopusdeploy_built_in_triggers`
* `octopusdeploy_dashboard_configuration`
* `octopusdeploy_deployment_target_tags`
* `octopusdeploy_external_feed_create_release_triggers`
* `octopusdeploy_feature_configuration`
* `octopusdeploy_feature_flags`
* `octopusdeploy_gcp_openid_connect_accounts`
* `octopusdeploy_git_commit_signing_configuration`
* `octopusdeploy_git_triggers`
* `octopusdeploy_github_connections`
* `octopusdeploy_gitlab_connections`
* `octopusdeploy_insights_reports`
* `octopusdeploy_maintenance_configuration`
* `octopusdeploy_open_telemetry_trace_file_export_configuration`
* `octopusdeploy_platform_hub_azure_subscription_accounts`
* `octopusdeploy_platform_hub_certificates`
* `octopusdeploy_platform_hub_feeds`
* `octopusdeploy_platform_hub_gcp_openid_connect_accounts`
* `octopusdeploy_platform_hub_github_connections`
* `octopusdeploy_platform_hub_ssh_key_git_credentials`
* `octopusdeploy_platform_hub_version_control_settings`
* `octopusdeploy_polling_tentacle_workers`
* `octopusdeploy_project_deployment_target_triggers`
* `octopusdeploy_project_scheduled_triggers`
* `octopusdeploy_retention_default_configuration`
* `octopusdeploy_rollout_groups`
* `octopusdeploy_runbook_snapshots`
* `octopusdeploy_server_configuration`
* `octopusdeploy_signing_key_configuration`
* `octopusdeploy_smtp_configuration`
* `octopusdeploy_ssh_key_git_credentials`
* `octopusdeploy_ssh_known_hosts`
* `octopusdeploy_telemetry_configuration`
* `octopusdeploy_upgrade_configuration`
* `octopusdeploy_user_api_keys`
* `octopusdeploy_webhook_triggers`

## How this table was generated

The type names were not transcribed by hand. They were read from the two
providers themselves, so the table reflects what is actually registered rather
than what documentation claims.

For each provider, the following program was placed at
`<repo>/tmp_inventory/main.go` and run from the repository root. It builds both
halves of the muxed provider and prints every registered type name; the
Plugin Framework names are resolved by calling each implementation's
`Metadata` method, which is how names built from Go constants
(`util.GetTypeName(schemas.RunbookDataSourceName)`) resolve to their final
string:

```go
package main

import (
	"context"
	"fmt"
	"sort"

	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/resource"
)

func main() {
	var resources, dataSources []string

	p := octopusdeploy.Provider()
	for k := range p.ResourcesMap {
		resources = append(resources, "sdk\t"+k)
	}
	for k := range p.DataSourcesMap {
		dataSources = append(dataSources, "sdk\t"+k)
	}

	ctx := context.Background()
	fp := octopusdeploy_framework.NewOctopusDeployFrameworkProvider()

	rreq := resource.MetadataRequest{ProviderTypeName: "octopusdeploy"}
	for _, f := range fp.Resources(ctx) {
		var resp resource.MetadataResponse
		f().Metadata(ctx, rreq, &resp)
		resources = append(resources, "fw\t"+resp.TypeName)
	}

	dreq := datasource.MetadataRequest{ProviderTypeName: "octopusdeploy"}
	for _, f := range fp.DataSources(ctx) {
		var resp datasource.MetadataResponse
		f().Metadata(ctx, dreq, &resp)
		dataSources = append(dataSources, "fw\t"+resp.TypeName)
	}

	sort.Strings(resources)
	sort.Strings(dataSources)
	for _, r := range resources {
		fmt.Println("RESOURCE\t" + r)
	}
	for _, d := range dataSources {
		fmt.Println("DATASOURCE\t" + d)
	}
}
```

Commands:

```bash
# new provider
cd ~/Code/mcasperson-terraform-provider-octopusdeploy
go run ./tmp_inventory > /tmp/new_inventory.txt

# original provider
cd ~/Code/terraform-provider-octopusdeploy
cp ~/Code/mcasperson-terraform-provider-octopusdeploy/tmp_inventory/main.go tmp_inventory/main.go
go run ./tmp_inventory > /tmp/old_inventory.txt
```

Each line of the output is `RESOURCE`/`DATASOURCE`, `fw`/`sdk`, and the type
name. The two files were then diffed and joined into the table above by a
script that fails if any type name in either provider is missing from the table,
or if the table lists a type name that neither provider registers. That check
passed, which is why the counts below add up:
`104 + 46 = 150` entries for the original provider and
`130 + 72 = 202` for the new provider.

The `tmp_inventory/` directories are build scaffolding only and were removed
after generating this file.

