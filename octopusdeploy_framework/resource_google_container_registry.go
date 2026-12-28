package octopusdeploy_framework

import (
	"context"
	"fmt"
	"strings"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/core"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/feeds"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/newclient"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal/errors"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

const googleContainerRegistryFeedTemplate = "/api/{spaceId}/feeds{/id}"

type googleContainerRegistryFeedTypeResource struct {
	*Config
}

func NewGoogleContainerRegistryFeedResource() resource.Resource {
	return &googleContainerRegistryFeedTypeResource{}
}

var (
	_ resource.ResourceWithImportState    = &googleContainerRegistryFeedTypeResource{}
	_ resource.ResourceWithModifyPlan     = &googleContainerRegistryFeedTypeResource{}
	_ resource.ResourceWithValidateConfig = &googleContainerRegistryFeedTypeResource{}
)

func (r *googleContainerRegistryFeedTypeResource) Metadata(ctx context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = util.GetTypeName("google_container_registry")
}

func (r *googleContainerRegistryFeedTypeResource) Schema(ctx context.Context, req resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schemas.GoogleContainerRegistryFeedSchema{}.GetResourceSchema()
}

func (r *googleContainerRegistryFeedTypeResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.Config = ResourceConfiguration(req, resp)
}

// ValidateConfig checks the credentials. Octopus authenticates a Google Container Registry with the username and the
// password whenever the feed has a username, and with OpenID Connect otherwise, also for a feed without any credential:
// it stores an empty OIDC block for one, and every download of it then fails.
func (r *googleContainerRegistryFeedTypeResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var username, password, feedURI, registryPath, apiVersion types.String
	var oidc types.Object
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("username"), &username)...)
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("password"), &password)...)
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("feed_uri"), &feedURI)...)
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("registry_path"), &registryPath)...)
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("api_version"), &apiVersion)...)
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("oidc_authentication"), &oidc)...)
	if resp.Diagnostics.HasError() || username.IsUnknown() {
		return
	}

	// The URL warnings the Docker feed carries, because a deployment pulls from the same addresses.
	if !feedURI.IsUnknown() {
		if urlPath := schemas.ContainerRegistryURLPath(feedURI); urlPath != "" {
			version := urlPath[strings.LastIndex(urlPath, "/")+1:]
			if configured := apiVersion.ValueString(); (version == "v1" || version == "v2") && (configured == "v1" || configured == "v2") && configured != version {
				resp.Diagnostics.AddAttributeWarning(path.Root("feed_uri"), "The URL has another API version",
					fmt.Sprintf("feed_uri ends in /%s and api_version is %s. Octopus then adds the version to the URL again, and the registry does not know that address. Leave the version out of feed_uri.", version, configured))
			}
			if registryPath.IsNull() || registryPath.ValueString() == "" {
				resp.Diagnostics.AddAttributeWarning(path.Root("feed_uri"), "Deployments pull the images from this URL with its path",
					fmt.Sprintf("feed_uri has the path /%s, so a deployment pulls <host>/%s/<package>:<version>, which is rarely the name of the image. "+
						"Leave out /v1 or /v2, because Octopus adds them. When the registry needs the path, set registry_path to what is in front of the package in a docker pull command, such as gcr.io/example-project.", urlPath, urlPath))
			}
		}
	}

	// None of these has the path of a credential, because Terraform would then print that line of the configuration.
	if !username.IsNull() {
		if password.IsNull() {
			resp.Diagnostics.AddError("The username has no password",
				"password is required when username is set. A Google Container Registry authenticates with a user name and a "+
					"password, such as the _json_key user and a service account key, or with oidc_authentication.")
		}
		return
	}
	if oidc.IsUnknown() {
		return
	}
	if !password.IsNull() && !password.IsUnknown() {
		if !oidc.IsNull() {
			resp.Diagnostics.AddError("The password and oidc_authentication are not combined",
				"Octopus authenticates a Google Container Registry with the password whenever it has one, and drops the "+
					"oidc_authentication block, so this configuration can never converge. Remove the password, or set a username.")
			return
		}
		resp.Diagnostics.AddError("The password has no username",
			"username is required when password is set. Octopus sends the password with the user name when it looks up versions "+
				"and when it authenticates a deployment, such as the _json_key user and a service account key, or use oidc_authentication.")
		return
	}
	if oidc.IsNull() {
		if password.IsUnknown() {
			// The apply knows the password, and reports a missing one then.
			return
		}
		resp.Diagnostics.AddWarning("Octopus cannot use a Google Container Registry without credentials",
			"The feed has no username, no password and no oidc_authentication. Octopus then stores an empty OpenID Connect "+
				"block, so every download fails with \"Oidc Auth Details are missing\". Set the credentials, or use "+
				"octopusdeploy_docker_container_registry for a registry that allows anonymous pulls.")
		return
	}

	// Octopus stores the audience and the subject keys as it receives them, except for texts that look like a date,
	// which it answers in another form.
	audience, _ := oidc.Attributes()["audience"].(types.String)
	if !audience.IsUnknown() {
		if text := audience.ValueString(); strings.TrimSpace(text) == "" {
			resp.Diagnostics.AddAttributeWarning(path.Root("oidc_authentication.audience"), "The feed can never download an image",
				"Octopus exchanges the OIDC token for a Google access token at deployment time, and that exchange needs an "+
					"audience. Set audience, such as the one of the workload identity provider this Octopus instance uses.")
		} else if internal.OctopusDate.MatchString(text) {
			resp.Diagnostics.AddAttributeError(path.Root("oidc_authentication.audience"), "The audience looks like a date",
				fmt.Sprintf("Octopus stores a text such as %q in another form, for example 01/01/2024 00:00:00, so the apply "+
					"ends with an inconsistent result. Write the audience in another way.", text))
		}
	}

	var invalidKeys []string
	if subjectKeys, ok := oidc.Attributes()["subject_keys"].(types.List); ok && !subjectKeys.IsUnknown() {
		var elements []types.String
		if !subjectKeys.ElementsAs(ctx, &elements, false).HasError() {
			for _, element := range elements {
				if element.IsUnknown() || element.IsNull() {
					continue
				}
				if text := element.ValueString(); internal.OctopusDate.MatchString(text) {
					// The write stores the rewritten text, so the apply would end with an inconsistent result.
					resp.Diagnostics.AddAttributeError(path.Root("oidc_authentication.subject_keys"), "A subject key looks like a date",
						fmt.Sprintf("Octopus stores a text such as %q in another form, for example 01/01/2024 00:00:00, so the plan "+
							"never matches what it holds. Write the key in another way.", text))
				} else if text != "space" && text != "feed" {
					invalidKeys = append(invalidKeys, text)
				}
			}
		}
	}
	if len(invalidKeys) > 0 {
		resp.Diagnostics.AddAttributeWarning(path.Root("oidc_authentication.subject_keys"), "Some subject keys are not used",
			fmt.Sprintf("Octopus only uses the subject keys space and feed, and ignores %s. A list without a valid key uses both defaults.",
				strings.Join(invalidKeys, ", ")))
	}
}

