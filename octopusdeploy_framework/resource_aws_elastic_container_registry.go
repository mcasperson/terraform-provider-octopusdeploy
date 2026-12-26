package octopusdeploy_framework

import (
	"context"
	"fmt"
	"strings"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/core"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/feeds"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/newclient"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal/errors"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type awsElasticContainerRegistryFeedTypeResource struct {
	*Config
}

const resourceDescription = "aws elastic container registry"

const awsElasticContainerRegistryFeedTemplate = "/api/{spaceId}/feeds{/id}"

var (
	_ resource.ResourceWithImportState    = &awsElasticContainerRegistryFeedTypeResource{}
	_ resource.ResourceWithModifyPlan     = &awsElasticContainerRegistryFeedTypeResource{}
	_ resource.ResourceWithValidateConfig = &awsElasticContainerRegistryFeedTypeResource{}
)

func NewAwsElasticContainerRegistryFeedResource() resource.Resource {
	return &awsElasticContainerRegistryFeedTypeResource{}
}

func (r *awsElasticContainerRegistryFeedTypeResource) Metadata(ctx context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = util.GetTypeName("aws_elastic_container_registry")
}

func (r *awsElasticContainerRegistryFeedTypeResource) Schema(ctx context.Context, req resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schemas.AwsElasticContainerRegistrySchema{}.GetResourceSchema()
}

func (r *awsElasticContainerRegistryFeedTypeResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.Config = ResourceConfiguration(req, resp)
}

// ValidateConfig checks the credentials. Octopus stores any combination, and uses the access key when there is one.
func (r *awsElasticContainerRegistryFeedTypeResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var accessKey, secretKey types.String
	var oidc types.Object
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("access_key"), &accessKey)...)
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("secret_key"), &secretKey)...)
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("oidc_authentication"), &oidc)...)
	if resp.Diagnostics.HasError() || accessKey.IsUnknown() {
		return
	}

	// None of these has the path of the secret, because Terraform would then print that line of the configuration.
	if accessKey.IsNull() {
		if oidc.IsNull() {
			resp.Diagnostics.AddError("The registry has no credentials", "Set access_key and secret_key, or oidc_authentication.")
		} else if !oidc.IsUnknown() && !secretKey.IsUnknown() && secretKey.ValueString() != "" {
			resp.Diagnostics.AddWarning("The secret key is not used", "secret_key is set without access_key, so the registry uses oidc_authentication. The secret key is not sent to Octopus.")
		}
		return
	}
	if !secretKey.IsUnknown() && strings.TrimSpace(secretKey.ValueString()) == "" {
		resp.Diagnostics.AddAttributeError(path.Root("access_key"), "The access key has no secret key", "secret_key is required when access_key is set, and must not be blank.")
	}
	if !oidc.IsNull() && !oidc.IsUnknown() {
		resp.Diagnostics.AddAttributeWarning(path.Root("oidc_authentication"), "Octopus ignores oidc_authentication",
			"The registry has an access_key, so Octopus authenticates with that and does not store oidc_authentication. Remove one of the two.")
	}
}

// ModifyPlan reports an update that would pair a new access key with the secret of the old one.
func (r *awsElasticContainerRegistryFeedTypeResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.State.Raw.IsNull() || req.Plan.Raw.IsNull() {
		return
	}
	var planned, prior, secretKey, plannedSpace, priorSpace types.String
	resp.Diagnostics.Append(req.Plan.GetAttribute(ctx, path.Root("access_key"), &planned)...)
	resp.Diagnostics.Append(req.State.GetAttribute(ctx, path.Root("access_key"), &prior)...)
	resp.Diagnostics.Append(req.Plan.GetAttribute(ctx, path.Root("secret_key"), &secretKey)...)
	resp.Diagnostics.Append(req.Plan.GetAttribute(ctx, path.Root("space_id"), &plannedSpace)...)
	resp.Diagnostics.Append(req.State.GetAttribute(ctx, path.Root("space_id"), &priorSpace)...)
	// A replacement is planned again as a new feed, with the configured secret.
	if resp.Diagnostics.HasError() || !strings.EqualFold(plannedSpace.ValueString(), priorSpace.ValueString()) {
		return
	}
	checkAwsElasticContainerRegistrySecret(planned, prior, secretKey, &resp.Diagnostics)
}

