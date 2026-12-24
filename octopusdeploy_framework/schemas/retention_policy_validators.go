package schemas

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var _ validator.Int64 = &strategyAttributeValidator{}
var _ validator.String = &strategyAttributeValidator{}

type strategyAttributeValidator struct {
	strategy string
}

func NewStrategyAttributeValidator(forStrategy string) *strategyAttributeValidator {
	return &strategyAttributeValidator{
		strategy: forStrategy,
	}
}

func (r *strategyAttributeValidator) Description(context.Context) string {
	return fmt.Sprintf("This field is required when the strategy is set to '%s' and must be omitted when the strategy is not '%s'.", r.strategy, r.strategy)
}

func (r *strategyAttributeValidator) MarkdownDescription(ctx context.Context) string {
	return r.Description(ctx)
}

// ValidateString implements validator.String.
func (r *strategyAttributeValidator) ValidateString(ctx context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	resp.Diagnostics.Append(r.validate(ctx, req.Config, req.Path, req.PathExpression, req.ConfigValue)...)
}

// ValidateInt64 implements validator.Int64.
func (r *strategyAttributeValidator) ValidateInt64(ctx context.Context, req validator.Int64Request, resp *validator.Int64Response) {
	resp.Diagnostics.Append(r.validate(ctx, req.Config, req.Path, req.PathExpression, req.ConfigValue)...)
}

func (r *strategyAttributeValidator) validate(ctx context.Context, config tfsdk.Config, attributePath path.Path, expression path.Expression, value attr.Value) diag.Diagnostics {
	// A value that is not known yet can still turn out to be null.
	if value.IsUnknown() {
		return nil
	}

	matchedPaths, diags := config.PathMatches(ctx, expression.AtParent().AtName("strategy"))
	if diags.HasError() || len(matchedPaths) == 0 {
		return diags
	}

	var strategy types.String
	diags.Append(config.GetAttribute(ctx, matchedPaths[0], &strategy)...)
	if diags.HasError() || strategy.IsNull() || strategy.IsUnknown() {
		return diags
	}

	isRequired := strategy.ValueString() == r.strategy
	if isRequired && value.IsNull() {
		diags.AddAttributeError(
			attributePath,
			"Missing Required Field",
			fmt.Sprintf("Attribute %s is required when the strategy is '%s'.", attributePath, r.strategy),
		)
	}
	if !isRequired && !value.IsNull() {
		diags.AddAttributeError(
			attributePath,
			"Invalid Field",
			fmt.Sprintf("Attribute %s must not be set when the strategy is '%s'.", attributePath, strategy.ValueString()),
		)
	}
	return diags
}