// ModifyPlan warns about an update that would use a password only Octopus knows for something else. The update refuses
// it. An error here would also block a destroy, which starts with a normal plan.
func (r *googleContainerRegistryFeedTypeResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.State.Raw.IsNull() || req.Plan.Raw.IsNull() || r.Config == nil {
		return
	}

	var plan, state *schemas.GoogleContainerRegistryFeedTypeResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	// A replacement is planned again as a new feed, with the configured password.
	if resp.Diagnostics.HasError() || !strings.EqualFold(plan.SpaceID.ValueString(), state.SpaceID.ValueString()) {
		return
	}
	// The update reports a feed that can't be read.
	if problem, err := r.passwordProblem(plan, state); err == nil && problem != "" {
		resp.Diagnostics.AddWarning("The apply is going to refuse this change", problem)
	}
}

// passwordProblem says why an update must not keep the password that Octopus holds. Neither the plan nor the state has
// it after an import, when the configuration leaves it out or ignores changes to it.
func (r *googleContainerRegistryFeedTypeResource) passwordProblem(plan, state *schemas.GoogleContainerRegistryFeedTypeResourceModel) (string, error) {
	changed := googleContainerRegistryPasswordMove(plan, state)
	if changed == "" {
		return "", nil
	}

	feed, err := newclient.GetByID[feeds.FeedResource](r.Config.Client, googleContainerRegistryFeedTemplate, state.SpaceID.ValueString(), state.ID.ValueString())
	if err != nil {
		return "", err
	}
	if password := feed.GetPassword(); password == nil || !password.HasValue {
		return "", nil
	}
	return fmt.Sprintf("Octopus holds a password for the feed %s that Terraform does not know, and would use it with the new %s. "+
		"Set password, and remove it from ignore_changes, for this change.", state.ID.ValueString(), changed), nil
}

