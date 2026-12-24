package util

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/core"
	"github.com/hashicorp/terraform-plugin-framework-timetypes/timetypes"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func GetProviderName() string {
	return "octopusdeploy"
}

func GetTypeName(name string) string {
	return fmt.Sprintf("%s_%s", GetProviderName(), name)
}

func GetResourceSchemaDescription(resourceName string) string {
	return fmt.Sprintf("This resource manages %ss in Octopus Deploy.", resourceName)
}

func GetDataSourceDescription(resourceName string) string {
	return fmt.Sprintf("Provides information about existing %s.", resourceName)
}

func GetStringOrEmpty(tfAttr interface{}) string {
	if tfAttr == nil {
		return ""
	}
	return tfAttr.(string)
}

func ExpandStringList(list types.List) []string {
	return StringElements(list)
}

// StringElements returns every element of a list or set of strings, and an empty string
// for a null one. ElementsAs refuses the whole collection when a single element is null,
// which loses all the others when its diagnostics are dropped.
func StringElements(collection interface {
	attr.Value
	Elements() []attr.Value
}) []string {
	if collection.IsNull() || collection.IsUnknown() {
		return nil
	}
	elements := collection.Elements()
	result := make([]string, 0, len(elements))
	for _, element := range elements {
		if str, ok := element.(types.String); ok {
			result = append(result, str.ValueString())
		}
	}
	return result
}

func SetToStringArray(ctx context.Context, set types.Set) ([]string, diag.Diagnostics) {
	items := make([]types.String, 0, len(set.Elements()))
	diags := diag.Diagnostics{}
	diags.Append(set.ElementsAs(ctx, &items, true)...)
	if diags.HasError() {
		return nil, diags
	}
	convertedSet := make([]string, 0)
	for _, t := range items {
		convertedSet = append(convertedSet, t.ValueString())
	}
	return convertedSet, diags
}

func ConvertStringMapToAttrStringMap(strMap map[string]string) map[string]attr.Value {
	attrMap := make(map[string]attr.Value, len(strMap))
	for key, val := range strMap {
		attrMap[key] = types.StringValue(val)
	}
	return attrMap
}

func ConvertAttrStringMapToStringMap(attrMap map[string]attr.Value) map[string]string {
	nativeMap := make(map[string]string, len(attrMap))
	for key, val := range attrMap {
		if val.IsNull() {
			nativeMap[key] = ""
		} else {
			nativeMap[key] = val.(types.String).ValueString()
		}
	}
	return nativeMap
}

func FlattenStringList(list []string) types.List {
	if list == nil {
		return types.ListValueMust(types.StringType, make([]attr.Value, 0))
	}

	elements := make([]attr.Value, 0, len(list))
	for _, s := range list {
		elements = append(elements, types.StringValue(s))
	}
	return types.ListValueMust(types.StringType, elements)
}

func Ternary[T interface{}](condition bool, whenTrue T, whenFalse T) T {
	if condition {
		return whenTrue
	}
	return whenFalse
}

func ToValueSlice(slice []string) []attr.Value {
	values := make([]attr.Value, len(slice))
	for i, s := range slice {
		values[i] = types.StringValue(s)
	}
	return values
}

func StringOrNull(s string) types.String {
	if s == "" {
		return types.StringNull()
	}
	return types.StringValue(s)
}

func Map[T, V any](items []T, fn func(T) V) []V {
	result := make([]V, len(items))
	for i, t := range items {
		result[i] = fn(t)
	}
	return result
}

func GetIds(ids types.List) []string {
	var result = make([]string, 0, len(ids.Elements()))
	for _, id := range ids.Elements() {
		strVal, ok := id.(types.String)

		if !ok || strVal.IsNull() || strVal.IsUnknown() {
			continue
		}
		result = append(result, strVal.ValueString())
	}
	return result
}

func GetNumber(val types.Int64) int {
	v := 0
	if !val.IsNull() {
		v = int(val.ValueInt64())
	}

	return v
}

