package octopusdeploy_framework

import (
	"context"
	"fmt"
	"net/url"
	"strings"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/client"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/core"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/feeds"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// The helpers below turn what Octopus answers for a feed into state. They are
// called with the plan after a write and with the prior state on a read.

// feedOptionalString returns null when Octopus holds no value, so a value that
// was removed outside Terraform shows up in the plan. The configured spelling is
// kept when it differs only in the white space Octopus trims, or when it is blank
// and Octopus holds nothing.
func feedOptionalString(current types.String, answered string) types.String {
	if !current.IsNull() && !current.IsUnknown() && strings.TrimSpace(current.ValueString()) == strings.TrimSpace(answered) {
		return current
	}
	if answered == "" {
		return types.StringNull()
	}
	return types.StringValue(answered)
}

// feedExactString is feedOptionalString for a value Octopus stores as it is, where
// white space makes a difference.
func feedExactString(current types.String, answered string) types.String {
	if answered == "" && strings.TrimSpace(current.ValueString()) != "" {
		return types.StringNull()
	}
	if answered == "" || current.ValueString() == answered {
		return current
	}
	return types.StringValue(answered)
}

// feedStoredPassword forgets a password that Octopus no longer holds, so that the
// plan adds it again. Octopus only says whether there is one.
func feedStoredPassword(current types.String, answered *core.SensitiveValue) types.String {
	if answered != nil && !answered.HasValue {
		return types.StringNull()
	}
	return current
}

// feedPasswordUpdate keeps a password that neither the configuration nor the state
// names, as after an import. A password that was removed from the configuration is
// in the state, and is cleared.
func feedPasswordUpdate(planned, prior types.String) *core.SensitiveValue {
	if planned.ValueString() == "" && prior.ValueString() == "" {
		return &core.SensitiveValue{HasValue: true}
	}
	return core.NewSensitiveValue(planned.ValueString())
}

// isSameFeedServer compares the scheme, host and port of two addresses.
func isSameFeedServer(one, other string) bool {
	origin := func(address string) string {
		parsed, err := url.Parse(strings.TrimSpace(address))
		if err != nil {
			return address
		}
		port := parsed.Port()
		if port == "" {
			port = map[string]string{"http": "80", "https": "443"}[parsed.Scheme]
		}
		return strings.ToLower(parsed.Scheme + "://" + parsed.Hostname() + ":" + port)
	}
	return origin(one) == origin(other)
}

// artifactoryFeedURI also ignores the trailing slashes Octopus removes from the
// URI of an Artifactory feed.
func artifactoryFeedURI(current types.String, answered string) types.String {
	if !current.IsNull() && !current.IsUnknown() && strings.TrimRight(strings.TrimSpace(current.ValueString()), "/") == answered {
		return current
	}
	return types.StringValue(answered)
}

// feedSpaceID answers the space that holds the feed. An import by ID alone has no
// space yet, and Octopus accepts a space ID in any case.
func feedSpaceID(current types.String, answered string) string {
	if configured := current.ValueString(); configured != "" && (answered == "" || strings.EqualFold(configured, answered)) {
		return configured
	}
	return answered
}

// containerRegistryBackoff keeps a configured backoff of 0. The client also
// answers 0 for a server older than 2025.4, which does not send the field, and
// that is reported as the default.
func containerRegistryBackoff(current types.Int64, answered int) types.Int64 {
	if answered == 0 && !current.IsNull() && !current.IsUnknown() && current.ValueInt64() == 0 {
		return current
	}
	if answered == 0 {
		return types.Int64Value(10)
	}
	return types.Int64Value(int64(answered))
}

// containerRegistryAPIVersion ignores a version the configuration does not name.
// Octopus stores the version it detects when it first uses a registry without
// one, and that must not be planned for removal. It only ever detects v1 and v2,
// and can't use a feed that has anything else. An import, which has no name yet,
// takes the version.
func containerRegistryAPIVersion(current, name types.String, answered string) types.String {
	if current.IsNull() && !name.IsNull() && (answered == "v1" || answered == "v2") {
		return current
	}
	return feedExactString(current, answered)
}

// updateContainerRegistry sends the update again when Octopus did not store the
// API version. Octopus clears it in an update that changes the URI.
func updateContainerRegistry(client *client.Client, feed feeds.IFeed, apiVersion string) (feeds.IFeed, error) {
	updated, err := feeds.Update(client, feed)
	if err != nil || apiVersion == "" {
		return updated, err
	}

	stored := ""
	switch registry := updated.(type) {
	case *feeds.DockerContainerRegistry:
		stored = registry.APIVersion
	case *feeds.GoogleContainerRegistry:
		stored = registry.APIVersion
	}
	if stored != "" {
		return updated, nil
	}
	return feeds.Update(client, feed)
}

// importFeed accepts the ID of a feed in the provider's space, or
// <space-id>:<feed-id> for a feed in another space.
func importFeed(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	spaceID, feedID, hasSpace := strings.Cut(req.ID, ":")
	if !hasSpace {
		resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
		return
	}
	if spaceID == "" || feedID == "" || strings.Contains(feedID, ":") {
		resp.Diagnostics.AddError("invalid import ID", fmt.Sprintf("%q is not a feed ID, such as Feeds-1, or <space-id>:<feed-id>, such as Spaces-1:Feeds-1", req.ID))
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("space_id"), spaceID)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), feedID)...)
}
