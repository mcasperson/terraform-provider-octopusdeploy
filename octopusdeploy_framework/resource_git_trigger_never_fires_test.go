package octopusdeploy_framework

import (
	"fmt"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/filters"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/triggers"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
)

// The plan-time validators refuse the shapes Octopus refuses, stores in a form
// the configuration never wrote, or keeps in a form that can never fire. Every
// case below fails while planning, before any trigger reaches Octopus.
func TestAccGitTriggerRefusesValuesOctopusWouldStoreOrRefuse(t *testing.T) {
	t.Parallel()
	space := NewTestSpace(t)

	for _, test := range []struct {
		name    string
		trigger gitTriggerSpaceTest
		want    string
	}{
		{name: "the reserved name", trigger: gitTriggerSpaceTest{project: "first", slug: "run", name: "all"}, want: "Invalid Trigger Name"},
		{name: "the reserved name once trimmed", trigger: gitTriggerSpaceTest{project: "first", slug: "run", name: " all "}, want: "Invalid Trigger Name"},
		{name: "a name of nothing but white space", trigger: gitTriggerSpaceTest{project: "first", slug: "run", name: "   "}, want: "Invalid Trigger Name"},
		{name: "a name longer than Octopus stores", trigger: gitTriggerSpaceTest{project: "first", slug: "run", name: strings.Repeat("n", 201)}, want: "length must be at most 200"},
		{name: "a description longer than Octopus stores", trigger: gitTriggerSpaceTest{project: "first", slug: "run", description: `description = "` + strings.Repeat("d", 10241) + `"`}, want: "Invalid Trigger Description"},
		{name: "a path pattern the matcher throws on", trigger: gitTriggerSpaceTest{project: "first", slug: "run", includePaths: `["[unterminated"]`}, want: "Invalid Path Pattern"},
		{name: "an excluded path pattern the matcher throws on", trigger: gitTriggerSpaceTest{project: "first", slug: "run", includePaths: `["src/**", "{a"]`}, want: "Invalid Path Pattern"},
	} {
		t.Run(test.name, func(t *testing.T) {
			resource.Test(t, resource.TestCase{
				PreCheck:                 func() { TestAccPreCheck(t) },
				ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
				Steps: []resource.TestStep{{
					Config:      test.trigger.config(space),
					ExpectError: regexp.MustCompile(test.want),
				}},
			})
		})
	}
}

// The glob validator refuses only what the matcher itself throws on, so every
// pattern below - across segments, single segments, sets, alternatives,
// separators and the two grammar rules that look like bugs and are not - applies
// and round-trips through Octopus as written.
func TestAccGitTriggerAcceptsPatternsTheMatcherParses(t *testing.T) {
	t.Parallel()
	space := NewTestSpace(t)
	patterns := `["src/**", "*.cs", "{a,b}", "[abc]", "a/**/c.txt", "?.txt", "src/{a,b}/**/*.{cs,vb}"]`
	want := []string{"src/**", "*.cs", "{a,b}", "[abc]", "a/**/c.txt", "?.txt", "src/{a,b}/**/*.{cs,vb}"}

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: gitTriggerSpaceTest{project: "first", slug: "run", includePaths: patterns}.config(space),
				Check: testAccCheckGitTriggerInSpace("octopusdeploy_git_trigger.test", space, func(trigger *triggers.ProjectTrigger) error {
					filter, ok := trigger.Filter.(*filters.GitTriggerFilter)
					if !ok {
						return fmt.Errorf("the trigger is not a Git trigger")
					}
					if len(filter.Sources) != 1 {
						return fmt.Errorf("expected one source, got %d", len(filter.Sources))
					}
					if got := filter.Sources[0].IncludeFilePaths; !reflect.DeepEqual(got, want) {
						return fmt.Errorf("include paths came back %v, want %v", got, want)
					}
					return nil
				}),
			},
		},
	})
}

// Octopus stores a trigger watching a disabled step, or a step restricted to
// other channels, because it checks a source only for the existence of its step
// and git dependency when the trigger is written. The guards warn instead of
// refusing - refusing would break configurations Octopus itself accepts - and
// the apply must still succeed, on the create and on every refresh that follows.
func TestAccGitTriggerAppliesForShapesThatNeverFire(t *testing.T) {
	t.Parallel()
	space := NewTestSpace(t)

	for _, test := range []struct {
		name    string
		trigger gitTriggerSpaceTest
	}{
		{name: "a disabled step", trigger: gitTriggerSpaceTest{project: "first", slug: "run", stepDisabled: true}},
		{name: "a step restricted to other channels", trigger: gitTriggerSpaceTest{project: "first", slug: "run", stepChannels: "[octopusdeploy_channel.other_first.id]"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			resource.Test(t, resource.TestCase{
				PreCheck:                 func() { TestAccPreCheck(t) },
				ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
				Steps: []resource.TestStep{
					{Config: test.trigger.config(space)},
					{
						Config: test.trigger.config(space),
						ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
							plancheck.ExpectResourceAction("octopusdeploy_git_trigger.test", plancheck.ResourceActionNoop),
						}},
					},
				},
			})
		})
	}
}
