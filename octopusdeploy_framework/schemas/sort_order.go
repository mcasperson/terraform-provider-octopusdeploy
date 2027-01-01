package schemas

import (
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework-validators/listvalidator"
	datasourceSchema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	resourceSchema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

const (
	EnvironmentSortOrderResourceName = "environment_sort_order"
	TagSetSortOrderResourceName      = "tag_set_sort_order"
	WorkerPoolSortOrderResourceName  = "worker_pool_sort_order"
)

// SortOrderKind describes one of the space collections Octopus lets a client
// reorder with a PUT of every ID to `/api/{spaceId}/<collection>/sortorder`.
type SortOrderKind struct {
	// ResourceName is the Terraform type name without the provider prefix.
	ResourceName string
	// Collection is the API path segment, e.g. "environments".
	Collection string
	// Attribute is the name of the ordered ID list, e.g. "environment_ids".
	Attribute string
	// Singular and Plural name the items in descriptions and messages.
	Singular string
	Plural   string
	// Example is a typical ID, used in descriptions.
	Example string
	// SortOrderMovesOnUpdate reports whether updating an item's own
	// `sort_order` attribute moves it. Environments and tag sets move: Octopus
	// stores the new value, so a resource that orders the space and one that
	// moves a single item write the same setting and change the order back and
	// forth. Worker pools do not: Octopus uses a pool's `sort_order` only when
	// it creates the pool and ignores a change to an existing pool, measured
	// on 2027.0.13664 by updating a static pool's SortOrder and reading it
	// back unchanged.
	SortOrderMovesOnUpdate bool
}

var (
	EnvironmentSortOrderKind = SortOrderKind{
		ResourceName:            EnvironmentSortOrderResourceName,
		Collection:              "environments",
		Attribute:               "environment_ids",
		Singular:                "environment",
		Plural:                  "environments",
		Example:                 "Environments-1",
		SortOrderMovesOnUpdate:  true,
	}
	TagSetSortOrderKind = SortOrderKind{
		ResourceName:            TagSetSortOrderResourceName,
		Collection:              "tagsets",
		Attribute:               "tag_set_ids",
		Singular:                "tag set",
		Plural:                  "tag sets",
		Example:                 "TagSets-1",
		SortOrderMovesOnUpdate:  true,
	}
	WorkerPoolSortOrderKind = SortOrderKind{
		ResourceName:           WorkerPoolSortOrderResourceName,
		Collection:             "workerpools",
		Attribute:              "worker_pool_ids",
		Singular:               "worker pool",
		Plural:                 "worker pools",
		Example:                "WorkerPools-1",
		SortOrderMovesOnUpdate: false,
	}
)

// sortOrderAttributeInteraction is the description paragraph that tells the
// reader how a single item's own `sort_order` attribute relates to this
// resource. It differs per collection: Octopus stores an environment's or a
// tag set's new sort order, so the two resources write the same setting back
// and forth, but it uses a worker pool's sort order only at creation and
// ignores a change to an existing pool, so the two cannot fight over a pool
// that already exists.
func (k SortOrderKind) sortOrderAttributeInteraction() string {
	if k.SortOrderMovesOnUpdate {
		return "Other resources manage a single " + k.Singular + "'s position with their own `sort_order` attribute, " +
			"which writes the same setting as this resource. A configuration using both makes the two change " +
			"the order back and forth on every apply, so manage a space's order with one or the other."
	}
	return "A " + k.Singular + "'s own `sort_order` attribute only takes effect when the " + k.Singular +
		" is created: Octopus ignores a change to an existing " + k.Singular + ", so it cannot move one this " +
		"resource has ordered. A " + k.Singular + " created with an explicit `sort_order` joins the order at " +
		"that position, which can land it among the configured leading " + k.Plural + "; applying this resource " +
		"again places the configured " + k.Plural + " first again and sends it back."
}

// SortOrderSchema is shared by the three sort order resources. Their state is
// read and written by attribute path rather than through a tagged model,
// because each resource names its ordered list differently.
type SortOrderSchema struct {
	Kind SortOrderKind
}

var _ EntitySchema = SortOrderSchema{}

func (s SortOrderSchema) GetResourceSchema() resourceSchema.Schema {
	k := s.Kind
	return resourceSchema.Schema{
		Description: "Manages the order of the " + k.Plural + " in a space, which is the order Octopus shows " +
			"them in throughout the portal.\n\n" +
			"The " + k.Plural + " listed in `" + k.Attribute + "` are placed first, in the order given. Every other " +
			k.Singular + " in the space follows them, keeping its current relative order, so the list does not " +
			"have to name every " + k.Singular + ". Only one of these resources should manage a space.\n\n" +
			"The `" + k.Attribute + "` elements are compared without regard to case, as Octopus compares them, " +
			"so no two elements may name the same " + k.Singular + ".\n\n" +
			"Destroying this resource leaves the " + k.Plural + " in the order they are in.\n\n" +
			"Octopus rejects a sort order that leaves out any " + k.Singular + " in the space, so the API key must " +
			"be able to see every " + k.Singular + " in the space. If an item is created between the read and " +
			"the write, Octopus refuses the order and the provider reads the collection again and retries.\n\n" +
			k.sortOrderAttributeInteraction(),
		Attributes: map[string]resourceSchema.Attribute{
			"id": util.ResourceString().
				Computed().
				Description("The ID of this resource, which is the ID of the space.").
				PlanModifiers(stringplanmodifier.UseNonNullStateForUnknown()).
				Build(),
			"space_id": resourceSchema.StringAttribute{
				Description: "The ID of the space whose " + k.Plural + " are ordered. Defaults to the space the provider is configured with.",
				Optional:    true,
				Computed:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseNonNullStateForUnknown(),
					stringplanmodifier.RequiresReplace(),
				},
			},
			k.Attribute: util.ResourceList(types.StringType).
				Description("The IDs of the "+k.Plural+" to place first, in order, such as `"+k.Example+"`. "+
					"Each must be one of the "+k.Plural+" in the space, and none may be listed twice. IDs are "+
					"compared without regard to case, so an ID in another case names the same "+k.Singular+".").
				Required().
				Validators(
					listvalidator.SizeAtLeast(1),
					NewSortOrderIDsValidator(k),
				).
				Build(),
		},
	}
}

func (s SortOrderSchema) GetDatasourceSchema() datasourceSchema.Schema {
	return datasourceSchema.Schema{}
}
