package octopusdeploy

import (
	"context"
	"fmt"
	"strings"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/machines"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

func expandAwsEcsClusterDeploymentTarget(d *schema.ResourceData) *machines.DeploymentTarget {
	clusterName := d.Get("cluster_name").(string)
	region := d.Get("region").(string)

	endpoint := machines.NewAwsEcsClusterEndpoint(clusterName, region)

	if v, ok := d.GetOk("account_id"); ok {
		endpoint.AccountID = v.(string)
	}

	if v, ok := d.GetOk("assume_role"); ok {
		endpoint.AssumeRole = v.(bool)
	}

	if v, ok := d.GetOk("assume_role_external_id"); ok {
		endpoint.AssumeRoleExternalID = v.(string)
	}

	if v, ok := d.GetOk("assume_role_session_duration_seconds"); ok {
		endpoint.AssumeRoleSessionDurationSeconds = v.(int)
	}

	if v, ok := d.GetOk("assumed_role_arn"); ok {
		endpoint.AssumedRoleARN = v.(string)
	}

	if v, ok := d.GetOk("assumed_role_session"); ok {
		endpoint.AssumedRoleSession = v.(string)
	}

	if v, ok := d.GetOk("default_worker_pool_id"); ok {
		endpoint.DefaultWorkerPoolID = v.(string)
	}

	if v, ok := d.GetOk("use_instance_role"); ok {
		endpoint.UseInstanceRole = v.(bool)
	}

	deploymentTarget := expandDeploymentTarget(d)
	deploymentTarget.Endpoint = endpoint
	return deploymentTarget
}

func flattenAwsEcsClusterDeploymentTarget(deploymentTarget *machines.DeploymentTarget) map[string]interface{} {
	if deploymentTarget == nil {
		return nil
	}

	flattenedDeploymentTarget := flattenDeploymentTarget(deploymentTarget)
	endpointResource := endpointResourceOrEmpty(deploymentTarget.Endpoint)
	flattenedDeploymentTarget["account_id"] = endpointResource.AccountID
	flattenedDeploymentTarget["assume_role"] = endpointResource.AssumeRole
	flattenedDeploymentTarget["assume_role_external_id"] = endpointResource.AssumeRoleExternalID
	flattenedDeploymentTarget["assume_role_session_duration_seconds"] = endpointResource.AssumeRoleSessionDurationSeconds
	flattenedDeploymentTarget["assumed_role_arn"] = endpointResource.AssumedRoleARN
	flattenedDeploymentTarget["assumed_role_session"] = endpointResource.AssumedRoleSession
	flattenedDeploymentTarget["cluster_name"] = endpointResource.ClusterName
	flattenedDeploymentTarget["default_worker_pool_id"] = endpointResource.DefaultWorkerPoolID
	flattenedDeploymentTarget["region"] = endpointResource.Region
	flattenedDeploymentTarget["use_instance_role"] = endpointResource.UseInstanceRole
	return flattenedDeploymentTarget
}

func getAwsEcsClusterDeploymentTargetDataSchema() map[string]*schema.Schema {
	dataSchema := getAwsEcsClusterDeploymentTargetSchema()
	setDataSchema(&dataSchema)

	deploymentTargetDataSchema := getDeploymentTargetDataSchema()

	deploymentTargetDataSchema["aws_ecs_cluster_deployment_targets"] = &schema.Schema{
		Computed:    true,
		Description: "A list of Amazon ECS cluster deployment targets that match the filter(s).",
		Elem:        &schema.Resource{Schema: dataSchema},
		Optional:    false,
		Type:        schema.TypeList,
	}

	delete(deploymentTargetDataSchema, "communication_styles")
	delete(deploymentTargetDataSchema, "deployment_targets")
	deploymentTargetDataSchema["id"] = getDataSchemaID()

	return deploymentTargetDataSchema
}

func getAwsEcsClusterDeploymentTargetSchema() map[string]*schema.Schema {
	awsEcsClusterDeploymentTargetSchema := getDeploymentTargetSchema()

	awsEcsClusterDeploymentTargetSchema["account_id"] = &schema.Schema{
		Description: "The ID of the AWS account used to connect to the ECS cluster. This is required unless `use_instance_role` is enabled. Only an Amazon Web Services account or an Amazon Web Services OIDC account can be used; any other type is refused with `The account type '…' isn't supported for this endpoint. Supported account types are: 'AmazonWebServicesAccount', 'AmazonWebServicesOidcAccount'`.",
		Optional:    true,
		Type:        schema.TypeString,
	}

	awsEcsClusterDeploymentTargetSchema["assume_role"] = &schema.Schema{
		Description: "Whether Octopus should assume an IAM role when connecting to the ECS cluster. When enabled, `assumed_role_arn` is required - Octopus refuses a target without one with `Role ARN cannot be empty.`",
		Optional:    true,
		Type:        schema.TypeBool,
	}

	awsEcsClusterDeploymentTargetSchema["assume_role_external_id"] = &schema.Schema{
		Description: "The external ID passed to AWS when assuming the role defined by `assumed_role_arn`. Octopus stores it without validation and ignores it unless `assume_role` is enabled.",
		Optional:    true,
		Type:        schema.TypeString,
	}

	awsEcsClusterDeploymentTargetSchema["assume_role_session_duration_seconds"] = &schema.Schema{
		Description: "The duration in seconds of the assumed role session. Octopus stores any number, but AWS only accepts 900 to 43200, so the provider warns about other values. `0` means the default of AWS.",
		Optional:    true,
		Type:        schema.TypeInt,
	}

	awsEcsClusterDeploymentTargetSchema["assumed_role_arn"] = &schema.Schema{
		Description: "The ARN of the IAM role to assume when connecting to the ECS cluster. Octopus only checks that it starts with `arn:`, refusing anything else with `The ARN must be a valid AWS ARN starting with 'arn:'.` It does not check that the ARN names a role or that the role exists, and ignores it unless `assume_role` is enabled. The provider warns when it is set without `assume_role`, because steps then run with the permissions of the account or the worker itself.",
		Optional:    true,
		Type:        schema.TypeString,
	}

	awsEcsClusterDeploymentTargetSchema["assumed_role_session"] = &schema.Schema{
		Description: "The session name used when assuming the role defined by `assumed_role_arn`. Octopus stores it without validation and ignores it unless `assume_role` is enabled.",
		Optional:    true,
		Type:        schema.TypeString,
	}

	awsEcsClusterDeploymentTargetSchema["cluster_name"] = &schema.Schema{
		Description: "The name of the ECS cluster. Octopus requires between 1 and 255 characters containing only letters, digits and hyphens, refusing anything else with `Cluster name is required.`, `Cluster name must be between 1 and 255 characters.` and `Cluster name can only contain alphanumeric characters and hyphens.`",
		Required:    true,
		Type:        schema.TypeString,
	}

	awsEcsClusterDeploymentTargetSchema["default_worker_pool_id"] = &schema.Schema{
		Description: "The ID of the worker pool that steps running against this deployment target are executed on. Octopus does not check that the pool exists, and a step that needs a missing pool fails, so the provider gives a warning when it does not find the pool. Removing the attribute clears the pool rather than keeping the stored one.",
		Optional:    true,
		Type:        schema.TypeString,
	}

	awsEcsClusterDeploymentTargetSchema["region"] = &schema.Schema{
		Description: "The AWS region hosting the ECS cluster, for example `us-east-1`. Octopus checks the format only and never checks that the region exists, so `us-foo-1` is accepted, while a missing region is refused with `Region is required. Please enter a valid AWS region format (e.g., 'us-east-1').` and `eu-west-99`, `us-east-1a`, `US-EAST-1` and `us east 1` with `Please enter a valid AWS region format (e.g., 'us-east-1').`",
		Required:    true,
		Type:        schema.TypeString,
	}

	awsEcsClusterDeploymentTargetSchema["use_instance_role"] = &schema.Schema{
		Description: "Whether the role of the Octopus Server instance (or the worker pool used by the deployment target) is used to connect to the ECS cluster, rather than the account defined by `account_id`. Octopus defaults a machine to `true`, but the provider always sends a value, so leaving this out sets it to `false`. While it is `true`, `account_id` is not used, and the provider warns when both are set.",
		Optional:    true,
		Type:        schema.TypeBool,
	}

	return awsEcsClusterDeploymentTargetSchema
}

// getAwsEcsClusterDeploymentTargetResourceSchema adds what only makes sense for a
// configuration to the schema that the data source uses as well.
func getAwsEcsClusterDeploymentTargetResourceSchema() map[string]*schema.Schema {
	attributes := getAwsEcsClusterDeploymentTargetSchema()
	guardDeploymentTargetSchema(attributes)

	attributes["environments"].Description = "The IDs of the environments the target belongs to. At least one is required. The order is not significant."
	attributes["is_disabled"].Description = "Whether the target is disabled, so that no deployment uses it. When this is left out, a new target is enabled and an existing one stays as it is in Octopus, so removing `is_disabled = true` does not enable the target. Set it to `false` for that."
	attributes["machine_policy_id"].Description = "The ID of the machine policy of the target. When this is left out or empty, the policy that Octopus holds stays."
	attributes["roles"].Description = "The roles (target tags) of the target. At least one is required. The order is not significant. Octopus ignores case and keeps the spelling that another target of the space already uses."
	attributes["space_id"].Description = "The ID of the space of the target. A new value replaces the target. This is refused when Octopus holds `tenants`, `tenant_tags` or `is_disabled` that the configuration does not name, because the new target would not have them."
	attributes["tenant_tags"].Description = "The canonical names of the tenant tags of the target, such as `Region/APAC`. When this is left out, the tags that Octopus holds stay. Use `[]` to remove them."
	attributes["tenanted_deployment_participation"].Description = "Whether the target takes part in deployments with a tenant (`Tenanted`), without one (`Untenanted`) or both (`TenantedOrUntenanted`). When this is left out, `TenantedOrUntenanted` stays, and otherwise the mode is `Tenanted` with `tenants` or `tenant_tags` and `Untenanted` without. `Untenanted` removes tenants and tags that the configuration does not name, and is refused together with ones that it names."
	attributes["tenants"].Description = "The IDs of the tenants of the target. When this is left out, the tenants that Octopus holds stay. Use `[]` to remove them. Without tenants and `tenant_tags`, a `Tenanted` target becomes `Untenanted`, and deployments without a tenant can use it, unless the mode is named. The order is not significant."

	attributes["cluster_name"].DiffSuppressFunc = suppressSurroundingWhiteSpace
	attributes["cluster_name"].ValidateDiagFunc = refuseBlankText
	attributes["region"].DiffSuppressFunc = suppressSurroundingWhiteSpace
	attributes["region"].ValidateDiagFunc = refuseBlankText
	attributes["default_worker_pool_id"].DiffSuppressFunc = suppressCaseDifference
	attributes["assume_role_session_duration_seconds"].ValidateDiagFunc = validateAwsSessionDuration
	for _, name := range []string{"assumed_role_arn", "assumed_role_session", "assume_role_external_id"} {
		attributes[name].ValidateDiagFunc = warnAboutSurroundingWhiteSpace
	}
	return attributes
}

// planAwsEcsClusterDeploymentTarget refuses what Octopus refuses during the apply.
func planAwsEcsClusterDeploymentTarget(ctx context.Context, d *schema.ResourceDiff, m interface{}) error {
	config := d.GetRawConfig()
	isOff := func(name string) bool {
		value := configuredValue(config, name)
		return value.IsKnown() && (value.IsNull() || value.False())
	}
	isEmpty := func(name string) bool {
		value := configuredValue(config, name)
		return value.IsKnown() && (value.IsNull() || strings.TrimSpace(value.AsString()) == "")
	}

	if isOff("use_instance_role") && isEmpty("account_id") {
		return fmt.Errorf("account_id is required unless use_instance_role is true")
	}
	if assumeRole := configuredValue(config, "assume_role"); assumeRole.IsKnown() && !isOff("assume_role") && isEmpty("assumed_role_arn") {
		return fmt.Errorf("assumed_role_arn is required when assume_role is true")
	}
	return planTenantScope(ctx, d, m)
}

// warnAboutUnusedAwsCredentials reports credentials that the configuration names and that
// Octopus stores, but does not use. Steps then run with other permissions than it suggests.
func warnAboutUnusedAwsCredentials(endpoint *machines.AwsEcsClusterEndpoint) diag.Diagnostics {
	var warnings diag.Diagnostics
	if endpoint.UseInstanceRole && endpoint.AccountID != "" {
		warnings = append(warnings, diag.Diagnostic{
			Severity: diag.Warning,
			Summary:  "The AWS account of the deployment target is not used",
			Detail:   "use_instance_role is true, so steps use the role of the worker and not the account in account_id. Remove one of the two.",
		})
	}
	if !endpoint.AssumeRole && endpoint.AssumedRoleARN != "" {
		warnings = append(warnings, diag.Diagnostic{
			Severity: diag.Warning,
			Summary:  "The IAM role of the deployment target is not assumed",
			Detail:   "assumed_role_arn is set but assume_role is not true, so steps run with the permissions of the account or the worker itself. Set assume_role to true, or remove assumed_role_arn.",
		})
	}
	return warnings
}

func setAwsEcsClusterDeploymentTarget(ctx context.Context, d *schema.ResourceData, deploymentTarget *machines.DeploymentTarget) error {
	endpointResource, err := deploymentTargetEndpoint[*machines.AwsEcsClusterEndpoint](deploymentTarget)
	if err != nil {
		return err
	}

	if err := setAttributes(d, map[string]interface{}{
		"account_id":                           endpointResource.AccountID,
		"assume_role":                          endpointResource.AssumeRole,
		"assume_role_external_id":              endpointResource.AssumeRoleExternalID,
		"assume_role_session_duration_seconds": endpointResource.AssumeRoleSessionDurationSeconds,
		"assumed_role_arn":                     endpointResource.AssumedRoleARN,
		"assumed_role_session":                 endpointResource.AssumedRoleSession,
		"cluster_name":                         endpointResource.ClusterName,
		"default_worker_pool_id":               endpointResource.DefaultWorkerPoolID,
		"region":                               endpointResource.Region,
		"use_instance_role":                    endpointResource.UseInstanceRole,
	}); err != nil {
		return err
	}

	previous := map[string]interface{}{}
	for _, name := range deploymentTargetLists {
		previous[name] = d.Get(name)
	}
	if err := setDeploymentTarget(ctx, d, deploymentTarget); err != nil {
		return err
	}
	return setTargetListsKeepingOrder(d, previous, deploymentTarget)
}
