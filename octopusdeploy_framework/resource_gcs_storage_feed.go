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

type gcsStorageFeedTypeResource struct {
	*Config
}

const gcsStorageFeedTemplate = "/api/{spaceId}/feeds{/id}"

var (
	_ resource.ResourceWithImportState    = &gcsStorageFeedTypeResource{}
	_ resource.ResourceWithValidateConfig = &gcsStorageFeedTypeResource{}
)

func NewGcsStorageFeedResource() resource.Resource {
	return &gcsStorageFeedTypeResource{}
}

func (r *gcsStorageFeedTypeResource) Metadata(ctx context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = util.GetTypeName("gcs_storage_feed")
}

func (r *gcsStorageFeedTypeResource) Schema(ctx context.Context, req resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schemas.GcsStorageFeedSchema{}.GetResourceSchema()
}

func (r *gcsStorageFeedTypeResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.Config = ResourceConfiguration(req, resp)
}

// ValidateConfig checks the credentials. Octopus authenticates with the OIDC block whenever one is set, with the
// service account key when the feed says so, and with the credentials of the Octopus Server itself otherwise - a
// shape this resource cannot express, because a configuration that leaves both out reads as the last one.
func (r *gcsStorageFeedTypeResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var useServiceAccountKey types.Bool
	var serviceAccountJsonKey types.String
	var oidc types.Object
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("use_service_account_key"), &useServiceAccountKey)...)
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("service_account_json_key"), &serviceAccountJsonKey)...)
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("oidc_authentication"), &oidc)...)
	if resp.Diagnostics.HasError() || useServiceAccountKey.IsUnknown() {
		return
	}

	useKey := useServiceAccountKey.ValueBool()
	keyKnown := !serviceAccountJsonKey.IsUnknown()
	hasKey := keyKnown && !serviceAccountJsonKey.IsNull() && strings.TrimSpace(serviceAccountJsonKey.ValueString()) != ""
	hasOidc := !oidc.IsUnknown() && !oidc.IsNull()

	// None of these has the path of the key, because Terraform would then print that line of the configuration.
	if useKey && keyKnown && !hasKey {
		resp.Diagnostics.AddError("service_account_json_key is required",
			"Set service_account_json_key, or leave use_service_account_key out and set oidc_authentication.")
		return
	}
	if !useKey && !oidc.IsUnknown() && !hasOidc {
		resp.Diagnostics.AddError("oidc_authentication is required",
			"A GCS feed with neither a service account key nor OIDC uses the credentials of the Octopus Server itself, which "+
				"this resource cannot manage. Set oidc_authentication, or use_service_account_key with service_account_json_key.")
		return
	}
	if !useKey && hasKey {
		resp.Diagnostics.AddWarning("service_account_json_key is not used",
			"The feed authenticates with oidc_authentication, so Octopus never stores service_account_json_key. Remove it.")
	}
	if useKey && hasKey && hasOidc {
		resp.Diagnostics.AddWarning("service_account_json_key is not used",
			"Octopus authenticates with OIDC whenever the feed has an oidc_authentication block, so the service account key is "+
				"never used at deployment. Remove one of the two.")
	}

	if !hasOidc {
		return
	}
	audience, _ := oidc.Attributes()["audience"].(types.String)
	if !audience.IsUnknown() && strings.TrimSpace(audience.ValueString()) == "" {
		resp.Diagnostics.AddAttributeWarning(path.Root("oidc_authentication.audience"), "The feed can never download a package",
			"Octopus exchanges the OIDC token for a GCS access token at deployment time, and that exchange needs an audience. "+
				"Set audience, such as https://gcs.googleapis.com.")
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

func (r *gcsStorageFeedTypeResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var data *schemas.GcsStorageFeedTypeResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	feed, err := createGcsStorageResourceFromData(data)
	if err != nil {
		resp.Diagnostics.AddError("unable to create GCS feed", err.Error())
		return
	}

	tflog.Info(ctx, fmt.Sprintf("creating GCS feed: %s", feed.Name))

	createdFeed, err := newclient.Add[feeds.FeedResource](r.Config.Client, gcsStorageFeedTemplate, data.SpaceID.ValueString(), feed)
	if err != nil {
		resp.Diagnostics.AddError("unable to create GCS feed", err.Error())
		return
	}
	updateDataFromGcsStorageFeed(data, createdFeed)

	tflog.Info(ctx, fmt.Sprintf("GCS feed created (%s)", data.ID))
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *gcsStorageFeedTypeResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var data *schemas.GcsStorageFeedTypeResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	tflog.Info(ctx, fmt.Sprintf("reading GCS feed (%s)", data.ID))

	// feeds.GetByID runs the answer through the typed client, which refuses a feed that uses the credentials of the
	// server - no key and no OIDC - and that blocked every plan, import and destroy of such a feed.
	feed, err := newclient.GetByID[feeds.FeedResource](r.Config.Client, gcsStorageFeedTemplate, data.SpaceID.ValueString(), data.ID.ValueString())
	if err != nil {
		if err := errors.ProcessApiErrorV2(ctx, resp, data, err, "GCS feed"); err != nil {
			resp.Diagnostics.AddError("unable to load GCS feed", err.Error())
		}
		return
	}
	if feed.GetFeedType() != feeds.FeedTypeGcsStorage {
		resp.Diagnostics.AddError("unable to load GCS feed",
			fmt.Sprintf("feed %s is a %s feed, which this resource cannot manage", feed.GetID(), feed.GetFeedType()))
		return
	}
	updateDataFromGcsStorageFeed(data, feed)

	tflog.Info(ctx, fmt.Sprintf("GCS feed read (%s)", data.ID))
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *gcsStorageFeedTypeResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var data, state *schemas.GcsStorageFeedTypeResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	tflog.Debug(ctx, fmt.Sprintf("updating GCS feed '%s'", data.ID.ValueString()))

	feed, err := createGcsStorageResourceFromData(data)
	if err != nil {
		resp.Diagnostics.AddError("unable to update GCS feed", err.Error())
		return
	}
	feed.ID = state.ID.ValueString()

	tflog.Info(ctx, fmt.Sprintf("updating GCS feed (%s)", data.ID))

	updatedFeed, err := newclient.Update[feeds.FeedResource](r.Config.Client, gcsStorageFeedTemplate, data.SpaceID.ValueString(), feed.ID, feed)
	if err != nil {
		resp.Diagnostics.AddError("unable to update GCS feed", err.Error())
		return
	}
	updateDataFromGcsStorageFeed(data, updatedFeed)

	tflog.Info(ctx, fmt.Sprintf("GCS feed updated (%s)", data.ID))

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *gcsStorageFeedTypeResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var data schemas.GcsStorageFeedTypeResourceModel

	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if err := feeds.DeleteByID(r.Config.Client, data.SpaceID.ValueString(), data.ID.ValueString()); err != nil && !errors.IsNotFound(err) {
		resp.Diagnostics.AddError("unable to delete GCS feed", err.Error())
		return
	}
}

func createGcsStorageResourceFromData(data *schemas.GcsStorageFeedTypeResourceModel) (*feeds.FeedResource, error) {
	if strings.TrimSpace(data.Name.ValueString()) == "" {
		return nil, fmt.Errorf("name is empty")
	}

	feed := feeds.NewFeedResource(data.Name.ValueString(), feeds.FeedTypeGcsStorage)
	feed.SpaceID = data.SpaceID.ValueString()
	feed.UseServiceAccountKey = data.UseServiceAccountKey.ValueBool()
	feed.Project = data.Project.ValueString()
	feed.DownloadAttempts = int(data.DownloadAttempts.ValueInt64())
	feed.DownloadRetryBackoffSeconds = int(data.DownloadRetryBackoffSeconds.ValueInt64())

	if feed.UseServiceAccountKey {
		if !data.ServiceAccountJsonKey.IsNull() && data.ServiceAccountJsonKey.ValueString() != "" {
			feed.ServiceAccountJsonKey = core.NewSensitiveValue(data.ServiceAccountJsonKey.ValueString())
		} else {
			// The plan holds no key, which is the case for an imported feed whose key Octopus never answers.
			// This keeps the key Octopus holds instead of failing the write.
			feed.ServiceAccountJsonKey = &core.SensitiveValue{HasValue: true}
		}
	}

	if data.OidcAuthentication != nil {
		feed.OidcAuthentication = feeds.NewGoogleOidcAuthentication(
			data.OidcAuthentication.Audience.ValueString(),
			util.ExpandStringList(data.OidcAuthentication.SubjectKey),
		)
	}

	return feed, nil
}

func updateDataFromGcsStorageFeed(data *schemas.GcsStorageFeedTypeResourceModel, feed *feeds.FeedResource) {
	data.Name = types.StringValue(feed.Name)
	data.SpaceID = types.StringValue(feedSpaceID(data.SpaceID, feed.GetSpaceID()))
	data.UseServiceAccountKey = types.BoolValue(feed.UseServiceAccountKey)
	data.Project = feedOptionalString(data.Project, feed.Project)
	data.ID = types.StringValue(feed.GetID())
	data.DownloadAttempts = types.Int64Value(int64(feed.DownloadAttempts))
	data.DownloadRetryBackoffSeconds = types.Int64Value(int64(feed.DownloadRetryBackoffSeconds))

	if feed.OidcAuthentication != nil {
		data.OidcAuthentication = &schemas.GoogleContainerRegistryOidcAuthenticationResourceModel{
			Audience:   types.StringValue(feed.OidcAuthentication.Audience),
			SubjectKey: util.FlattenStringList(feed.OidcAuthentication.SubjectKeys),
		}
	} else {
		// Unlike a container registry, Octopus stores the block of a feed that has a service account key, so the
		// state answers what Octopus holds; a block removed there then appears in the plan again.
		data.OidcAuthentication = nil
	}
}

func (*gcsStorageFeedTypeResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	importFeed(ctx, req, resp)
}
