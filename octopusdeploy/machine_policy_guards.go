package octopusdeploy

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"

	"github.com/hashicorp/go-cty/cty"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
)

const (
	tenSecondsNs    int64 = 10 * 1_000_000_000
	thirtyMinutesNs int64 = 30 * 60 * 1_000_000_000
	maxInt32              = math.MaxInt32
)

// guardMachinePolicySchema applies the plan-time checks for the machine policy
// resource schema. Octopus only answers these refusals when it stores a policy,
// which leaves the resource behind when a create fails, so the checks run while
// planning instead. The data source shares getMachinePolicySchema but
// setDataSchema clears every validator and diff suppressor from it, so the
// checks only ever apply to the resource.
func guardMachinePolicySchema(resourceSchema map[string]*schema.Schema) {
	// Octopus stores a padded name as it is configured, so padding is allowed;
	// a blank name, the name "all" in any case, and a name longer than 200
	// characters are all refused when the policy is stored.
	resourceSchema["name"].ValidateDiagFunc = validateAll(
		validation.ToDiagFunc(validation.All(
			validation.StringLenBetween(1, 200),
			validation.StringIsNotWhiteSpace,
			validation.StringNotInSlice([]string{"all"}, true),
		)),
	)
	resourceSchema["description"].ValidateDiagFunc = validation.ToDiagFunc(validation.StringLenBetween(0, 10240))

	// The connection settings are in nanoseconds, except the retry count.
	// Octopus requires the connect timeout to be at least 10 seconds and caps
	// the retry time limit and the polling request queue timeout at 30 minutes.
	// The retry count must be greater than 1 and is stored as an Int32, so a
	// larger value would be silently truncated by the provider. A sleep
	// interval of zero would be skipped by the expand and replaced with the one
	// second default, so the configuration would never converge.
	resourceSchema["connection_connect_timeout"].ValidateDiagFunc = validation.ToDiagFunc(
		nanosecondsBetween(tenSecondsNs, math.MaxInt64))
	resourceSchema["connection_retry_count_limit"].ValidateDiagFunc = validation.ToDiagFunc(
		validation.IntBetween(2, maxInt32))
	resourceSchema["connection_retry_sleep_interval"].ValidateDiagFunc = validation.ToDiagFunc(
		validation.IntBetween(1, math.MaxInt))
	resourceSchema["connection_retry_time_limit"].ValidateDiagFunc = validation.ToDiagFunc(
		nanosecondsBetween(tenSecondsNs, thirtyMinutesNs))
	resourceSchema["polling_request_queue_timeout"].ValidateDiagFunc = validation.ToDiagFunc(
		nanosecondsBetween(tenSecondsNs, thirtyMinutesNs))

	// Octopus answers the space ID in its own spelling and looks IDs up
	// case-insensitively, so a configuration that spells the space ID in another
	// case must not replace the policy on every apply.
	resourceSchema["space_id"].DiffSuppressFunc = suppressCaseDifference
}

// nanosecondsBetween is validation.IntBetween with limits that do not fit in the int of the 32-bit releases.
func nanosecondsBetween(minVal, maxVal int64) schema.SchemaValidateFunc {
	return func(value interface{}, name string) ([]string, []error) {
		nanoseconds, ok := value.(int)
		if !ok {
			return nil, []error{fmt.Errorf("expected type of %s to be integer", name)}
		}
		if int64(nanoseconds) < minVal || int64(nanoseconds) > maxVal {
			return nil, []error{fmt.Errorf("expected %s to be in the range (%d - %d), got %d", name, minVal, maxVal, nanoseconds)}
		}
		return nil, nil
	}
}

// cronSpellingEquivalent reports whether two cron expressions differ only in
// the way Octopus re-spells them. The server parses a cron expression and
// answers a canonical form of it - white space collapsed, month and day-of-week
// names in a canonical case - so a configuration that spells "JAN" or pads the
// expression plans an update forever unless the configured spelling is kept.
//
// A configuration whose month or day-of-week is a number, or a full name such
// as "monday", is not answered in the same spelling and still plans an update;
// the plan shows Octopus's canonical form, which the author can adopt.
func cronSpellingEquivalent(configured, stored string) bool {
	normalize := func(expression string) string {
		fields := strings.Fields(expression)
		for index, field := range fields {
			fields[index] = strings.ToLower(field)
		}
		return strings.Join(fields, " ")
	}

	return normalize(configured) == normalize(stored)
}

// machinePackageCacheRetentionPolicyCustomizeDiff refuses the Quantities
// retention shapes Octopus cannot store before it is asked to store them. A
// Quantities policy without units makes Octopus answer
// "Specified argument was out of the range of valid values. (Parameter
// 'resource')", without quantities it answers that the quantity must be a
// positive integer or -1, and a version count of zero or less is refused.
func machinePackageCacheRetentionPolicyCustomizeDiff(_ context.Context, d *schema.ResourceDiff, _ interface{}) error {
	config := d.GetRawConfig()
	if config.IsNull() || !config.IsKnown() || !config.Type().HasAttribute("machine_package_cache_retention_policy") {
		return nil
	}

	policies := config.GetAttr("machine_package_cache_retention_policy")
	if policies.IsNull() || !policies.IsKnown() {
		return nil
	}

	var problems []error
	for _, policy := range policies.AsValueSlice() {
		if !policy.IsKnown() || !policy.Type().HasAttribute("strategy") {
			continue
		}

		strategy := policy.GetAttr("strategy")
		if !strategy.IsKnown() || strategy.IsNull() || strategy.AsString() != "Quantities" {
			continue
		}

		for _, requirement := range []struct {
			attribute string
			check     func(value cty.Value) error
		}{
			{
				attribute: "package_unit",
				check:     requireNonEmptyRetentionString("package_unit"),
			},
			{
				attribute: "version_unit",
				check:     requireNonEmptyRetentionString("version_unit"),
			},
			{
				attribute: "quantity_of_packages_to_keep",
				check: func(value cty.Value) error {
					if value.IsNull() {
						return errors.New("quantity_of_packages_to_keep is required when strategy is Quantities")
					}
					if retentionQuantity(value) == 0 {
						return errors.New("quantity_of_packages_to_keep must be a positive integer or -1 to keep all packages")
					}
					return nil
				},
			},
			{
				attribute: "quantity_of_versions_to_keep",
				check: func(value cty.Value) error {
					if value.IsNull() {
						return errors.New("quantity_of_versions_to_keep is required when strategy is Quantities")
					}
					if retentionQuantity(value) <= 0 {
						return errors.New("quantity_of_versions_to_keep must be a positive integer")
					}
					return nil
				},
			},
		} {
			if !policy.Type().HasAttribute(requirement.attribute) {
				continue
			}

			value := policy.GetAttr(requirement.attribute)
			if !value.IsKnown() {
				// Planned as unknown; validated again during the apply, when
				// the value is known.
				continue
			}

			if err := requirement.check(value); err != nil {
				problems = append(problems, fmt.Errorf("%s: %w", requirement.attribute, err))
			}
		}
	}

	return errors.Join(problems...)
}

func requireNonEmptyRetentionString(attribute string) func(cty.Value) error {
	return func(value cty.Value) error {
		if value.IsNull() || value.AsString() == "" {
			return fmt.Errorf("%s is required when strategy is Quantities", attribute)
		}
		return nil
	}
}

// retentionQuantity reads a configured retention quantity as a number. The
// values are counts of packages and versions, well within the exact range of a
// float, so the accuracy of the conversion is not significant.
func retentionQuantity(value cty.Value) float64 {
	quantity, _ := value.AsBigFloat().Float64()
	return quantity
}