func ConvertMapToStringMap(ctx context.Context, values types.Map) (map[string]types.String, diag.Diagnostics) {
	stringValues := make(map[string]types.String, len(values.Elements()))
	diags := values.ElementsAs(ctx, &stringValues, false)
	if diags.HasError() {
		return nil, diags
	}

	return stringValues, diag.Diagnostics{}
}

func ConvertMapStringToMapAttrValue(m map[string]string) map[string]attr.Value {
	result := make(map[string]attr.Value, len(m))
	for k, v := range m {
		result[k] = types.StringValue(v)
	}
	return result
}

func ConvertMapStringArrayToMapAttrValue(ctx context.Context, m map[string][]string) (map[string]attr.Value, diag.Diagnostics) {
	var diags diag.Diagnostics
	result := make(map[string]attr.Value, len(m))
	for k, v := range m {
		values := make([]attr.Value, len(v))
		for i, s := range v {
			values[i] = types.StringValue(s)
		}
		result[k], diags = types.SetValueFrom(ctx, types.StringType, v)
	}

	return result, diags
}

func ConvertPropertiesToAttributeValuesMap(properties map[string]core.PropertyValue) (types.Map, diag.Diagnostics) {
	attributeValues := make(map[string]attr.Value, len(properties))
	for key, value := range properties {
		attributeValues[key] = types.StringValue(value.Value)
	}

	valuesMap, diags := types.MapValue(types.StringType, attributeValues)
	if diags.HasError() {
		return types.MapNull(types.StringType), diags
	}

	return valuesMap, diags
}

const sep = ":"

func BuildCompositeId(keys ...string) string {
	return strings.Join(keys, sep)
}

// SplitCompositeId splits an ID made by BuildCompositeId. An imported ID can be anything, so it is an error when a part
// is missing, empty or left over. The names describe the parts, such as SpaceID and TenantID.
func SplitCompositeId(id string, names ...string) ([]string, error) {
	parts := strings.Split(id, sep)
	valid := len(parts) == len(names)
	for _, part := range parts {
		valid = valid && strings.TrimSpace(part) != ""
	}
	if !valid {
		return nil, fmt.Errorf("incorrect identifier %q: expected %s", id, strings.Join(names, sep))
	}
	return parts, nil
}

func BuildStringSetOrEmpty(values []string) types.Set {
	if values == nil {
		return types.SetValueMust(types.StringType, []attr.Value{})
	} else {
		return types.SetValueMust(types.StringType, ToValueSlice(values))
	}
}

func ExpandStringSet(set types.Set) []string {
	if set.IsNull() || set.IsUnknown() {
		return nil
	}
	result := StringElements(set)
	if len(result) == 0 {
		return nil
	}
	return result
}

func FlattenStringSet(slice []string, currentSet types.Set) types.Set {
	if len(slice) == 0 && currentSet.IsNull() {
		return types.SetNull(types.StringType)
	}
	if slice == nil {
		return types.SetNull(types.StringType)
	}
	valueSlice := make([]attr.Value, len(slice))
	for i, s := range slice {
		valueSlice[i] = types.StringValue(s)
	}
	return types.SetValueMust(types.StringType, valueSlice)
}

func MergePropertyValues(ctx context.Context, properties map[string]core.PropertyValue, values types.Map) diag.Diagnostics {
	newValues := make(map[string]types.String, len(values.Elements()))
	diags := values.ElementsAs(ctx, &newValues, false)
	if diags.HasError() {
		return diags
	}

	for key, value := range newValues {
		if value.IsNull() {
			properties[key] = core.NewPropertyValue("", false)
		} else {
			properties[key] = core.NewPropertyValue(value.ValueString(), false)
		}
	}

	return diag.Diagnostics{}
}

