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

type githubRepositoryFeedTypeResource struct {
	*Config
}

func NewGitHubRepositoryFeedResource() resource.Resource {
	return &githubRepositoryFeedTypeResource{}
}

var (
	_ resource.ResourceWithImportState    = &githubRepositoryFeedTypeResource{}
	_ resource.ResourceWithValidateConfig = &githubRepositoryFeedTypeResource{}
)

// ValidateConfig warns about credentials Octopus stores and sends to GitHub in a shape it refuses, or corrupts on the
// wire, so the feed can never download a package.
func (r *githubRepositoryFeedTypeResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var data schemas.GitHubRepositoryFeedTypeResourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// These have no path, because Terraform would then print the line of the configuration with the credential.
	if !data.Username.IsUnknown() && !data.Password.IsUnknown() &&
		strings.TrimSpace(data.Username.ValueString()) != "" &&
		(data.Password.IsNull() || strings.TrimSpace(data.Password.ValueString()) == "") {
		resp.Diagnostics.AddWarning("The username has no password",
			"username is set without a password. Octopus authenticates with it as Basic authentication with an empty "+
				"password, which GitHub refuses, so the feed never downloads a package. Set the password, or remove the "+
				"username for a repository GitHub serves anonymously.")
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
				"Octopus encodes the credentials of the feed as ASCII when it authenticates with GitHub, and replaces "+
					"every character it does not know with a question mark, so GitHub receives a different credential "+
					"than the one configured.")
		}
	}
}

func (r *githubRepositoryFeedTypeResource) Metadata(ctx context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = util.GetTypeName("github_repository_feed")
}

func (r *githubRepositoryFeedTypeResource) Schema(ctx context.Context, req resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schemas.GitHubRepositoryFeedSchema{}.GetResourceSchema()
}

func (r *githubRepositoryFeedTypeResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.Config = ResourceConfiguration(req, resp)
}

func (r *githubRepositoryFeedTypeResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var data *schemas.GitHubRepositoryFeedTypeResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	githubRepositoryFeed, err := createGitHubRepositoryResourceFromData(data)
	if err != nil {
		resp.Diagnostics.AddError("unable to create github repository feed", err.Error())
		return
	}

	tflog.Info(ctx, fmt.Sprintf("creating GitHub Repository feed: %s", githubRepositoryFeed.GetName()))

	client := r.Config.Client
	createdFeed, err := feeds.Add(client, githubRepositoryFeed)
	if err != nil {
		resp.Diagnostics.AddError("unable to create github repository feed", err.Error())
		return
	}

	typedCreatedFeed, err := internal.AsFeed[*feeds.GitHubRepositoryFeed](createdFeed)
	if err != nil {
		resp.Diagnostics.AddError("unable to create github repository feed", err.Error())
		return
	}
	updateDataFromGitHubRepositoryFeed(data, feedSpaceID(data.SpaceID, createdFeed.GetSpaceID()), typedCreatedFeed)

	data.ID = types.StringValue(createdFeed.GetID())

	tflog.Info(ctx, fmt.Sprintf("GitHub Repository feed created (%s)", data.ID))
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *githubRepositoryFeedTypeResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var data *schemas.GitHubRepositoryFeedTypeResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	tflog.Info(ctx, fmt.Sprintf("reading GitHub Repository feed (%s)", data.ID))

	client := r.Config.Client
	feed, err := feeds.GetByID(client, data.SpaceID.ValueString(), data.ID.ValueString())
	if err != nil {
		if err := errors.ProcessApiErrorV2(ctx, resp, data, err, "github repository feed"); err != nil {
			resp.Diagnostics.AddError("unable to load github repository feed", err.Error())
		}
		return
	}

	githubRepositoryFeed, err := internal.AsFeed[*feeds.GitHubRepositoryFeed](feed)
	if err != nil {
		resp.Diagnostics.AddError("unable to load github repository feed", err.Error())
		return
	}
	updateDataFromGitHubRepositoryFeed(data, feedSpaceID(data.SpaceID, feed.GetSpaceID()), githubRepositoryFeed)
	// Octopus only says whether it holds a password, so a password removed there is invisible unless the state forgets it.
	data.Password = feedStoredPassword(data.Password, githubRepositoryFeed.Password)

	tflog.Info(ctx, fmt.Sprintf("GitHub Repository feed read (%s)", githubRepositoryFeed.GetID()))
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *githubRepositoryFeedTypeResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var data, state *schemas.GitHubRepositoryFeedTypeResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	tflog.Debug(ctx, fmt.Sprintf("updating github repository feed '%s'", data.ID.ValueString()))

	feed, err := createGitHubRepositoryResourceFromData(data)
	if err != nil {
		resp.Diagnostics.AddError("unable to load github repository feed", err.Error())
		return
	}
	feed.ID = state.ID.ValueString()
	// The password is write-only: an update that names none keeps the one Octopus holds, as after an import, and one
	// removed from a configuration that the state still names is cleared.
	feed.Password = feedPasswordUpdate(data.Password, state.Password)

	tflog.Info(ctx, fmt.Sprintf("updating GitHub Repository feed (%s)", data.ID))

	client := r.Config.Client
	updatedFeed, err := feeds.Update(client, feed)
	if err != nil {
		resp.Diagnostics.AddError("unable to update github repository feed", err.Error())
		return
	}

	typedUpdatedFeed, err := internal.AsFeed[*feeds.GitHubRepositoryFeed](updatedFeed)
	if err != nil {
		resp.Diagnostics.AddError("unable to update github repository feed", err.Error())
		return
	}
	updateDataFromGitHubRepositoryFeed(data, feedSpaceID(data.SpaceID, updatedFeed.GetSpaceID()), typedUpdatedFeed)

	tflog.Info(ctx, fmt.Sprintf("GitHub Repository feed updated (%s)", data.ID))

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *githubRepositoryFeedTypeResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var data schemas.GitHubRepositoryFeedTypeResourceModel

	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if err := feeds.DeleteByID(r.Config.Client, data.SpaceID.ValueString(), data.ID.ValueString()); err != nil && !errors.IsNotFound(err) {
		resp.Diagnostics.AddError("unable to delete github repository feed", err.Error())
		return
	}
}

func createGitHubRepositoryResourceFromData(data *schemas.GitHubRepositoryFeedTypeResourceModel) (*feeds.GitHubRepositoryFeed, error) {
	feed, err := feeds.NewGitHubRepositoryFeed(data.Name.ValueString())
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

func updateDataFromGitHubRepositoryFeed(data *schemas.GitHubRepositoryFeedTypeResourceModel, spaceId string, feed *feeds.GitHubRepositoryFeed) {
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
	data.ID = types.StringValue(feed.GetID())
}

func (*githubRepositoryFeedTypeResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	importFeed(ctx, req, resp)
}