// checkAwsElasticContainerRegistrySecret refuses a new access key without a secret. The secret is missing from the plan of
// an imported feed when the configuration ignores changes to it.
func checkAwsElasticContainerRegistrySecret(planned, prior, secretKey types.String, diags *diag.Diagnostics) {
	if planned.IsNull() || planned.IsUnknown() || !secretKey.IsNull() || strings.TrimSpace(planned.ValueString()) == strings.TrimSpace(prior.ValueString()) {
		return
	}
	diags.AddAttributeError(path.Root("access_key"), "The new access key has no secret key",
		"access_key changes, but the plan has no secret_key, and Octopus would use the new access key with the secret of the old one. Remove secret_key from ignore_changes for this change.")
}

func (r *awsElasticContainerRegistryFeedTypeResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var data *schemas.AwsElasticContainerRegistryFeedTypeResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	feed, err := createAwsElasticContainerRegistryResourceFromData(data)
	if err != nil {
		resp.Diagnostics.AddError("unable to create aws elastic container registry", err.Error())
		return
	}

	util.Create(ctx, resourceDescription, data)

	createdFeed, err := newclient.Add[feeds.FeedResource](r.Config.Client, awsElasticContainerRegistryFeedTemplate, data.SpaceID.ValueString(), feed)
	if err != nil {
		resp.Diagnostics.AddError("unable to create aws elastic container registry", err.Error())
		return
	}
	updateDataFromAwsElasticContainerRegistryFeed(data, createdFeed)

	util.Created(ctx, resourceDescription)
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *awsElasticContainerRegistryFeedTypeResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var data *schemas.AwsElasticContainerRegistryFeedTypeResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	util.Reading(ctx, resourceDescription, data.GetID())

	// feeds.GetByID fails for a feed without credentials of its own, and that blocked every plan and destroy.
	feed, err := newclient.GetByID[feeds.FeedResource](r.Config.Client, awsElasticContainerRegistryFeedTemplate, data.SpaceID.ValueString(), data.ID.ValueString())
	if err != nil {
		if err := errors.ProcessApiErrorV2(ctx, resp, data, err, "aws elastic container registry"); err != nil {
			resp.Diagnostics.AddError("unable to load aws elastic container registry", err.Error())
		}
		return
	}
	if feed.GetFeedType() != feeds.FeedTypeAwsElasticContainerRegistry {
		resp.Diagnostics.AddError("unable to load aws elastic container registry",
			fmt.Sprintf("feed %s is a %s feed, which this resource cannot manage", feed.GetID(), feed.GetFeedType()))
		return
	}
	updateDataFromAwsElasticContainerRegistryFeed(data, feed)
	if feed.AccessKey != "" && (feed.SecretKey == nil || !feed.SecretKey.HasValue) {
		// The secret was removed in Octopus. This makes the plan add it again.
		data.SecretKey = types.StringNull()
	}

	util.Read(ctx, resourceDescription, data.GetID())
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *awsElasticContainerRegistryFeedTypeResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var data, state *schemas.AwsElasticContainerRegistryFeedTypeResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// The access key can be unknown while planning.
	checkAwsElasticContainerRegistrySecret(data.AccessKey, state.AccessKey, data.SecretKey, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}

	util.Update(ctx, resourceDescription, data)

	feed, err := createAwsElasticContainerRegistryResourceFromData(data)
	if err != nil {
		resp.Diagnostics.AddError("unable to update aws elastic container registry feed", err.Error())
		return
	}
	feed.ID = state.ID.ValueString()

	updatedFeed, err := newclient.Update[feeds.FeedResource](r.Config.Client, awsElasticContainerRegistryFeedTemplate, data.SpaceID.ValueString(), feed.ID, feed)
	if err != nil {
		resp.Diagnostics.AddError("unable to update aws elastic container registry feed", err.Error())
		return
	}
	updateDataFromAwsElasticContainerRegistryFeed(data, updatedFeed)

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
	util.Updated(ctx, resourceDescription, updatedFeed.GetID())
}