func ConvertToPropertyValue(value types.String, sensitive bool) core.PropertyValue {
	if value.IsNull() {
		return core.NewPropertyValue("", sensitive)
	} else {
		return core.NewPropertyValue(value.ValueString(), sensitive)
	}
}

func GetStringPointer(s types.String) *string {
	if s.IsNull() {
		return nil
	}
	value := s.ValueString()
	return &value
}

func GetOptionalStringPointer(value types.String) *string {
	if value.IsNull() {
		return nil
	}
	str := value.ValueString()
	return &str
}
func MapOptionalStringValue(value string) types.String {
	if value == "" {
		return types.StringNull()
	}
	return types.StringValue(value)
}
func GetOptionalIntValue(value types.Int64) int {
	if value.IsNull() {
		return 0
	}
	return int(value.ValueInt64())
}

func MapOptionalIntValue(value int) types.Int64 {
	if value == 0 {
		return types.Int64Null()
	}
	return types.Int64Value(int64(value))
}

func GetOptionalString(value types.String) string {
	if value.IsNull() {
		return ""
	}
	return value.ValueString()
}

func CalculateStateTime(ctx context.Context, stateValue timetypes.RFC3339, updatedValue time.Time) (timetypes.RFC3339, diag.Diagnostics) {
	stateTime, diags := stateValue.ValueRFC3339Time()
	if diags.HasError() {
		return timetypes.RFC3339{}, diags
	}
	stateTimeUTC := timetypes.NewRFC3339TimeValue(stateTime.UTC())
	updatedValueUTC := updatedValue.UTC()
	valuesAreEqual, diags := stateTimeUTC.StringSemanticEquals(ctx, timetypes.NewRFC3339TimeValue(updatedValueUTC))
	if diags.HasError() {
		return timetypes.NewRFC3339Null(), diags
	}

	if valuesAreEqual {
		return stateValue, diags
	}

	location := stateTime.Location()
	newValue := timetypes.NewRFC3339TimeValue(updatedValueUTC.In(location))
	return newValue, diags
}

// SliceTransform takes an input collection, applies the transform function to each row, and returns the output.
// Known as 'map' in most other languages or 'Select' in C# Linq.
func SliceTransform[T any, TResult any](slice []T, transform func(item T) TResult) []TResult {
	var results []TResult = nil
	for _, item := range slice {
		results = append(results, transform(item))
	}
	return results
}

// SliceFilter takes an input collection and returns elements where `predicate` returns true
// Known as 'filter' in most other languages or 'Select' in C# Linq.
func SliceFilter[T any](slice []T, predicate func(item T) bool) []T {
	var results []T = nil
	for _, item := range slice {
		if predicate(item) {
			results = append(results, item)
		}
	}
	return results
}

// SliceContains returns true if it finds an item in the slice that is equal to the target
func SliceContains[T comparable](slice []T, target T) bool {
	for _, item := range slice {
		if item == target {
			return true
		}
	}
	return false
}

// SliceFind returns the first element from the slice where the predicate returns true, or nil if not found
func SliceFind[T any](slice []T, predicate func(T) bool) *T {
	for _, item := range slice {
		if predicate(item) {
			return &item
		}
	}
	return nil
}

// SameMembers reports whether two string slices hold the same members, ignoring their order and
// how often each member is repeated.
func SameMembers(a, b []string) bool {
	return containsAll(a, b) && containsAll(b, a)
}

func containsAll(items, wanted []string) bool {
	known := make(map[string]bool, len(items))
	for _, item := range items {
		known[item] = true
	}

	for _, item := range wanted {
		if !known[item] {
			return false
		}
	}

	return true
}

// StringSlicesEqual reports whether both slices hold the same values equally often, in any order. Use SameMembers when
// repeats do not matter.
func StringSlicesEqual(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}

	counts := make(map[string]int, len(a))
	for _, item := range a {
		counts[item]++
	}

	for _, item := range b {
		if counts[item] == 0 {
			return false
		}
		counts[item]--
	}

	return true
}
