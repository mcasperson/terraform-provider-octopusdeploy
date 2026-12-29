package octopusdeploy_framework

import (
	"context"
	"fmt"
	"strings"
	"unicode"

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

type npmFeedTypeResource struct {
	*Config
}

func NewNpmFeedResource() resource.Resource {
	return &npmFeedTypeResource{}
}

var (
	_ resource.ResourceWithImportState    = &npmFeedTypeResource{}
	_ resource.ResourceWithValidateConfig = &npmFeedTypeResource{}
)

// ValidateConfig warns about credentials Octopus stores and sends to an npm registry in a shape the registry
// refuses, or corrupts on the wire, so the feed can never download a package.
func (r *npmFeedTypeResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var data schemas.NpmFeedTypeResourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// These have no path, because Terraform would then print the line of the configuration with the credential.
	username, password := strings.TrimSpace(data.Username.ValueString()), strings.TrimSpace(data.Password.ValueString())
	if username != "" {
		if !data.Password.IsUnknown() && (data.Password.IsNull() || password == "") {
			resp.Diagnostics.AddWarning("The username has no password",
				"username is set without a password. Octopus authenticates with the pair as Basic authentication with an "+
					"empty password, so a registry that requires authentication refuses the feed. Set the password, or "+
					"remove the username for a registry served anonymously.")
		}
	} else if value := data.Username.ValueString(); !data.Username.IsNull() && !data.Username.IsUnknown() && value != "" {
		// A password alone is not warned about: Octopus sends it as a Bearer token, which npm registries understand.
		resp.Diagnostics.AddWarning("The username is only white space",
			"username is set to white space, which Octopus ignores when it authenticates: with a password the feed sends the "+
				"password as a Bearer token instead of authenticating with the pair, and without one it reaches the registry "+
				"anonymously. Set a real username, or remove it.")
	}

	for _, credential := range []struct {
		label string
		value types.String
	}{{"username", data.Username}, {"password", data.Password}} {
		if credential.value.IsUnknown() || credential.value.IsNull() {
			continue
		}
		if strings.ContainsFunc(credential.value.ValueString(), func(r rune) bool { return r > unicode.MaxASCII }) {
			resp.Diagnostics.AddWarning("The "+credential.label+" carries characters outside ASCII",
				"Octopus encodes the credentials of the feed as ASCII when it authenticates with the registry, and replaces "+
					"every character it does not know with a question mark, so the registry receives a different credential "+
					"than the one configured.")
		}
	}
}

func (r *npmFeedTypeResource) Metadata(ctx context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = util.GetTypeName("npm_feed")
}

func (r *npmFeedTypeResource) Schema(ctx context.Context, req resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schemas.NpmFeedSchema{}.GetResourceSchema()
}

func (r *npmFeedTypeResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.Config = ResourceConfiguration(req, resp)
}

func (r *npmFeedTypeResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var data *schemas.NpmFeedTypeResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	npmFeed, err := createNpmResourceFromData(data)
	if err != nil {
		resp.Diagnostics.AddError("unable to create npm feed", err.Error())
		return
	}

	tflog.Info(ctx, fmt.Sprintf("creating NPM feed: %s", npmFeed.GetName()))

	client := r.Config.Client
	createdFeed, err := feeds.Add(client, npmFeed)
	if err != nil {
		resp.Diagnostics.AddError("unable to create npm feed", err.Error())
		return
	}

	typedCreatedFeed, err := internal.AsFeed[*feeds.NpmFeed](createdFeed)
	if err != nil {
		resp.Diagnostics.AddError("unable to create npm feed", err.Error())
		return
	}
	updateDataFromNpmFeed(data, feedSpaceID(data.SpaceID, createdFeed.GetSpaceID()), typedCreatedFeed)

	tflog.Info(ctx, fmt.Sprintf("NPM feed created (%s)", data.ID))
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *npmFeedTypeResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var data *schemas.NpmFeedTypeResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	tflog.Info(ctx, fmt.Sprintf("reading NPM feed (%s)", data.ID))

	client := r.Config.Client
	feed, err := feeds.GetByID(client, data.SpaceID.ValueString(), data.ID.ValueString())
	if err != nil {
		if err := errors.ProcessApiErrorV2(ctx, resp, data, err, "npm feed"); err != nil {
			resp.Diagnostics.AddError("unable to load npm feed", err.Error())
		}
		return
	}

	npmFeed, err := internal.AsFeed[*feeds.NpmFeed](feed)
	if err != nil {
		resp.Diagnostics.AddError("unable to load npm feed", err.Error())
		return
	}
	updateDataFromNpmFeed(data, feedSpaceID(data.SpaceID, feed.GetSpaceID()), npmFeed)
	// Octopus only says whether it holds a password, so a password removed there is invisible unless the state forgets it.
	data.Password = feedStoredPassword(data.Password, npmFeed.GetPassword())

	tflog.Info(ctx, fmt.Sprintf("NPM feed read (%s)", npmFeed.GetID()))
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *npmFeedTypeResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var data, state *schemas.NpmFeedTypeResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	tflog.Debug(ctx, fmt.Sprintf("updating npm feed '%s'", data.ID.ValueString()))

	feed, err := createNpmResourceFromData(data)
	if err != nil {
		resp.Diagnostics.AddError("unable to load npm feed", err.Error())
		return
	}
	feed.ID = state.ID.ValueString()
	// The password is write-only: an update that names none keeps the one Octopus holds, as after an import, and one
	// removed from a configuration that the state still names is cleared. The client sends the embedded pair on an
	// update, so both have to be set.
	feed.Password = feedPasswordUpdate(data.Password, state.Password)
	feed.SetPassword(feed.Password)

	tflog.Info(ctx, fmt.Sprintf("updating NPM feed (%s)", data.ID))

	client := r.Config.Client
	updatedFeed, err := feeds.Update(client, feed)
	if err != nil {
		resp.Diagnostics.AddError("unable to update npm feed", err.Error())
		return
	}

	typedUpdatedFeed, err := internal.AsFeed[*feeds.NpmFeed](updatedFeed)
	if err != nil {
		resp.Diagnostics.AddError("unable to update npm feed", err.Error())
		return
	}
	updateDataFromNpmFeed(data, feedSpaceID(data.SpaceID, updatedFeed.GetSpaceID()), typedUpdatedFeed)

	tflog.Info(ctx, fmt.Sprintf("NPM feed updated (%s)", data.ID))

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *npmFeedTypeResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var data schemas.NpmFeedTypeResourceModel

	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if err := feeds.DeleteByID(r.Config.Client, data.SpaceID.ValueString(), data.ID.ValueString()); err != nil && !errors.IsNotFound(err) {
		resp.Diagnostics.AddError("unable to delete npm feed", err.Error())
		return
	}
}

func createNpmResourceFromData(data *schemas.NpmFeedTypeResourceModel) (*feeds.NpmFeed, error) {
	feed, err := feeds.NewNpmFeed(data.Name.ValueString(), data.FeedUri.ValueString())
	if err != nil {
		return nil, err
	}

	feed.ID = data.ID.ValueString()
	feed.DownloadAttempts = int(data.DownloadAttempts.ValueInt64())
	feed.DownloadRetryBackoffSeconds = int(data.DownloadRetryBackoffSeconds.ValueInt64())
	feed.FeedURI = data.FeedUri.ValueString()

	if !data.PackageAcquisitionLocationOptions.IsNull() && !data.PackageAcquisitionLocationOptions.IsUnknown() {
		var packageAcquisitionLocationOptions []string
		for _, element := range data.PackageAcquisitionLocationOptions.Elements() {
			packageAcquisitionLocationOptions = append(packageAcquisitionLocationOptions, element.(types.String).ValueString())
		}
		feed.PackageAcquisitionLocationOptions = packageAcquisitionLocationOptions
	}

	// NpmFeed declares a username and a password that hide those of the embedded
	// feed. The client sends the first pair when it creates a feed and the embedded
	// pair when it updates one, so both have to be set.
	feed.Password = core.NewSensitiveValue(data.Password.ValueString())
	feed.SetPassword(feed.Password)
	feed.SpaceID = data.SpaceID.ValueString()
	feed.Username = data.Username.ValueString()
	feed.SetUsername(feed.Username)

	return feed, nil
}

func updateDataFromNpmFeed(data *schemas.NpmFeedTypeResourceModel, spaceId string, feed *feeds.NpmFeed) {
	data.DownloadAttempts = types.Int64Value(int64(feed.DownloadAttempts))
	data.DownloadRetryBackoffSeconds = types.Int64Value(int64(feed.DownloadRetryBackoffSeconds))
	data.FeedUri = feedOptionalString(data.FeedUri, feed.FeedURI)
	data.Name = types.StringValue(feed.Name)
	data.SpaceID = types.StringValue(spaceId)
	data.Username = feedOptionalString(data.Username, feed.GetUsername())

	if feed.PackageAcquisitionLocationOptions != nil {
		packageAcquisitionLocationOptionsList := make([]attr.Value, len(feed.PackageAcquisitionLocationOptions))
		for i, option := range feed.PackageAcquisitionLocationOptions {
			packageAcquisitionLocationOptionsList[i] = types.StringValue(option)
		}

		var packageAcquisitionLocationOptionsListValue, _ = types.ListValue(types.StringType, packageAcquisitionLocationOptionsList)
		data.PackageAcquisitionLocationOptions = packageAcquisitionLocationOptionsListValue
	}

	data.ID = types.StringValue(feed.ID)
}

func (*npmFeedTypeResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	importFeed(ctx, req, resp)
}