// googleContainerRegistryPasswordMove names the attribute that would give an unknown password to another server or user.
func googleContainerRegistryPasswordMove(plan, state *schemas.GoogleContainerRegistryFeedTypeResourceModel) string {
	if !plan.Password.IsNull() || !state.Password.IsNull() || plan.Username.IsNull() {
		return ""
	}
	switch {
	case !plan.Username.IsUnknown() && strings.TrimSpace(plan.Username.ValueString()) != strings.TrimSpace(state.Username.ValueString()):
		return "username"
	case plan.FeedUri.IsUnknown() || plan.RegistryPath.IsUnknown():
		// The update checks this again.
		return ""
	case !isSameFeedServer(plan.FeedUri.ValueString(), state.FeedUri.ValueString()):
		return "feed_uri"
	case !isSameFeedServer(containerRegistryPullAddress(plan.RegistryPath, plan.FeedUri), containerRegistryPullAddress(state.RegistryPath, state.FeedUri)):
		return "registry_path"
	}
	return ""
}

func (r *googleContainerRegistryFeedTypeResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var data *schemas.GoogleContainerRegistryFeedTypeResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	feed, err := createContainerRegistryFeedResourceFromGoogleData(data)
	if err != nil {
		resp.Diagnostics.AddError("unable to create Google Container Registry feed", err.Error())
		return
	}

	tflog.Info(ctx, fmt.Sprintf("creating Google Container Registry feed: %s", feed.GetName()))

	// feeds.Add runs the answer through the typed client, which refuses a feed whose credentials do not pair a
	// username with a password, and that left such a feed in Octopus without it being in the state.
	createdFeed, err := newclient.Add[feeds.FeedResource](r.Config.Client, googleContainerRegistryFeedTemplate, data.SpaceID.ValueString(), feed)
	if err != nil {
		resp.Diagnostics.AddError("unable to create Google Container Registry feed", err.Error())
		return
	}
	updateGoogleDataFromGoogleContainerRegistryFeed(data, createdFeed)

	tflog.Info(ctx, fmt.Sprintf("Google Container Registry feed created (%s)", data.ID))
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *googleContainerRegistryFeedTypeResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var data *schemas.GoogleContainerRegistryFeedTypeResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	tflog.Info(ctx, fmt.Sprintf("reading Google Container Registry feed (%s)", data.ID))

	// feeds.GetByID fails for a feed with a username and no password, and that blocked every plan, import and
	// destroy of such a feed.
	feed, err := newclient.GetByID[feeds.FeedResource](r.Config.Client, googleContainerRegistryFeedTemplate, data.SpaceID.ValueString(), data.ID.ValueString())
	if err != nil {
		if err := errors.ProcessApiErrorV2(ctx, resp, data, err, "google container registry feed"); err != nil {
			resp.Diagnostics.AddError("unable to load Google Container Registry feed", err.Error())
		}
		return
	}
	switch feed.GetFeedType() {
	case feeds.FeedTypeGoogleContainerRegistry:
	case feeds.FeedTypeDocker:
		// Old versions of the provider and the server stored these registries as Docker feeds.
		resp.Diagnostics.AddWarning("This resource will be updated from a Docker Feed to a GCR feed on it's next update", "This Google Container Registry feed has been created as a docker container. This issue was resolved with https://github.com/OctopusDeploy/terraform-provider-octopusdeploy/issues/39. On the next update this resource will be updated to an Google Container Registry feed type.")
	default:
		resp.Diagnostics.AddError("unable to load Google Container Registry feed",
			fmt.Sprintf("feed %s is a %s feed, which this resource cannot manage", feed.GetID(), feed.GetFeedType()))
		return
	}

	data.Password = feedStoredPassword(data.Password, feed.GetPassword())
	if feed.Username != "" {
		if strings.TrimSpace(feed.Username) != feed.Username && data.Username.ValueString() == feed.Username {
			// An old version of the provider sent the white space. The registry refuses such a username, and this makes
			// the plan write it again.
			data.Username = types.StringNull()
			feed.Username = ""
		}
	}
	updateGoogleDataFromGoogleContainerRegistryFeed(data, feed)

	tflog.Info(ctx, fmt.Sprintf("Google Container Registry feed read (%s)", feed.GetID()))
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *googleContainerRegistryFeedTypeResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var data, state *schemas.GoogleContainerRegistryFeedTypeResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	tflog.Debug(ctx, fmt.Sprintf("updating Google Container Registry feed '%s'", data.ID.ValueString()))

	// The addresses and the username can be unknown while planning.
	if problem, err := r.passwordProblem(data, state); err != nil {
		resp.Diagnostics.AddError("unable to load Google Container Registry feed", err.Error())
	} else if problem != "" {
		resp.Diagnostics.AddError("The registry has a password that the plan does not name", problem)
		return
	}

	feed, err := createContainerRegistryFeedResourceFromGoogleData(data)
	if err != nil {
		resp.Diagnostics.AddError("unable to update Google Container Registry feed", err.Error())
		return
	}
	feed.ID = state.ID.ValueString()

	if err := r.ensureFeedIsGCR(ctx, feed, data.SpaceID.ValueString()); err != nil {
		resp.Diagnostics.AddError("unable to update Google Container Registry feed", err.Error())
		return
	}

	tflog.Info(ctx, fmt.Sprintf("updating Google Container Registry feed (%s)", data.ID))

	update := func() (*feeds.FeedResource, error) {
		return newclient.Update[feeds.FeedResource](r.Config.Client, googleContainerRegistryFeedTemplate, data.SpaceID.ValueString(), feed.ID, feed)
	}
	updatedFeed, err := update()
	if err == nil && feed.APIVersion != "" && updatedFeed.APIVersion == "" {
		// Octopus clears the API version in an update that changes the URI.
		updatedFeed, err = update()
	}
	if err != nil {
		resp.Diagnostics.AddError("unable to update Google Container Registry feed", err.Error())
		return
	}
	updateGoogleDataFromGoogleContainerRegistryFeed(data, updatedFeed)

	tflog.Info(ctx, fmt.Sprintf("Google Container Registry feed updated (%s)", data.ID))
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *googleContainerRegistryFeedTypeResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var data schemas.GoogleContainerRegistryFeedTypeResourceModel

	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if err := feeds.DeleteByID(r.Config.Client, data.SpaceID.ValueString(), data.ID.ValueString()); err != nil && !errors.IsNotFound(err) {
		resp.Diagnostics.AddError("unable to delete Google Container Registry feed", err.Error())
		return
	}
}

