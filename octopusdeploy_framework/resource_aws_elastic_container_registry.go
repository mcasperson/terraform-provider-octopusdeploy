package octopusdeploy_framework

import (
	"context"
	"fmt"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/core"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/feeds"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal/errors"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

type awsElasticContainerRegistryFeedTypeResource struct {
	*Config
}

const resourceDescription = "aws elastic container registry"

var _ resource.ResourceWithImportState = &awsElasticContainerRegistryFeedTypeResource{}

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

func (r *awsElasticContainerRegistryFeedTypeResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var data *schemas.AwsElasticContainerRegistryFeedTypeResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	awsElasticContainerRegistryFeed, err := createAwsElasticContainerRegistryResourceFromData(data, ctx)
	if err != nil {
		resp.Diagnostics.AddError("unable to create aws elastic container registry", err.Error())
		return
	}

	util.Create(ctx, resourceDescription, data)

	client := r.Config.Client
	createdFeed, err := feeds.Add(client, awsElasticContainerRegistryFeed)
	if err != nil {
		resp.Diagnostics.AddError("unable to create aws elastic container registry", err.Error())
		return
	}

	typedCreatedFeed, err := internal.AsFeed[*feeds.AwsElasticContainerRegistry](createdFeed)
	if err != nil {
		resp.Diagnostics.AddError("unable to create aws elastic container registry", err.Error())
		return
	}
	updateDataFromAwsElasticContainerRegistryFeed(data, feedSpaceID(data.SpaceID, createdFeed.GetSpaceID()), typedCreatedFeed)

	data.ID = types.StringValue(createdFeed.GetID())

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

	client := r.Config.Client
	feed, err := feeds.GetByID(client, data.SpaceID.ValueString(), data.ID.ValueString())
	if err != nil {
		if err := errors.ProcessApiErrorV2(ctx, resp, data, err, "aws elastic container registry"); err != nil {
			resp.Diagnostics.AddError("unable to load aws elastic container registry", err.Error())
		}
		return
	}

	awsElasticContainerRegistryFeed, err := internal.AsFeed[*feeds.AwsElasticContainerRegistry](feed)
	if err != nil {
		resp.Diagnostics.AddError("unable to load aws elastic container registry", err.Error())
		return
	}
	updateDataFromAwsElasticContainerRegistryFeed(data, feedSpaceID(data.SpaceID, feed.GetSpaceID()), awsElasticContainerRegistryFeed)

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

	util.Update(ctx, resourceDescription, data)

	feed, err := createAwsElasticContainerRegistryResourceFromData(data, ctx)
	if err != nil {
		resp.Diagnostics.AddError("unable to load aws elastic container registry feed", err.Error())
		return
	}
	feed.ID = state.ID.ValueString()

	client := r.Config.Client
	updatedFeed, err := feeds.Update(client, feed)
	if err != nil {
		resp.Diagnostics.AddError("unable to update aws elastic container registry feed", err.Error())
		return
	}

	typedUpdatedFeed, err := internal.AsFeed[*feeds.AwsElasticContainerRegistry](updatedFeed)
	if err != nil {
		resp.Diagnostics.AddError("unable to update aws elastic container registry", err.Error())
		return
	}
	updateDataFromAwsElasticContainerRegistryFeed(data, feedSpaceID(data.SpaceID, updatedFeed.GetSpaceID()), typedUpdatedFeed)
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

func createAwsElasticContainerRegistryResourceFromData(data *schemas.AwsElasticContainerRegistryFeedTypeResourceModel, ctx context.Context) (*feeds.AwsElasticContainerRegistry, error) {
	var oidc *feeds.AwsElasticContainerRegistryOidcAuthentication
	// Octopus is asked nothing for this pair: it would create the feed, and the
	// client then refuses the answer and leaves the feed behind.
	if data.AccessKey.ValueString() != "" && data.SecretKey.ValueString() == "" {
		return nil, fmt.Errorf("secret_key is required when access_key is set")
	}
	if data.OidcAuthentication != nil {
		oidc = &feeds.AwsElasticContainerRegistryOidcAuthentication{
			SessionDuration: data.OidcAuthentication.SessionDuration.ValueString(),
			Audience:        data.OidcAuthentication.Audience.ValueString(),
			RoleArn:         data.OidcAuthentication.RoleArn.ValueString(),
			SubjectKeys:     util.ExpandStringList(data.OidcAuthentication.SubjectKey),
		}
	}

	tflog.Debug(ctx, "createAwsElasticContainerRegistryResourceFromData")
	tflog.Debug(ctx, fmt.Sprintf("oidc auth details '%s'", oidc))

	feed, err := feeds.NewAwsElasticContainerRegistry(data.Name.ValueString(), data.AccessKey.ValueString(), core.NewSensitiveValue(data.SecretKey.ValueString()), data.Region.ValueString(), oidc)

	if err != nil {
		return nil, err
	}

	feed.ID = data.ID.ValueString()

	var packageAcquisitionLocationOptions []string
	for _, element := range data.PackageAcquisitionLocationOptions.Elements() {
		packageAcquisitionLocationOptions = append(packageAcquisitionLocationOptions, element.(types.String).ValueString())
	}

	feed.PackageAcquisitionLocationOptions = packageAcquisitionLocationOptions
	feed.SpaceID = data.SpaceID.ValueString()
	feed.AccessKey = data.AccessKey.ValueString()
	feed.SecretKey = core.NewSensitiveValue(data.SecretKey.ValueString())
	feed.OidcAuthentication = oidc

	return feed, nil
}

func updateDataFromAwsElasticContainerRegistryFeed(data *schemas.AwsElasticContainerRegistryFeedTypeResourceModel, spaceId string, feed *feeds.AwsElasticContainerRegistry) {
	data.AccessKey = feedOptionalString(data.AccessKey, feed.AccessKey)
	data.Name = types.StringValue(feed.Name)
	data.SpaceID = types.StringValue(spaceId)
	data.Region = types.StringValue(feed.Region)

	packageAcquisitionLocationOptionsList := make([]attr.Value, len(feed.PackageAcquisitionLocationOptions))
	for i, option := range feed.PackageAcquisitionLocationOptions {
		packageAcquisitionLocationOptionsList[i] = types.StringValue(option)
	}

	var packageAcquisitionLocationOptionsListValue, _ = types.ListValue(types.StringType, packageAcquisitionLocationOptionsList)
	data.PackageAcquisitionLocationOptions = packageAcquisitionLocationOptionsListValue
	data.ID = types.StringValue(feed.GetID())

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
	} else if data.OidcAuthentication != nil && data.OidcAuthentication.SessionDuration.IsUnknown() {
		data.OidcAuthentication.SessionDuration = types.StringNull()
	}
}

func (*awsElasticContainerRegistryFeedTypeResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	importFeed(ctx, req, resp)
}
