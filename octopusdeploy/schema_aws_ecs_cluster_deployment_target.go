package octopusdeploy

import (
	"context"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/machines"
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
	endpointResource, _ := machines.ToEndpointResource(deploymentTarget.Endpoint)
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
		Description: "The duration in seconds of the assumed role session. Octopus stores any number - `0`, `100` and `999999` were all accepted - and does not apply the limit AWS imposes when the role is assumed.",
		Optional:    true,
		Type:        schema.TypeInt,
	}

	awsEcsClusterDeploymentTargetSchema["assumed_role_arn"] = &schema.Schema{
		Description: "The ARN of the IAM role to assume when connecting to the ECS cluster. Octopus only checks that it starts with `arn:`, refusing anything else with `The ARN must be a valid AWS ARN starting with 'arn:'.` It does not check that the ARN names a role or that the role exists, and ignores it unless `assume_role` is enabled.",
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
		Description: "The ID of the worker pool that steps running against this deployment target are executed on. Octopus does not check that the pool exists - a pool id naming no pool is stored as given. Removing the attribute clears the pool rather than keeping the stored one.",
		Optional:    true,
		Type:        schema.TypeString,
	}

	awsEcsClusterDeploymentTargetSchema["region"] = &schema.Schema{
		Description: "The AWS region hosting the ECS cluster, for example `us-east-1`. Octopus checks the format only and never checks that the region exists, so `us-foo-1` is accepted, while a missing region is refused with `Region is required. Please enter a valid AWS region format (e.g., 'us-east-1').` and `eu-west-99`, `us-east-1a`, `US-EAST-1` and `us east 1` with `Please enter a valid AWS region format (e.g., 'us-east-1').`",
		Required:    true,
		Type:        schema.TypeString,
	}

	awsEcsClusterDeploymentTargetSchema["use_instance_role"] = &schema.Schema{
		Description: "Whether the role of the Octopus Server instance (or the worker pool used by the deployment target) is used to connect to the ECS cluster, rather than the account defined by `account_id`. Octopus defaults a machine to `true`, but the provider always sends a value, so leaving this out sets it to `false`. Octopus insists on neither this nor `account_id`: a target with neither is created and only fails when a step runs against it.",
		Optional:    true,
		Type:        schema.TypeBool,
	}

	return awsEcsClusterDeploymentTargetSchema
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

	return setDeploymentTarget(ctx, d, deploymentTarget)
}
