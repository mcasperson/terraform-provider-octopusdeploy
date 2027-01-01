package schemas

import (
	"math"
	"regexp"

	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/listvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	dsSchema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	resourceSchema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/boolplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var serverNodeNotBlank = regexp.MustCompile(`\S`)

const (
	ServerNodeResourceName    = "server_node"
	ServerNodesDataSourceName = "server_nodes"
)

// ServerNodeResourceSchema describes an Octopus Server node. Nodes register
// themselves when they start, so the resource adopts a node by name rather
// than creating one.
func ServerNodeResourceSchema() resourceSchema.Schema {
	return resourceSchema.Schema{
		Description: "Manages the task settings of an Octopus Server node. A node registers itself when it starts, so this resource " +
			"adopts the node with the given name instead of creating one, and fails if no such node is registered. Destroying " +
			"the resource leaves the node and its settings as they are.",
		Attributes: map[string]resourceSchema.Attribute{
			"id": resourceSchema.StringAttribute{
				Description:   "The ID of the node, such as `OctopusServerNodes-MyNode`.",
				Computed:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseNonNullStateForUnknown()},
			},
			"name": resourceSchema.StringAttribute{
				Description:   "The name the node registered with. Octopus does not allow a node to be renamed, so changing this adopts a different node.",
				Required:      true,
				Validators:    []validator.String{stringvalidator.RegexMatches(serverNodeNotBlank, "must not be blank")},
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"max_concurrent_tasks": resourceSchema.Int64Attribute{
				Description: "The number of tasks the node runs at the same time. `0` stops the node picking up new tasks.",
				Optional:    true,
				Computed:    true,
				// Octopus stores this as a C# int; larger values are refused at apply.
				Validators:    []validator.Int64{int64validator.Between(0, math.MaxInt32)},
				PlanModifiers: []planmodifier.Int64{int64planmodifier.UseNonNullStateForUnknown()},
			},
			"is_in_maintenance_mode": resourceSchema.BoolAttribute{
				Description: "Whether the node is draining (shown as \"Drain\" in the Octopus web portal). A draining node starts no new " +
					"tasks and finishes the ones it is running. This is separate from the server-wide maintenance mode.",
				Optional:      true,
				Computed:      true,
				PlanModifiers: []planmodifier.Bool{boolplanmodifier.UseNonNullStateForUnknown()},
			},
		},
	}
}

func ServerNodesDataSourceSchema() dsSchema.Schema {
	return dsSchema.Schema{
		Description: "Provides information about the registered Octopus Server nodes.",
		Attributes: map[string]dsSchema.Attribute{
			"id": dsSchema.StringAttribute{Description: "An identifier for this query.", Computed: true},
			"ids": dsSchema.ListAttribute{
				Description: "A filter to search by a list of node IDs.",
				ElementType: types.StringType,
				Optional:    true,
				Validators:  []validator.List{listvalidator.ValueStringsAre(stringvalidator.RegexMatches(serverNodeNotBlank, "must not be blank"))},
			},
			"partial_name": dsSchema.StringAttribute{
				Description: "A filter to search by part of a node name.",
				Optional:    true,
				Validators:  []validator.String{stringvalidator.RegexMatches(serverNodeNotBlank, "must not be blank")},
			},
			"server_nodes": dsSchema.ListNestedAttribute{
				Description: "The nodes that match the filters, ordered as Octopus answers them.",
				Computed:    true,
				NestedObject: dsSchema.NestedAttributeObject{
					Attributes: map[string]dsSchema.Attribute{
						"id":                     dsSchema.StringAttribute{Description: "The ID of the node.", Computed: true},
						"name":                   dsSchema.StringAttribute{Description: "The name the node registered with.", Computed: true},
						"max_concurrent_tasks":   dsSchema.Int64Attribute{Description: "The number of tasks the node runs at the same time.", Computed: true},
						"is_in_maintenance_mode": dsSchema.BoolAttribute{Description: "Whether the node is draining, so starts no new tasks.", Computed: true},
					},
				},
			},
		},
	}
}

func ServerNodeObjectType() map[string]attr.Type {
	return map[string]attr.Type{
		"id":                     types.StringType,
		"name":                   types.StringType,
		"max_concurrent_tasks":   types.Int64Type,
		"is_in_maintenance_mode": types.BoolType,
	}
}
