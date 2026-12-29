package schemas

import (
	"context"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/stretchr/testify/require"
)

func testLifecycleText(t *testing.T, validate func(string) bool, valid, invalid []string) {
	t.Helper()
	for _, value := range valid {
		require.False(t, validate(value), "%q", value)
	}
	for _, value := range invalid {
		require.True(t, validate(value), "%q", value)
	}
}

func TestLifecycleNameValidator(t *testing.T) {
	validate := func(value string) bool {
		resp := &validator.StringResponse{}
		lifecycleNameValidator{}.ValidateString(context.Background(), validator.StringRequest{ConfigValue: types.StringValue(value)}, resp)
		return resp.Diagnostics.HasError()
	}

	// Octopus keeps the surrounding white space of a lifecycle name as written, so padding is valid. A name that
	// is "all" once trimmed derives the reserved slug "all", so the padded form is refused too. The length is
	// counted the way .NET counts it, in UTF-16 code units.
	testLifecycleText(t, validate,
		[]string{"Release cadence", " padded name ", strings.Repeat("a", 200), strings.Repeat("☃", 200), strings.Repeat("🀄", 100)},
		[]string{"", "   ", "all", "ALL", "All", " all ", " ALL\t", strings.Repeat("a", 201), strings.Repeat("☃", 201), strings.Repeat("🀄", 101)},
	)
}

func TestLifecyclePhaseNameValidator(t *testing.T) {
	validate := func(value string) bool {
		resp := &validator.StringResponse{}
		lifecyclePhaseNameValidator{}.ValidateString(context.Background(), validator.StringRequest{ConfigValue: types.StringValue(value)}, resp)
		return resp.Diagnostics.HasError()
	}

	// Octopus trims the phase name as it stores it, so padding is valid, but a phase named with white space alone
	// would be stored with an empty name, and a padded "all" is stored as the reserved name.
	testLifecycleText(t, validate,
		[]string{"Production", " padded phase ", strings.Repeat("p", 200), strings.Repeat("🀄", 100)},
		[]string{"", "   ", "\t\n", "all", "ALL", " all ", strings.Repeat("p", 201), strings.Repeat("🀄", 101)},
	)
}

func TestLifecycleDescriptionValidator(t *testing.T) {
	validate := func(value string) bool {
		resp := &validator.StringResponse{}
		lifecycleDescriptionValidator{}.ValidateString(context.Background(), validator.StringRequest{ConfigValue: types.StringValue(value)}, resp)
		return resp.Diagnostics.HasError()
	}

	// The provider keeps the configured spelling of a description Octopus trims, so padding and white space alone
	// are valid; only the 10240-character limit is enforced, counted in UTF-16 code units.
	testLifecycleText(t, validate,
		[]string{"", "How often we ship", " padded ", "   ", strings.Repeat("d", 10240), strings.Repeat("🀄", 5120)},
		[]string{strings.Repeat("d", 10241), strings.Repeat("🀄", 5121)},
	)
}

func TestLifecycleTextValidatorsSkipUnknown(t *testing.T) {
	for name, validate := range map[string]func(types.String) bool{
		"name":        func(v types.String) bool { return runLifecycleStringValidator(lifecycleNameValidator{}, v) },
		"phase name":  func(v types.String) bool { return runLifecycleStringValidator(lifecyclePhaseNameValidator{}, v) },
		"description": func(v types.String) bool { return runLifecycleStringValidator(lifecycleDescriptionValidator{}, v) },
	} {
		require.False(t, validate(types.StringUnknown()), "%s: unknown", name)
		require.False(t, validate(types.StringNull()), "%s: null", name)
	}
}

func runLifecycleStringValidator(v any, value types.String) bool {
	resp := &validator.StringResponse{}
	switch typed := v.(type) {
	case lifecycleNameValidator:
		typed.ValidateString(context.Background(), validator.StringRequest{ConfigValue: value}, resp)
	case lifecyclePhaseNameValidator:
		typed.ValidateString(context.Background(), validator.StringRequest{ConfigValue: value}, resp)
	case lifecycleDescriptionValidator:
		typed.ValidateString(context.Background(), validator.StringRequest{ConfigValue: value}, resp)
	}
	return resp.Diagnostics.HasError()
}