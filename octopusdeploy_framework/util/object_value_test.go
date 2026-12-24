package util

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/stretchr/testify/require"
)

var objectValueTestTypes = map[string]attr.Type{
	"text":   types.StringType,
	"flag":   types.BoolType,
	"count":  types.Int64Type,
	"tags":   types.SetType{ElemType: types.StringType},
	"labels": types.MapType{ElemType: types.StringType},
	"nested": types.ListType{ElemType: types.ObjectType{AttrTypes: map[string]attr.Type{"value": types.StringType}}},
	"single": types.ObjectType{AttrTypes: map[string]attr.Type{"value": types.StringType}},
}

func captureLog(t *testing.T) *bytes.Buffer {
	t.Helper()
	var output bytes.Buffer
	previous := ObjectValueLog.Writer()
	ObjectValueLog.SetOutput(&output)
	t.Cleanup(func() { ObjectValueLog.SetOutput(previous) })
	return &output
}

// Issue #245: types.ObjectValueMust crashes the provider for each of these.
func TestObjectValueFillsInWhatIsMissing(t *testing.T) {
	output := captureLog(t)
	values := map[string]attr.Value{"text": types.StringValue("kept"), "flag": nil}

	object := ObjectValue(objectValueTestTypes, values)

	require.False(t, object.IsUnknown())
	require.Len(t, object.Attributes(), len(objectValueTestTypes))
	for name, value := range object.Attributes() {
		require.True(t, objectValueTestTypes[name].Equal(value.Type(context.Background())), name)
		require.Equal(t, name != "text", value.IsNull(), name)
	}
	lines := strings.Split(strings.TrimSpace(output.String()), "\n")
	require.Len(t, lines, len(objectValueTestTypes)-1)
	for _, line := range lines {
		require.True(t, strings.HasPrefix(line, "[WARN] "), line)
	}
	require.Len(t, values, 2, "the caller's map must not change")
}

func TestObjectValueCorrectsWhatDoesNotFit(t *testing.T) {
	for name, test := range map[string]struct {
		attribute string
		value     attr.Value
	}{
		"undeclared attribute": {"other", types.StringValue("b")},
		"undeclared null":      {"other", nil},
		"wrong type":           {"count", types.StringValue("1")},
		"wrong element type":   {"tags", types.SetNull(types.Int64Type)},
		"list for a set":       {"tags", types.ListNull(types.StringType)},
		"wrong object":         {"single", types.ObjectNull(map[string]attr.Type{"other": types.StringType})},
		"nested value missing": {"single", types.Object{}},
	} {
		t.Run(name, func(t *testing.T) {
			output := captureLog(t)
			values := map[string]attr.Value{}
			for attribute, attributeType := range objectValueTestTypes {
				values[attribute] = NullValue(attributeType)
			}
			values["text"] = types.StringValue("kept")
			values[test.attribute] = test.value

			object := ObjectValue(objectValueTestTypes, values)

			require.False(t, object.IsNull() || object.IsUnknown())
			require.Len(t, object.Attributes(), len(objectValueTestTypes))
			require.Equal(t, types.StringValue("kept"), object.Attributes()["text"])
			for attribute, value := range object.Attributes() {
				require.True(t, objectValueTestTypes[attribute].Equal(value.Type(context.Background())), attribute)
			}
			require.Equal(t, 1, strings.Count(output.String(), "\n"))
			require.Contains(t, output.String(), test.attribute)
		})
	}
}

func TestObjectValueKeepsACompleteObject(t *testing.T) {
	output := captureLog(t)
	attributeTypes := map[string]attr.Type{"text": types.StringType, "flag": types.BoolType, "count": types.Int64Type}
	values := map[string]attr.Value{"text": types.StringValue(""), "flag": types.BoolUnknown(), "count": types.Int64Null()}

	require.Equal(t, types.ObjectValueMust(attributeTypes, values), ObjectValue(attributeTypes, values))
	require.Empty(t, output.String())
}
