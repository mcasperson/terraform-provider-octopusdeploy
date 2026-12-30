package octopusdeploy_framework

import (
	"context"
	"fmt"
	"strings"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/core"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/feeds"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal/errors"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

type s3FeedTypeResource struct {
	*Config
}

func NewS3FeedResource() resource.Resource {
	return &s3FeedTypeResource{}
}

var _ resource.ResourceWithImportState = &s3FeedTypeResource{}

func (r *s3FeedTypeResource) Metadata(ctx context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = util.GetTypeName("s3_feed")
}

func (r *s3FeedTypeResource) Schema(ctx context.Context, req resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schemas.S3FeedSchema{}.GetResourceSchema()
}

func (r *s3FeedTypeResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.Config = ResourceConfiguration(req, resp)
}

// ModifyPlan refuses a create without a secret key, and an update that removes the access key.
// A secret key left out of an update is kept, as after an import, because Octopus never returns it.
func (r *s3FeedTypeResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.Plan.Raw.IsNull() {
		return
	}
	var useMachine types.Bool
	var plannedAccess, plannedSecret, priorAccess types.String
	resp.Diagnostics.Append(req.Plan.GetAttribute(ctx, path.Root("use_machine_credentials"), &useMachine)...)
	resp.Diagnostics.Append(req.Plan.GetAttribute(ctx, path.Root("access_key"), &plannedAccess)...)
	resp.Diagnostics.Append(req.Plan.GetAttribute(ctx, path.Root("secret_key"), &plannedSecret)...)
	if resp.Diagnostics.HasError() || useMachine.IsUnknown() || useMachine.ValueBool() {
		return
	}
	if req.State.Raw.IsNull() {
		if plannedAccess.IsNull() || plannedAccess.IsUnknown() || strings.TrimSpace(plannedAccess.ValueString()) == "" {
			resp.Diagnostics.AddAttributeError(path.Root("access_key"), "The S3 feed has no access key",
				"access_key is required when use_machine_credentials is false.")
		}
		if plannedSecret.IsNull() || plannedSecret.IsUnknown() || strings.TrimSpace(plannedSecret.ValueString()) == "" {
			resp.Diagnostics.AddAttributeError(path.Root("secret_key"), "The S3 feed has no secret key",
				"secret_key is required when use_machine_credentials is false.")
		}
		return
	}
	resp.Diagnostics.Append(req.State.GetAttribute(ctx, path.Root("access_key"), &priorAccess)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if (plannedAccess.IsNull() || strings.TrimSpace(plannedAccess.ValueString()) == "") && !priorAccess.IsNull() && strings.TrimSpace(priorAccess.ValueString()) != "" {
		resp.Diagnostics.AddAttributeError(path.Root("access_key"), "The update removes the access key",
			"Octopus requires an access key when use_machine_credentials is false. Set access_key, or switch to machine credentials.")
	}
}

func (r *s3FeedTypeResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var data *schemas.S3FeedTypeResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	feed, err := createS3ResourceFromData(data)
	if err != nil {
		resp.Diagnostics.AddError("unable to create S3 feed", err.Error())
		return
	}

	tflog.Info(ctx, fmt.Sprintf("creating S3 feed: %s", feed.GetName()))

	client := r.Config.Client
	createdFeed, err := feeds.Add(client, feed)
	if err != nil {
		resp.Diagnostics.AddError("unable to create S3 feed", err.Error())
		return
	}

	typedCreatedFeed, err := internal.AsFeed[*feeds.S3Feed](createdFeed)
	if err != nil {
		resp.Diagnostics.AddError("unable to create S3 feed", err.Error())
		return
	}
	updateDataFromS3Feed(data, feedSpaceID(data.SpaceID, createdFeed.GetSpaceID()), typedCreatedFeed)

	tflog.Info(ctx, fmt.Sprintf("S3 feed created (%s)", data.ID))
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *s3FeedTypeResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var data *schemas.S3FeedTypeResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	tflog.Info(ctx, fmt.Sprintf("reading S3 feed (%s)", data.ID))

	client := r.Config.Client
	feed, err := feeds.GetByID(client, data.SpaceID.ValueString(), data.ID.ValueString())
	if err != nil {
		if err := errors.ProcessApiErrorV2(ctx, resp, data, err, "S3 feed"); err != nil {
			resp.Diagnostics.AddError("unable to load S3 feed", err.Error())
		}
		return
	}

	loadedFeed, err := internal.AsFeed[*feeds.S3Feed](feed)
	if err != nil {
		resp.Diagnostics.AddError("unable to load S3 feed", err.Error())
		return
	}
	updateDataFromS3Feed(data, feedSpaceID(data.SpaceID, feed.GetSpaceID()), loadedFeed)

	tflog.Info(ctx, fmt.Sprintf("S3 feed read (%s)", loadedFeed.GetID()))
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *s3FeedTypeResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var data, state *schemas.S3FeedTypeResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	tflog.Debug(ctx, fmt.Sprintf("updating S3 feed '%s'", data.ID.ValueString()))

	feed, err := createS3ResourceFromData(data)
	if err != nil {
		resp.Diagnostics.AddError("unable to update S3 feed", err.Error())
		return
	}
	feed.ID = state.ID.ValueString()
	// The secret key is write-only: an update that names none keeps the one Octopus holds,
	// as after an import. Octopus refuses a write without a secret key when the feed uses
	// its own credentials, so a named-none update must not clear it.
	if data.SecretKey.IsNull() || strings.TrimSpace(data.SecretKey.ValueString()) == "" {
		feed.SecretKey = &core.SensitiveValue{HasValue: true}
	}

	tflog.Info(ctx, fmt.Sprintf("updating S3 feed (%s)", data.ID))

	client := r.Config.Client
	updatedFeed, err := feeds.Update(client, feed)
	if err != nil {
		resp.Diagnostics.AddError("unable to update S3 feed", err.Error())
		return
	}

	typedUpdatedFeed, err := internal.AsFeed[*feeds.S3Feed](updatedFeed)
	if err != nil {
		resp.Diagnostics.AddError("unable to update S3 feed", err.Error())
		return
	}
	updateDataFromS3Feed(data, feedSpaceID(data.SpaceID, updatedFeed.GetSpaceID()), typedUpdatedFeed)

	tflog.Info(ctx, fmt.Sprintf("S3 feed updated (%s)", data.ID))

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *s3FeedTypeResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var data schemas.S3FeedTypeResourceModel

	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if err := feeds.DeleteByID(r.Config.Client, data.SpaceID.ValueString(), data.ID.ValueString()); err != nil && !errors.IsNotFound(err) {
		resp.Diagnostics.AddError("unable to delete S3 feed", err.Error())
		return
	}
}

func createS3ResourceFromData(data *schemas.S3FeedTypeResourceModel) (*feeds.S3Feed, error) {
	feed, err := feeds.NewS3Feed(data.Name.ValueString(), data.AccessKey.ValueString(), core.NewSensitiveValue(data.SecretKey.ValueString()), data.UseMachineCredentials.ValueBool())
	if err != nil {
		return nil, err
	}

	feed.ID = data.ID.ValueString()

	feed.Username = data.Username.ValueString()
	feed.Password = core.NewSensitiveValue(data.Password.ValueString())
	feed.SpaceID = data.SpaceID.ValueString()

	return feed, nil
}

func updateDataFromS3Feed(data *schemas.S3FeedTypeResourceModel, spaceId string, feed *feeds.S3Feed) {
	data.UseMachineCredentials = types.BoolValue(feed.UseMachineCredentials)
	data.AccessKey = feedOptionalString(data.AccessKey, feed.AccessKey)
	// Octopus only says whether it holds a secret key, so a key removed there is invisible
	// unless the state forgets it and the plan adds it again.
	if feed.SecretKey != nil && !feed.SecretKey.HasValue {
		data.SecretKey = types.StringNull()
	}
	data.Name = types.StringValue(feed.Name)
	data.SpaceID = types.StringValue(spaceId)
	// Octopus has no username for an S3 feed, so there is nothing to compare the configured value with

	data.ID = types.StringValue(feed.ID)
}

func (*s3FeedTypeResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	importFeed(ctx, req, resp)
}