func (r *awsElasticContainerRegistryFeedTypeResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var data schemas.AwsElasticContainerRegistryFeedTypeResourceModel

	util.Delete(ctx, resourceDescription, data.GetID())

	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if err := feeds.DeleteByID(r.Config.Client, data.SpaceID.ValueString(), data.ID.ValueString()); err != nil && !errors.IsNotFound(err) {
		resp.Diagnostics.AddError("unable to delete aws elastic container registry feed", err.Error())
		return
	}

	util.Deleted(ctx, resourceDescription, data.GetID())
}

func createAwsElasticContainerRegistryResourceFromData(data *schemas.AwsElasticContainerRegistryFeedTypeResourceModel) (*feeds.FeedResource, error) {
	if strings.TrimSpace(data.Name.ValueString()) == "" {
		return nil, fmt.Errorf("name is empty")
	}

	feed := feeds.NewFeedResource(data.Name.ValueString(), feeds.FeedTypeAwsElasticContainerRegistry)
	feed.SpaceID = data.SpaceID.ValueString()
	feed.Region = data.Region.ValueString()
	// Octopus answers a trimmed access key, but a create stores and uses the one that was sent.
	feed.AccessKey = strings.TrimSpace(data.AccessKey.ValueString())

	if feed.AccessKey != "" {
		feed.SecretKey = core.NewSensitiveValue(data.SecretKey.ValueString())
		if data.SecretKey.IsNull() {
			// This keeps the secret Octopus holds, see checkAwsElasticContainerRegistrySecret.
			feed.SecretKey = &core.SensitiveValue{HasValue: true}
		}
		return feed, nil
	}

	if data.OidcAuthentication != nil {
		feed.OidcAuthentication = feeds.NewAwsOidcAuthentication(
			data.OidcAuthentication.SessionDuration.ValueString(),
			data.OidcAuthentication.Audience.ValueString(),
			data.OidcAuthentication.RoleArn.ValueString(),
			util.ExpandStringList(data.OidcAuthentication.SubjectKey),
		)
	}
	return feed, nil
}

func updateDataFromAwsElasticContainerRegistryFeed(data *schemas.AwsElasticContainerRegistryFeedTypeResourceModel, feed *feeds.FeedResource) {
	data.ID = types.StringValue(feed.GetID())
	data.AccessKey = feedOptionalString(data.AccessKey, feed.AccessKey)
	data.Name = types.StringValue(feed.Name)
	data.SpaceID = types.StringValue(feedSpaceID(data.SpaceID, feed.GetSpaceID()))
	data.Region = types.StringValue(feed.Region)
	data.PackageAcquisitionLocationOptions = util.FlattenStringList(feed.PackageAcquisitionLocationOptions)

	if feed.OidcAuthentication != nil {
		data.OidcAuthentication = &schemas.EcrOidcAuthenticationResourceModel{
			SessionDuration: types.StringValue(feed.OidcAuthentication.SessionDuration),
			Audience:        types.StringValue(feed.OidcAuthentication.Audience),
			RoleArn:         types.StringValue(feed.OidcAuthentication.RoleArn),
			SubjectKey:      util.FlattenStringList(feed.OidcAuthentication.SubjectKeys),
		}
	} else if feed.AccessKey == "" {
		// Octopus ignores the block of a registry with an access key, so one that is
		// configured next to an access key stays in the state.
		data.OidcAuthentication = nil
	}
}

func (*awsElasticContainerRegistryFeedTypeResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	importFeed(ctx, req, resp)
}
