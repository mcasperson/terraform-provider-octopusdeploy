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
		Description: "The ID of the AWS account used to connect to the ECS cluster. This is required unless `use_instance_role` is enabled.",
		Optional:    true,
		Type:        schema.TypeString,
	}

	awsEcsClusterDeploymentTargetSchema["assume_role"] = &schema.Schema{
		Description: "Whether Octopus should assume an IAM role when connecting to the ECS cluster. When enabled, `assumed_role_arn` is required.",
		Optional:    true,
		Type:        schema.TypeBool,
	}

	awsEcsClusterDeploymentTargetSchema["assume_role_external_id"] = &schema.Schema{
		Description: "The external ID passed to AWS when assuming the role defined by `assumed_role_arn`.",
		Optional:    true,
		Type:        schema.TypeString,
	}

	awsEcsClusterDeploymentTargetSchema["assume_role_session_duration_seconds"] = &schema.Schema{
		Description: "The duration in seconds of the assumed role session.",
		Optional:    true,
		Type:        schema.TypeInt,
	}

	awsEcsClusterDeploymentTargetSchema["assumed_role_arn"] = &schema.Schema{
		Description: "The ARN of the IAM role to assume when connecting to the ECS cluster. The ARN must start with `arn:`.",
		Optional:    true,
		Type:        schema.TypeString,
	}

	awsEcsClusterDeploymentTargetSchema["assumed_role_session"] = &schema.Schema{
		Description: "The session name used when assuming the role defined by `assumed_role_arn`.",
		Optional:    true,
		Type:        schema.TypeString,
	}

	awsEcsClusterDeploymentTargetSchema["cluster_name"] = &schema.Schema{
		Description: "The name of the ECS cluster. Cluster names contain between 1 and 255 alphanumeric characters or hyphens.",
		Required:    true,
		Type:        schema.TypeString,
	}

	awsEcsClusterDeploymentTargetSchema["default_worker_pool_id"] = &schema.Schema{
		Description: "The ID of the worker pool that steps running against this deployment target are executed on.",
		Optional:    true,
		Type:        schema.TypeString,
	}

	awsEcsClusterDeploymentTargetSchema["region"] = &schema.Schema{
		Description: "The AWS region hosting the ECS cluster, for example `us-east-1`.",
		Required:    true,
		Type:        schema.TypeString,
	}

	awsEcsClusterDeploymentTargetSchema["use_instance_role"] = &schema.Schema{
		Description: "Whether the role of the Octopus Server instance (or the worker pool used by the deployment target) is used to connect to the ECS cluster, rather than the account defined by `account_id`.",
		Optional:    true,
		Type:        schema.TypeBool,
	}

	return awsEcsClusterDeploymentTargetSchema
}

func setAwsEcsClusterDeploymentTarget(ctx context.Context, d *schema.ResourceData, deploymentTarget *machines.DeploymentTarget) error {
	endpointResource, err := machines.ToEndpointResource(deploymentTarget.Endpoint)
	if err != nil {
		return err
	}

	d.Set("account_id", endpointResource.AccountID)
	d.Set("assume_role", endpointResource.AssumeRole)
	d.Set("assume_role_external_id", endpointResource.AssumeRoleExternalID)
	d.Set("assume_role_session_duration_seconds", endpointResource.AssumeRoleSessionDurationSeconds)
	d.Set("assumed_role_arn", endpointResource.AssumedRoleARN)
	d.Set("assumed_role_session", endpointResource.AssumedRoleSession)
	d.Set("cluster_name", endpointResource.ClusterName)
	d.Set("default_worker_pool_id", endpointResource.DefaultWorkerPoolID)
	d.Set("region", endpointResource.Region)
	d.Set("use_instance_role", endpointResource.UseInstanceRole)

	return setDeploymentTarget(ctx, d, deploymentTarget)
}
