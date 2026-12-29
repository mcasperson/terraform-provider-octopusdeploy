package octopusdeploy_framework

import (
	"context"
	"fmt"
	"math"
	"net/http"
	"regexp"
	"strings"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/core"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/newclient"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type sshKnownHostResource struct {
	*Config
}

var _ resource.Resource = &sshKnownHostResource{}
var _ resource.ResourceWithImportState = &sshKnownHostResource{}
var _ resource.ResourceWithValidateConfig = &sshKnownHostResource{}

var sshKnownHostIDPattern = regexp.MustCompile(`^SshKnownHosts-[0-9]+$`)

func NewSSHKnownHostResource() resource.Resource {
	return &sshKnownHostResource{}
}

func (r *sshKnownHostResource) Metadata(_ context.Context, _ resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = util.GetTypeName(schemas.SSHKnownHostResourceName)
}

func (r *sshKnownHostResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schemas.SSHKnownHostSchema{}.GetResourceSchema()
}

func (r *sshKnownHostResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.Config = ResourceConfiguration(req, resp)
}

func (r *sshKnownHostResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	if !sshKnownHostIDPattern.MatchString(req.ID) {
		resp.Diagnostics.AddError("invalid SSH known host ID",
			fmt.Sprintf("%q is not an SSH known host ID (SshKnownHosts-<number>); the next refresh would silently drop the imported resource.", req.ID))
		return
	}
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

func (r *sshKnownHostResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var config schemas.SSHKnownHostResourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() || config.KeyType.IsNull() || config.KeyType.IsUnknown() || config.PublicKey.IsNull() || config.PublicKey.IsUnknown() {
		return
	}
	algorithm, err := schemas.SSHKnownHostKeyAlgorithm(config.PublicKey.ValueString())
	if err != nil {
		return // the public_key validator reports this
	}
	if !strings.EqualFold(algorithm, config.KeyType.ValueString()) {
		resp.Diagnostics.AddAttributeError(path.Root("key_type"), "Key type does not match public key",
			fmt.Sprintf("key_type %q does not match the algorithm %q inside public_key; Octopus checks the presented host key against public_key alone, so a mismatch stores an entry that misdescribes the key.", config.KeyType.ValueString(), algorithm))
	}
}

func (r *sshKnownHostResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	util.Create(ctx, schemas.SSHKnownHostResourceDescription)

	var plan schemas.SSHKnownHostResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Octopus adds known hosts as a set, so an entry the server already holds -
	// because an administrator added it, or because a deployment scanned the
	// host - answers with that known host rather than a second one.
	knownHost, err := addSshKnownHost(r.Client, plan.Host.ValueString(), plan.KeyType.ValueString(), plan.PublicKey.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("unable to create SSH known host", err.Error())
		return
	}

	if knownHost == nil {
		resp.Diagnostics.AddError("unable to create SSH known host", "Octopus did not accept the host, key type and public key")
		return
	}

	if !strings.EqualFold(knownHost.Host, plan.Host.ValueString()) || !strings.EqualFold(knownHost.KeyType, plan.KeyType.ValueString()) || knownHost.PublicKey != plan.PublicKey.ValueString() {
		resp.Diagnostics.AddError("unable to create SSH known host",
			fmt.Sprintf("Octopus answered with host %q, key type %q and a different public key than the %q, %q requested; refusing to store a state that does not describe the configuration.", knownHost.Host, knownHost.KeyType, plan.Host.ValueString(), plan.KeyType.ValueString()))
		return
	}

	var state schemas.SSHKnownHostResourceModel
	flattenSSHKnownHost(knownHost, &state)
	// Octopus keeps the casing of the first entry it stores, so an adopted
	// entry can answer in different case from the configuration. State keeps
	// the configured case, which Octopus compares case-insensitively.
	state.Host = plan.Host
	state.KeyType = plan.KeyType

	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *sshKnownHostResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state schemas.SSHKnownHostResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	knownHost, err := getSshKnownHost(r.Client, state.GetID())
	if err != nil {
		if apiError, ok := err.(*core.APIError); ok && apiError.StatusCode == http.StatusNotFound {
			resp.State.RemoveResource(ctx)
			return
		}

		resp.Diagnostics.AddError("unable to load SSH known host", err.Error())
		return
	}

	if knownHost == nil {
		resp.State.RemoveResource(ctx)
		return
	}

	var refreshed schemas.SSHKnownHostResourceModel
	flattenSSHKnownHost(knownHost, &refreshed)
	// Keep the configured casing when Octopus answers in the casing of the
	// first entry it stored; see Create.
	if strings.EqualFold(knownHost.Host, state.Host.ValueString()) {
		refreshed.Host = state.Host
	}
	if strings.EqualFold(knownHost.KeyType, state.KeyType.ValueString()) {
		refreshed.KeyType = state.KeyType
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &refreshed)...)
}

func (r *sshKnownHostResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	// A known host is the host, the type of its key and the key itself, all of
	// which require replacement, so Octopus exposes no modify endpoint for it.
	resp.Diagnostics.AddError(
		"update not supported",
		"an SSH known host cannot be updated; every change to its host, key type or public key replaces it",
	)
}

func (r *sshKnownHostResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	util.Delete(ctx, schemas.SSHKnownHostResourceDescription)

	var state schemas.SSHKnownHostResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if err := deleteSshKnownHost(r.Client, state.GetID()); err != nil {
		if apiError, ok := err.(*core.APIError); ok && apiError.StatusCode == http.StatusNotFound {
			return
		}

		resp.Diagnostics.AddError("unable to delete SSH known host", err.Error())
	}
}

// sshKnownHost is the SshKnownHostResource returned by the SSH known host
// endpoints. Known hosts are system wide, so unlike most Octopus documents a
// known host belongs to no space.
type sshKnownHost struct {
	ID        string `json:"Id"`
	Host      string `json:"Host"`
	KeyType   string `json:"KeyType"`
	PublicKey string `json:"PublicKey"`
}

// sshKnownHostAddRequest is the body accepted by the add endpoint, which takes
// known host entries in the form a known_hosts file writes them.
type sshKnownHostAddRequest struct {
	KnownHostEntries []string `json:"KnownHostEntries"`
}

// sshKnownHostAddResponse is the response of the add endpoint, which reports
// every known host the entries resolved to, whether the entry added it or it
// was already known.
type sshKnownHostAddResponse struct {
	AddedResources []*sshKnownHost `json:"AddedResources"`
}

// sshKnownHostList is the response of the list endpoint, which does not use the
// paged envelope that most Octopus collections return.
type sshKnownHostList struct {
	Resources     []*sshKnownHost `json:"Resources"`
	TotalCount    int             `json:"TotalCount"`
	FilteredCount int             `json:"FilteredCount"`
}

func sshKnownHostsPath() string {
	return "/api/sshknownhosts"
}

// sshKnownHostPath addresses one known host. The ID is allocated by Octopus, so
// it needs no escaping.
func sshKnownHostPath(id string) string {
	return fmt.Sprintf("%s/%s", sshKnownHostsPath(), id)
}

// sshKnownHostEntry composes the entry Octopus parses, which is the host, the
// key type and the public key separated by single spaces. The schema rejects
// the whitespace and the hash that would otherwise confuse the parser.
func sshKnownHostEntry(host string, keyType string, publicKey string) string {
	return fmt.Sprintf("%s %s %s", host, keyType, publicKey)
}

// addSshKnownHost registers one known host. Octopus answers with the known host
// the entry refers to, so a nil resource means nothing was stored.
func addSshKnownHost(client newclient.Client, host string, keyType string, publicKey string) (*sshKnownHost, error) {
	request := &sshKnownHostAddRequest{
		KnownHostEntries: []string{sshKnownHostEntry(host, keyType, publicKey)},
	}

	response, err := newclient.Post[sshKnownHostAddResponse](client.HttpSession(), sshKnownHostsPath(), request)
	if err != nil {
		return nil, err
	}

	if len(response.AddedResources) == 0 {
		return nil, nil
	}

	return response.AddedResources[0], nil
}

// getSshKnownHost reads one known host. The endpoints address a known host by
// ID for deletion only, so the collection is read and searched, which is what
// the server itself does when it needs a known host by ID.
func getSshKnownHost(client newclient.Client, id string) (*sshKnownHost, error) {
	knownHosts, err := listSshKnownHosts(client)
	if err != nil {
		return nil, err
	}

	for _, knownHost := range knownHosts {
		if knownHost.ID == id {
			return knownHost, nil
		}
	}

	return nil, nil
}

func deleteSshKnownHost(client newclient.Client, id string) error {
	return newclient.Delete(client.HttpSession(), sshKnownHostPath(id))
}

// listSshKnownHosts reads every known host of the instance. The endpoint takes
// a partial host as its only filter, so callers that filter anything else read
// the whole collection and narrow the result themselves.
func listSshKnownHosts(client newclient.Client) ([]*sshKnownHost, error) {
	path := fmt.Sprintf("%s?skip=0&take=%d", sshKnownHostsPath(), math.MaxInt32)

	response, err := newclient.Get[sshKnownHostList](client.HttpSession(), path)
	if err != nil {
		return nil, err
	}

	return response.Resources, nil
}

func flattenSSHKnownHost(knownHost *sshKnownHost, model *schemas.SSHKnownHostResourceModel) {
	model.ID = types.StringValue(knownHost.ID)
	model.Host = types.StringValue(knownHost.Host)
	model.KeyType = types.StringValue(knownHost.KeyType)
	model.PublicKey = types.StringValue(knownHost.PublicKey)
}

func flattenSSHKnownHostForDataSource(knownHost *sshKnownHost) (attr.Value, diag.Diagnostics) {
	value, diags := types.ObjectValue(schemas.SSHKnownHostObjectType(), map[string]attr.Value{
		"id":         types.StringValue(knownHost.ID),
		"host":       types.StringValue(knownHost.Host),
		"key_type":   types.StringValue(knownHost.KeyType),
		"public_key": types.StringValue(knownHost.PublicKey),
	})

	return value, diags
}
