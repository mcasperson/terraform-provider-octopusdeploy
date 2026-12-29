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

type mavenFeedTypeResource struct {
	*Config
}

func NewMavenFeedResource() resource.Resource {
	return &mavenFeedTypeResource{}
}

var (
	_ resource.ResourceWithImportState    = &mavenFeedTypeResource{}
	_ resource.ResourceWithValidateConfig = &mavenFeedTypeResource{}
)

// ValidateConfig warns about credentials Octopus stores and sends to a Maven repository in a shape it refuses, or
// corrupts on the wire, so the feed can never download a package.
func (r *mavenFeedTypeResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var data schemas.MavenFeedTypeResourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// These have no path, because Terraform would then print the line of the configuration with the credential.
	username, password := strings.TrimSpace(data.Username.ValueString()), strings.TrimSpace(data.Password.ValueString())
	if username != "" && !data.Password.IsUnknown() && (data.Password.IsNull() || password == "") {
		resp.Diagnostics.AddWarning("The username has no password",
			"username is set without a password. Octopus authenticates with the pair as Basic authentication with an "+
				"empty password, so a repository that requires authentication refuses the feed. Set the password, or "+
				"remove the username for a repository served anonymously.")
	}
	if password != "" && !data.Username.IsUnknown() && (data.Username.IsNull() || username == "") {
		resp.Diagnostics.AddWarning("The password has no username",
			"password is set without a username. Octopus authenticates with Basic authentication only when the feed "+
				"has a username, so this password is never sent: the feed reaches the repository anonymously, or - "+
				"with a whitespace-only username - with an \"Authorization: Token\" header that Maven repositories do "+
				"not understand. Set a username, or remove the password.")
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
				"Octopus encodes the credentials of the feed as ASCII when it authenticates with the repository, and replaces "+
					"every character it does not know with a question mark, so the repository receives a different credential "+
					"than the one configured.")
		}
	}
}

func (r *mavenFeedTypeResource) Metadata(ctx context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = util.GetTypeName("maven_feed")
}

func (r *mavenFeedTypeResource) Schema(ctx context.Context, req resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schemas.MavenFeedSchema{}.GetResourceSchema()
}

func (r *mavenFeedTypeResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.Config = ResourceConfiguration(req, resp)
}

func (r *mavenFeedTypeResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var data *schemas.MavenFeedTypeResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	mavenFeed, err := createMavenResourceFromData(data)
	if err != nil {
		resp.Diagnostics.AddError("unable to create maven feed", err.Error())
		return
	}

	tflog.Info(ctx, fmt.Sprintf("creating Maven feed: %s", mavenFeed.GetName()))

	client := r.Config.Client
	createdFeed, err := feeds.Add(client, mavenFeed)
	if err != nil {
		resp.Diagnostics.AddError("unable to create maven feed", err.Error())
		return
	}

	typedCreatedFeed, err := internal.AsFeed[*feeds.MavenFeed](createdFeed)
	if err != nil {
		resp.Diagnostics.AddError("unable to create maven feed", err.Error())
		return
	}
	updateDataFromMavenFeed(data, feedSpaceID(data.SpaceID, createdFeed.GetSpaceID()), typedCreatedFeed)

	tflog.Info(ctx, fmt.Sprintf("Maven feed created (%s)", data.ID))
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *mavenFeedTypeResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var data *schemas.MavenFeedTypeResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	tflog.Info(ctx, fmt.Sprintf("reading Maven feed (%s)", data.ID))

	client := r.Config.Client
	feed, err := feeds.GetByID(client, data.SpaceID.ValueString(), data.ID.ValueString())
	if err != nil {
		if err := errors.ProcessApiErrorV2(ctx, resp, data, err, "maven feed"); err != nil {
			resp.Diagnostics.AddError("unable to load maven feed", err.Error())
		}
		return
	}

	mavenFeed, err := internal.AsFeed[*feeds.MavenFeed](feed)
	if err != nil {
		resp.Diagnostics.AddError("unable to load maven feed", err.Error())
		return
	}
	updateDataFromMavenFeed(data, feedSpaceID(data.SpaceID, feed.GetSpaceID()), mavenFeed)
	// Octopus only says whether it holds a password, so a password removed there is invisible unless the state forgets it.
	data.Password = feedStoredPassword(data.Password, mavenFeed.Password)

	tflog.Info(ctx, fmt.Sprintf("Maven feed read (%s)", mavenFeed.GetID()))
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *mavenFeedTypeResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var data, state *schemas.MavenFeedTypeResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	tflog.Debug(ctx, fmt.Sprintf("updating maven feed '%s'", data.ID.ValueString()))

	feed, err := createMavenResourceFromData(data)
	if err != nil {
		resp.Diagnostics.AddError("unable to load maven feed", err.Error())
		return
	}
	feed.ID = state.ID.ValueString()
	// The password is write-only: an update that names none keeps the one Octopus holds, as after an import, and one
	// removed from a configuration that the state still names is cleared.
	feed.Password = feedPasswordUpdate(data.Password, state.Password)

	tflog.Info(ctx, fmt.Sprintf("updating Maven feed (%s)", data.ID))

	client := r.Config.Client
	updatedFeed, err := feeds.Update(client, feed)
	if err != nil {
		resp.Diagnostics.AddError("unable to update maven feed", err.Error())
		return
	}

	typedUpdatedFeed, err := internal.AsFeed[*feeds.MavenFeed](updatedFeed)
	if err != nil {
		resp.Diagnostics.AddError("unable to update maven feed", err.Error())
		return
	}
	updateDataFromMavenFeed(data, feedSpaceID(data.SpaceID, updatedFeed.GetSpaceID()), typedUpdatedFeed)

	tflog.Info(ctx, fmt.Sprintf("Maven feed updated (%s)", data.ID))

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *mavenFeedTypeResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var data schemas.MavenFeedTypeResourceModel

	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if err := feeds.DeleteByID(r.Config.Client, data.SpaceID.ValueString(), data.ID.ValueString()); err != nil && !errors.IsNotFound(err) {
		resp.Diagnostics.AddError("unable to delete maven feed", err.Error())
		return
	}
}

