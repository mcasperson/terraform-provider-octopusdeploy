package util

import (
	"context"
	"log"
	"os"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

// ObjectValueLog reports what ObjectValue had to correct. The tests of the mappers check that it stays empty.
// Terraform reads the level from the start of a line, so nothing may come before it.
var ObjectValueLog = log.New(os.Stderr, "[WARN] ", log.Lmsgprefix)

// ObjectValue builds an object, and never panics. Use it instead of types.ObjectValueMust, which crashes the
// provider when the values and the declared attributes differ. A crash after a create also loses the entity.
//
// An attribute without a value, or with a value of another type, becomes a null of its declared type. A value that
// is not declared is left out. Each of these is a mistake in the provider, so the log names the attribute. When the
// configuration sets it, Terraform also reports it as an inconsistent result.
func ObjectValue(attributeTypes map[string]attr.Type, values map[string]attr.Value) types.Object {
	ctx := context.Background()

	complete := make(map[string]attr.Value, len(attributeTypes))
	for name, attributeType := range attributeTypes {
		value := values[name]
		if value == nil {
			ObjectValueLog.Printf("the provider has no value for the attribute %q and uses null", name)
			value = NullValue(attributeType)
		} else if !attributeType.Equal(value.Type(ctx)) {
			ObjectValueLog.Printf("the provider has a %s for the attribute %q, which is a %s, and uses null", value.Type(ctx), name, attributeType)
			value = NullValue(attributeType)
		}
		complete[name] = value
	}
	for name := range values {
		if _, ok := attributeTypes[name]; !ok {
			ObjectValueLog.Printf("the provider has a value for the attribute %q, which is not declared", name)
		}
	}

	// The values fit now, so there is nothing left to report.
	object, _ := types.ObjectValue(attributeTypes, complete)
	return object
}

// NullValue returns the null value of any attribute type.
func NullValue(attributeType attr.Type) attr.Value {
	ctx := context.Background()
	value, err := attributeType.ValueFromTerraform(ctx, tftypes.NewValue(attributeType.TerraformType(ctx), nil))
	if err != nil {
		// Only a custom type can refuse a null. Its zero value is the closest there is.
		return attributeType.ValueType(ctx)
	}
	return value
}
