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
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

type nugetFeedTypeResource struct {
	*Config
}

func NewNugetFeedResource() resource.Resource {
	return &nugetFeedTypeResource{}
}

var (
	_ resource.ResourceWithImportState    = &nugetFeedTypeResource{}
	_ resource.ResourceWithValidateConfig = &nugetFeedTypeResource{}
)

// ValidateConfig warns about credentials Octopus stores but never sends to the NuGet server in the configured
// shape, and refuses the one combination the server always refuses, so the feed cannot be created at all.
func (r *nugetFeedTypeResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var data schemas.NugetFeedTypeResourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	username, password := data.Username, data.Password
	knownUsername, knownPassword := !username.IsNull() && !username.IsUnknown(), !password.IsNull() && !password.IsUnknown()
	trimmedUsername := strings.TrimSpace(username.ValueString())
	blankUsername := knownUsername && username.ValueString() != "" && trimmedUsername == ""
	realUsername := trimmedUsername != ""
	hasPassword := knownPassword && strings.TrimSpace(password.ValueString()) != ""

	// Octopus refuses credentials with an address that is not an HTTP address, whatever the server allows for
	// local or SMB paths, so the credential shapes below do not matter once this fires.
	uri := data.FeedUri
	if !uri.IsNull() && !uri.IsUnknown() {
		value := uri.ValueString()
		if !strings.HasPrefix(strings.ToLower(value), "http://") && !strings.HasPrefix(strings.ToLower(value), "https://") {
			if (knownUsername && username.ValueString() != "") || (knownPassword && password.ValueString() != "") {
				resp.Diagnostics.AddError("Credentials need an HTTP feed address",
					"The feed address does not start with http:// or https://, so Octopus treats it as a local or SMB path, and Octopus refuses a local or SMB path that carries a username or a password. Use an HTTP address, or remove the credentials.")
				return
			}
		}
	}

	// These have no path, because Terraform would then print the line of the configuration with the credential.
	switch {
	case blankUsername:
		resp.Diagnostics.AddWarning("The username is only white space",
			"username is set to white space, which Octopus ignores when it authenticates: with a password the feed authenticates with the credentials of the account the server runs as instead of the pair, and the configured password is never sent. Set a real username, or remove both.")
	case hasPassword && !username.IsUnknown() && !realUsername:
		resp.Diagnostics.AddWarning("The password has no username",
			"password is set without a username. Octopus authenticates with the credentials of the account the server runs as and never sends the password, so a feed that requires authentication refuses it. Set the username, or remove the password for a feed served anonymously.")
	case realUsername && !password.IsUnknown() && !hasPassword:
		resp.Diagnostics.AddWarning("The username has no password",
			"username is set without a password. Octopus authenticates with the pair as Basic authentication with an empty password, so a server that requires authentication refuses the feed. Set the password, or remove the username for a feed served anonymously.")
	}
}

func (r *nugetFeedTypeResource) Metadata(ctx context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = util.GetTypeName("nuget_feed")
}

func (r *nugetFeedTypeResource) Schema(ctx context.Context, req resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schemas.NugetFeedSchema{}.GetResourceSchema()
}

func (r *nugetFeedTypeResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.Config = ResourceConfiguration(req, resp)
}