func createContainerRegistryFeedResourceFromGoogleData(data *schemas.GoogleContainerRegistryFeedTypeResourceModel) (*feeds.FeedResource, error) {
	if strings.TrimSpace(data.Name.ValueString()) == "" {
		return nil, fmt.Errorf("name is empty")
	}

	feed := feeds.NewFeedResource(data.Name.ValueString(), feeds.FeedTypeGoogleContainerRegistry)
	feed.ID = data.ID.ValueString()
	feed.SpaceID = data.SpaceID.ValueString()
	feed.FeedURI = strings.TrimSpace(data.FeedUri.ValueString())
	feed.APIVersion = data.APIVersion.ValueString()
	feed.RegistryPath = data.RegistryPath.ValueString()
	feed.DownloadAttempts = int(data.DownloadAttempts.ValueInt64())
	feed.DownloadRetryBackoffSeconds = int(data.DownloadRetryBackoffSeconds.ValueInt64())

	// Octopus trims the username in an update, but a create stores what was sent, and the registry refuses a
	// username with white space, so the trimmed value is sent always.
	feed.Username = strings.TrimSpace(data.Username.ValueString())
	if feed.Username != "" {
		feed.Password = core.NewSensitiveValue(data.Password.ValueString())
		if data.Password.IsNull() {
			// This keeps the password Octopus holds, see googleContainerRegistryPasswordMove.
			feed.Password = &core.SensitiveValue{HasValue: true}
		}
		return feed, nil
	}

	if data.OidcAuthentication != nil {
		feed.OidcAuthentication = feeds.NewGoogleOidcAuthentication(
			data.OidcAuthentication.Audience.ValueString(),
			util.ExpandStringList(data.OidcAuthentication.SubjectKey),
		)
	}
	return feed, nil
}