func createMavenResourceFromData(data *schemas.MavenFeedTypeResourceModel) (*feeds.MavenFeed, error) {
	feed, err := feeds.NewMavenFeed(data.Name.ValueString())
	if err != nil {
		return nil, err
	}

	feed.ID = data.ID.ValueString()
	feed.DownloadAttempts = int(data.DownloadAttempts.ValueInt64())
	feed.DownloadRetryBackoffSeconds = int(data.DownloadRetryBackoffSeconds.ValueInt64())
	feed.FeedURI = data.FeedUri.ValueString()

	var packageAcquisitionLocationOptions []string
	for _, element := range data.PackageAcquisitionLocationOptions.Elements() {
		packageAcquisitionLocationOptions = append(packageAcquisitionLocationOptions, element.(types.String).ValueString())
	}

	feed.PackageAcquisitionLocationOptions = packageAcquisitionLocationOptions
	feed.Password = core.NewSensitiveValue(data.Password.ValueString())
	feed.SpaceID = data.SpaceID.ValueString()
	feed.Username = data.Username.ValueString()

	return feed, nil
}

func updateDataFromMavenFeed(data *schemas.MavenFeedTypeResourceModel, spaceId string, feed *feeds.MavenFeed) {
	data.DownloadAttempts = types.Int64Value(int64(feed.DownloadAttempts))
	data.DownloadRetryBackoffSeconds = types.Int64Value(int64(feed.DownloadRetryBackoffSeconds))
	data.FeedUri = feedOptionalString(data.FeedUri, feed.FeedURI)
	data.Name = types.StringValue(feed.Name)
	data.SpaceID = types.StringValue(spaceId)
	data.Username = feedOptionalString(data.Username, feed.Username)

	packageAcquisitionLocationOptionsList := make([]attr.Value, len(feed.PackageAcquisitionLocationOptions))
	for i, option := range feed.PackageAcquisitionLocationOptions {
		packageAcquisitionLocationOptionsList[i] = types.StringValue(option)
	}

	var packageAcquisitionLocationOptionsListValue, _ = types.ListValue(types.StringType, packageAcquisitionLocationOptionsList)
	data.PackageAcquisitionLocationOptions = packageAcquisitionLocationOptionsListValue
	data.ID = types.StringValue(feed.ID)
}

func (*mavenFeedTypeResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	importFeed(ctx, req, resp)
}