func (r *nugetFeedTypeResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var data *schemas.NugetFeedTypeResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	nugetFeed, err := createNugetResourceFromData(data)
	if err != nil {
		resp.Diagnostics.AddError("unable to create nuget feed", err.Error())
		return
	}

	tflog.Info(ctx, fmt.Sprintf("creating Nuget feed: %s", nugetFeed.GetName()))

	client := r.Config.Client
	createdFeed, err := feeds.Add(client, nugetFeed)
	if err != nil {
		resp.Diagnostics.AddError("unable to create nuget feed", err.Error())
		return
	}

	typedCreatedFeed, err := internal.AsFeed[*feeds.NuGetFeed](createdFeed)
	if err != nil {
		resp.Diagnostics.AddError("unable to create nuget feed", err.Error())
		return
	}
	updateDataFromNugetFeed(data, feedSpaceID(data.SpaceID, createdFeed.GetSpaceID()), typedCreatedFeed)

	data.ID = types.StringValue(createdFeed.GetID())

	tflog.Info(ctx, fmt.Sprintf("Nuget feed created (%s)", data.ID))
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *nugetFeedTypeResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var data *schemas.NugetFeedTypeResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	tflog.Info(ctx, fmt.Sprintf("reading Nuget feed (%s)", data.ID))

	client := r.Config.Client
	feed, err := feeds.GetByID(client, data.SpaceID.ValueString(), data.ID.ValueString())
	if err != nil {
		if err := errors.ProcessApiErrorV2(ctx, resp, data, err, "nuget feed"); err != nil {
			resp.Diagnostics.AddError("unable to load nuget feed", err.Error())
		}
		return
	}

	nugetFeed, err := internal.AsFeed[*feeds.NuGetFeed](feed)
	if err != nil {
		resp.Diagnostics.AddError("unable to load nuget feed", err.Error())
		return
	}
	updateDataFromNugetFeed(data, feedSpaceID(data.SpaceID, feed.GetSpaceID()), nugetFeed)
	// Octopus only says whether it holds a password, so a password removed there is invisible unless the state forgets it.
	data.Password = feedStoredPassword(data.Password, nugetFeed.GetPassword())

	tflog.Info(ctx, fmt.Sprintf("Nuget feed read (%s)", nugetFeed.GetID()))
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *nugetFeedTypeResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var data, state *schemas.NugetFeedTypeResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	tflog.Debug(ctx, fmt.Sprintf("updating nuget feed '%s'", data.ID.ValueString()))

	feed, err := createNugetResourceFromData(data)
	if err != nil {
		resp.Diagnostics.AddError("unable to load nuget feed", err.Error())
		return
	}
	feed.ID = state.ID.ValueString()
	// The password is write-only: an update that names none keeps the one Octopus holds, as after an import, and one
	// removed from a configuration that the state still names is cleared.
	feed.Password = feedPasswordUpdate(data.Password, state.Password)

	tflog.Info(ctx, fmt.Sprintf("updating Nuget feed (%s)", data.ID))

	client := r.Config.Client
	updatedFeed, err := feeds.Update(client, feed)
	if err != nil {
		resp.Diagnostics.AddError("unable to update nuget feed", err.Error())
		return
	}

	typedUpdatedFeed, err := internal.AsFeed[*feeds.NuGetFeed](updatedFeed)
	if err != nil {
		resp.Diagnostics.AddError("unable to update nuget feed", err.Error())
		return
	}
	updateDataFromNugetFeed(data, feedSpaceID(data.SpaceID, updatedFeed.GetSpaceID()), typedUpdatedFeed)

	tflog.Info(ctx, fmt.Sprintf("Nuget feed updated (%s)", data.ID))

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *nugetFeedTypeResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var data schemas.NugetFeedTypeResourceModel

	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if err := feeds.DeleteByID(r.Config.Client, data.SpaceID.ValueString(), data.ID.ValueString()); err != nil && !errors.IsNotFound(err) {
		resp.Diagnostics.AddError("unable to delete nuget feed", err.Error())
		return
	}
}

func createNugetResourceFromData(data *schemas.NugetFeedTypeResourceModel) (*feeds.NuGetFeed, error) {
	feed, err := feeds.NewNuGetFeed(data.Name.ValueString(), data.FeedUri.ValueString())
	if err != nil {
		return nil, err
	}

	feed.ID = data.ID.ValueString()
	feed.DownloadAttempts = int(data.DownloadAttempts.ValueInt64())
	feed.DownloadRetryBackoffSeconds = int(data.DownloadRetryBackoffSeconds.ValueInt64())
	feed.EnhancedMode = data.IsEnhancedMode.ValueBool()

	if !data.PackageAcquisitionLocationOptions.IsNull() && !data.PackageAcquisitionLocationOptions.IsUnknown() {
		var packageAcquisitionLocationOptions []string
		for _, element := range data.PackageAcquisitionLocationOptions.Elements() {
			packageAcquisitionLocationOptions = append(packageAcquisitionLocationOptions, element.(types.String).ValueString())
		}
		feed.PackageAcquisitionLocationOptions = packageAcquisitionLocationOptions
	}
	feed.Password = core.NewSensitiveValue(data.Password.ValueString())
	feed.SpaceID = data.SpaceID.ValueString()
	feed.Username = data.Username.ValueString()

	return feed, nil
}

func updateDataFromNugetFeed(data *schemas.NugetFeedTypeResourceModel, spaceId string, feed *feeds.NuGetFeed) {
	data.DownloadAttempts = types.Int64Value(int64(feed.DownloadAttempts))
	data.DownloadRetryBackoffSeconds = types.Int64Value(int64(feed.DownloadRetryBackoffSeconds))
	data.FeedUri = feedOptionalString(data.FeedUri, feed.FeedURI)
	data.Name = types.StringValue(feed.Name)
	data.SpaceID = types.StringValue(spaceId)
	data.Username = feedOptionalString(data.Username, feed.Username)
	data.IsEnhancedMode = types.BoolValue(feed.EnhancedMode)

	packageAcquisitionLocationOptionsList := make([]attr.Value, len(feed.PackageAcquisitionLocationOptions))
	for i, option := range feed.PackageAcquisitionLocationOptions {
		packageAcquisitionLocationOptionsList[i] = types.StringValue(option)
	}

	var packageAcquisitionLocationOptionsListValue, _ = types.ListValue(types.StringType, packageAcquisitionLocationOptionsList)
	data.PackageAcquisitionLocationOptions = packageAcquisitionLocationOptionsListValue
	data.ID = types.StringValue(feed.GetID())
}

func (*nugetFeedTypeResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	importFeed(ctx, req, resp)
}