func updateGoogleDataFromGoogleContainerRegistryFeed(data *schemas.GoogleContainerRegistryFeedTypeResourceModel, feed *feeds.FeedResource) {
	data.DownloadAttempts = types.Int64Value(int64(schemas.DownloadAttemptsOrDefault(feed.DownloadAttempts)))
	data.DownloadRetryBackoffSeconds = containerRegistryBackoff(data.DownloadRetryBackoffSeconds, feed.DownloadRetryBackoffSeconds)
	data.FeedUri = feedOptionalString(data.FeedUri, feed.FeedURI)
	data.SpaceID = types.StringValue(feedSpaceID(data.SpaceID, feed.GetSpaceID()))
	data.APIVersion = containerRegistryAPIVersion(data.APIVersion, data.Name, feed.APIVersion)
	data.Name = types.StringValue(feed.Name)
	// Octopus stores the registry path as it is sent, white space included.
	data.RegistryPath = feedExactString(data.RegistryPath, feed.RegistryPath)
	data.Username = dockerContainerRegistryUsername(data.Username, feed.Username)
	data.ID = types.StringValue(feed.GetID())

	// Octopus answers an empty block for a feed without credentials, whether or not one was configured
	oidc := feed.OidcAuthentication
	if oidc != nil && (data.OidcAuthentication != nil || oidc.Audience != "" || len(oidc.SubjectKeys) > 0) {
		data.OidcAuthentication = &schemas.GoogleContainerRegistryOidcAuthenticationResourceModel{
			Audience:   types.StringValue(oidc.Audience),
			SubjectKey: util.FlattenStringList(oidc.SubjectKeys),
		}
	} else {
		data.OidcAuthentication = nil
	}
}

// ensureFeedIsGCR handles a legacy case where GCR feeds were created as docker feeds. Some servers support a change of
// the feed type, but map the Google specific properties only once the type has changed. Current servers refuse the
// change, and the refusal is passed through.
func (r *googleContainerRegistryFeedTypeResource) ensureFeedIsGCR(ctx context.Context, feed *feeds.FeedResource, spaceID string) error {
	currentFeed, err := newclient.GetByID[feeds.FeedResource](r.Config.Client, googleContainerRegistryFeedTemplate, spaceID, feed.ID)
	if err != nil || currentFeed.GetFeedType() != feeds.FeedTypeDocker {
		return err
	}

	currentFeed.SetFeedType(feeds.FeedTypeGoogleContainerRegistry)
	currentFeed.Username, currentFeed.Password = feed.Username, feed.Password
	currentFeed.OidcAuthentication = feed.OidcAuthentication
	if _, err := newclient.Update[feeds.FeedResource](r.Config.Client, googleContainerRegistryFeedTemplate, spaceID, feed.ID, currentFeed); err != nil {
		return fmt.Errorf("unable to change the feed from a Docker feed to a Google Container Registry feed: %w", err)
	}
	tflog.Info(ctx, fmt.Sprintf("Feed type updated from Docker to Google Container Registry (%s)", feed.ID))
	return nil
}

func (*googleContainerRegistryFeedTypeResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	importFeed(ctx, req, resp)
}
