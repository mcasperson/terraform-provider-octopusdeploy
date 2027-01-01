package octopusdeploy_framework

import (
	"bytes"
	"context"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/actions"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/channels"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/filters"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/machines"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/projects"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/resources"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/runbooks"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/triggers"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/stretchr/testify/require"
)

// objectMappers holds every function that builds an object with util.ObjectValue.
var objectMappers = map[string]any{
	"flattenAutoDeployReleaseOverrides":                    flattenAutoDeployReleaseOverrides,
	"flattenBuildInformationCommits":                       flattenBuildInformationCommits,
	"flattenBuildInformationWorkItems":                     flattenBuildInformationWorkItems,
	"flattenChannelCustomFieldDefinitions":                 flattenChannelCustomFieldDefinitions,
	"flattenChannelGitResourceRules":                       flattenChannelGitResourceRules,
	"flattenChannelRule":                                   flattenChannelRule,
	"flattenChannelRuleDeploymentActionPackage":            flattenChannelRuleDeploymentActionPackage,
	"flattenConnectivityPolicy":                            flattenConnectivityPolicy,
	"flattenDeploymentActionGitDependencies":               flattenDeploymentActionGitDependencies,
	"flattenDeploymentActionPackage":                       flattenDeploymentActionPackage,
	"flattenExternalFeedCreateReleaseTriggerForDataSource": flattenExternalFeedCreateReleaseTriggerForDataSource,
	"flattenGitTriggerForDataSource":                       flattenGitTriggerForDataSource,
	"keepChannelRuleSpelling": func(rule *channels.ChannelRule) types.Object {
		answered := flattenChannelRule(rule)
		return keepChannelRuleSpelling(answered, answered)
	},
	"flattenInsightsReport": func(report *insightsReport) types.List {
		var state schemas.InsightsReportResourceModel
		flattenInsightsReport(report, &state)
		return state.EnvironmentGroups
	},
	"flattenJiraServiceManagementExtensionSettings":      flattenJiraServiceManagementExtensionSettings,
	"flattenLibraryVariableSets":                         flattenLibraryVariableSets,
	"flattenLifecyclesForDatasource":                     flattenLifecyclesForDatasource,
	"flattenLifecyclesForDatasourceDeprecated":           flattenLifecyclesForDatasourceDeprecated,
	"flattenPhasesForDataSource":                         flattenPhasesForDataSource,
	"flattenPhasesForDataSourceDeprecated":               flattenPhasesForDataSourceDeprecated,
	"flattenProjectDeploymentTargetTriggerForDataSource": flattenProjectDeploymentTargetTriggerForDataSource,
	"flattenProjectScheduledTriggerForDataSource":        flattenProjectScheduledTriggerForDataSource,
	"flattenProjectIcon":                                 flattenProjectIcon,
	"flattenImportedProjectTemplate":                     flattenImportedProjectTemplate,
	"flattenProjectTemplate":                             flattenProjectTemplate,
	"flattenProjectTemplateForDataSource":                flattenProjectTemplateForDataSource,
	"flattenProjectTemplatePackage":                      flattenProjectTemplatePackage,
	"flattenReleaseCreationStrategy":                     flattenReleaseCreationStrategy,
	"flattenResourcePhases":                              flattenResourcePhases,
	"flattenResourcePhasesDeprecated":                    flattenResourcePhasesDeprecated,
	"flattenResourceRetention":                           flattenResourceRetention,
	"flattenResourceRetentionWithoutStrategy":            flattenResourceRetentionWithoutStrategy,
	"flattenRetentionForDataSource":                      flattenRetentionForDataSource,
	"flattenRetentionWithoutStrategyForDataSource":       flattenRetentionWithoutStrategyForDataSource,
	"flattenRolloutGroupFeatureFlags":                    flattenRolloutGroupFeatureFlags,
	"flattenRunbookSnapshotSelectedGitResources":         flattenRunbookSnapshotSelectedGitResources,
	"flattenRunbookSnapshotSelectedPackages":             flattenRunbookSnapshotSelectedPackages,
	"flattenServerNodeForDataSource":                     flattenServerNodeForDataSource,
	"flattenServiceNowExtensionSettings":                 flattenServiceNowExtensionSettings,
	"flattenTagSets":                                     flattenTagSets,
	"flattenTeamsChannels":                               flattenTeamsChannels,
	"flattenTemplates":                                   flattenTemplates,
	"flattenVersioningStrategy":                          flattenVersioningStrategy,
	"flattenWebhookTriggerForDataSource":                 flattenWebhookTriggerForDataSource,
	"mapExternalSecurityGroupsResourceToState":           mapExternalSecurityGroupsResourceToState,
	"mapFreezeToAttribute":                               mapFreezeToAttribute,
	"mapGitDependenciesToState":                          mapGitDependenciesToState,
	"mapPackageReferencesToState":                        mapPackageReferencesToState,
	"mapUserRoleSetResourceToState":                      mapUserRoleSetResourceToState,
	"platformHubFeedOidcAuthenticationValueFromModel":    platformHubFeedOidcAuthenticationValueFromModel,
	"FlattenFeed":                                        schemas.FlattenFeed,
	"FlattenPollingTentacleWorker":                       schemas.FlattenPollingTentacleWorker,
	"FlattenScriptModule":                                schemas.FlattenScriptModule,
	"FlattenTemplates":                                   schemas.FlattenTemplates,
	"FlattenTenant":                                      schemas.FlattenTenant,
	"FlattenWorker":                                      schemas.FlattenWorker,
	"MapFromConnectivityPolicy":                          schemas.MapFromConnectivityPolicy,
	"MapFromDisplaySettings":                             schemas.MapFromDisplaySettings,
	"MapFromLegacyRunbookRetentionPolicy":                schemas.MapFromLegacyRunbookRetentionPolicy,
	"MapFromRunbookRetentionPolicy":                      schemas.MapFromRunbookRetentionPolicy,
	"MapFromSelectOptions":                               schemas.MapFromSelectOptions,
	"MapFromVariablePromptOptions":                       schemas.MapFromVariablePromptOptions,
	"MapFromVariableScope":                               schemas.MapFromVariableScope,
	"MapFromVariableScopeKeepingShape":                   schemas.MapFromVariableScopeKeepingShape,
	"MapIdentities":                                      schemas.MapIdentities,
	"MapIdentityClaims":                                  schemas.MapIdentityClaims,
	"MapJiraExtensionSettings":                           schemas.MapJiraExtensionSettings,
	"MapJiraServiceManagementExtensionSettings":          schemas.MapJiraServiceManagementExtensionSettings,
	"MapServiceNowExtensionSettings":                     schemas.MapServiceNowExtensionSettings,
	"MapTenantToTenantProject":                           schemas.MapTenantToTenantProject,

	// The data source only calls it for a project that has a strategy with a package.
	"flattenBuiltInTriggerForDataSource": func(strategy projects.ReleaseCreationStrategy) types.Object {
		if strategy.ReleaseCreationPackage == nil {
			return types.ObjectNull(schemas.BuiltInTriggerObjectType())
		}
		return flattenBuiltInTriggerForDataSource(&projects.Project{ReleaseCreationStrategy: &strategy})
	},
	"mapProjectVersioningStrategyToState": func(strategy *projects.VersioningStrategy) types.Object {
		state := schemas.ProjectVersioningStrategyModel{DonorPackage: types.ObjectUnknown(schemas.ProjectVersioningStrategyDonorPackageAttributeTypes())}
		mapProjectVersioningStrategyToState(strategy, &state)
		return state.DonorPackage
	},
}

// These need no entry of their own: a mapper above calls the first, and the others build the default of a schema.
// keepTemplateSpellings is reached through MapFromLibraryVariableSet, which the library variable set tests exercise.
var otherObjectBuilders = []string{
	"flattenScript",
	"gitCredentialRepositoryRestrictionAttribute",
	"keepTemplateSpellings",
	// Builds the API default of the parent environment deprovisioning rule, which the plan
	// modifier answers when the configuration leaves the rule out.
	"parentEnvironmentAutomaticDeprovisioningRuleDefault",
	"resourceActionContainerAttribute",
}

// Issue #245: a mapper that leaves out an attribute of its object crashed the provider. Each one gets what
// Octopus can answer at least, and an answer in which everything has a value. The log must stay empty as well,
// because util.ObjectValue fills in what a mapper forgot.
func TestObjectMappersSetEveryAttribute(t *testing.T) {
	for name, mapper := range objectMappers {
		for _, filled := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/filled=%t", name, filled), func(t *testing.T) {
				function := reflect.ValueOf(mapper)
				arguments := make([]reflect.Value, function.Type().NumIn())
				for i := range arguments {
					arguments[i] = answeredValue(function.Type().In(i), filled, 0)
				}
				requireCompleteObjects(t, func() []reflect.Value { return function.Call(arguments) })
			})
		}
	}
}

// The branches that depend on the kind of entity.
func TestObjectMappersSetEveryAttributeOfEachKind(t *testing.T) {
	kinds := map[string]func(filled bool) attr.Value{}
	add := func(name string, call func(filled bool) attr.Value) { kinds[name] = call }

	for _, controlType := range []resources.ControlType{resources.ControlTypeSelect, resources.ControlTypeCheckbox} {
		add("display settings "+string(controlType), func(filled bool) attr.Value {
			settings := answered[resources.DisplaySettings](filled)
			settings.ControlType = controlType
			return schemas.MapFromDisplaySettings(settings)
		})
	}
	for _, strategy := range []string{runbooks.RunbookRetentionStrategyCount, runbooks.RunbookRetentionStrategyForever, runbooks.RunbookRetentionStrategyDefault} {
		add("runbook retention "+strategy, func(filled bool) attr.Value {
			policy := answered[runbooks.RunbookRetentionPolicy](filled)
			policy.Strategy = strategy
			return schemas.MapFromRunbookRetentionPolicy(policy)
		})
	}
	for _, endpoint := range []machines.IEndpoint{
		nil,
		&machines.ListeningTentacleEndpoint{},
		machines.NewListeningTentacleEndpoint(&url.URL{Scheme: "https", Host: "localhost:10933"}, ""),
		&machines.PollingTentacleEndpoint{},
		&machines.SSHEndpoint{},
		&machines.KubernetesTentacleEndpoint{},
	} {
		add(fmt.Sprintf("worker %T %v", endpoint, endpoint), func(filled bool) attr.Value {
			worker := answered[machines.Worker](filled)
			worker.Endpoint = endpoint
			return schemas.FlattenWorker(worker)
		})
	}
	add("polling worker", func(filled bool) attr.Value {
		worker := answered[machines.Worker](filled)
		worker.Endpoint = answered[machines.PollingTentacleEndpoint](filled)
		value, ok := schemas.FlattenPollingTentacleWorker(worker)
		require.True(t, ok)
		return value
	})

	flattenTriggers := map[string]func(*triggers.ProjectTrigger) types.Object{
		"git":               flattenGitTriggerForDataSource,
		"deployment target": flattenProjectDeploymentTargetTriggerForDataSource,
		"scheduled":         flattenProjectScheduledTriggerForDataSource,
		"external feed":     flattenExternalFeedCreateReleaseTriggerForDataSource,
	}
	triggerActions := map[string]func(bool) actions.ITriggerAction{
		"create release":        func(filled bool) actions.ITriggerAction { return answered[actions.CreateReleaseAction](filled) },
		"deploy latest release": func(filled bool) actions.ITriggerAction { return answered[actions.DeployLatestReleaseAction](filled) },
		"deploy new release":    func(filled bool) actions.ITriggerAction { return answered[actions.DeployNewReleaseAction](filled) },
		"run runbook":           func(filled bool) actions.ITriggerAction { return answered[actions.RunRunbookAction](filled) },
		"auto deploy":           func(filled bool) actions.ITriggerAction { return answered[actions.AutoDeployAction](filled) },
	}
	triggerFilters := map[string]func(bool) filters.ITriggerFilter{
		"git":               func(filled bool) filters.ITriggerFilter { return answered[filters.GitTriggerFilter](filled) },
		"webhook":           func(filled bool) filters.ITriggerFilter { return answered[filters.WebhookTriggerFilter](filled) },
		"deployment target": func(filled bool) filters.ITriggerFilter { return answered[filters.DeploymentTargetFilter](filled) },
		"feed":              func(filled bool) filters.ITriggerFilter { return answered[filters.FeedTriggerFilter](filled) },
		"once daily": func(filled bool) filters.ITriggerFilter {
			return answered[filters.OnceDailyScheduledTriggerFilter](filled)
		},
		"continuous daily": func(filled bool) filters.ITriggerFilter {
			return answered[filters.ContinuousDailyScheduledTriggerFilter](filled)
		},
		"days per month": func(filled bool) filters.ITriggerFilter {
			return answered[filters.DaysPerMonthScheduledTriggerFilter](filled)
		},
		"cron": func(filled bool) filters.ITriggerFilter { return answered[filters.CronScheduledTriggerFilter](filled) },
	}
	for kind, flatten := range flattenTriggers {
		for actionName, action := range triggerActions {
			for filterName, filter := range triggerFilters {
				add(fmt.Sprintf("%s trigger/%s/%s", kind, actionName, filterName), func(filled bool) attr.Value {
					trigger := answered[triggers.ProjectTrigger](filled)
					trigger.Action = action(filled)
					trigger.Filter = filter(filled)
					return flatten(trigger)
				})
			}
		}
	}

	for name, call := range kinds {
		for _, filled := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/filled=%t", name, filled), func(t *testing.T) {
				requireCompleteObjects(t, func() []reflect.Value { return []reflect.Value{reflect.ValueOf(call(filled))} })
			})
		}
	}
}

// Keeps types.ObjectValueMust out of the provider, and the list of mappers complete.
func TestEveryObjectIsBuiltWithoutPanicking(t *testing.T) {
	t.Parallel()
	known := map[string]bool{}
	for name := range objectMappers {
		known[name] = false
	}
	for _, name := range otherObjectBuilders {
		known[name] = false
	}

	root, err := filepath.Abs("..")
	require.NoError(t, err)
	require.NoError(t, filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() && path != root && strings.HasPrefix(entry.Name(), ".") {
			return filepath.SkipDir
		}
		if entry.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		files := token.NewFileSet()
		file, err := parser.ParseFile(files, path, nil, 0)
		if err != nil {
			return err
		}
		for _, declaration := range file.Decls {
			ast.Inspect(declaration, func(node ast.Node) bool {
				selector, ok := node.(*ast.SelectorExpr)
				if !ok {
					return true
				}
				switch selector.Sel.Name {
				case "ObjectValueMust", "NewObjectValueMust":
					t.Errorf("%s: use util.ObjectValue, because %s crashes the provider when an attribute is missing", files.Position(node.Pos()), selector.Sel.Name)
				case "ObjectValue":
					if receiver, ok := selector.X.(*ast.Ident); !ok || receiver.Name != "util" {
						return true
					}
					name := "a package variable"
					if function, ok := declaration.(*ast.FuncDecl); ok {
						name = function.Name.Name
					}
					if _, ok := known[name]; !ok {
						t.Errorf("%s: add %s to objectMappers", files.Position(node.Pos()), name)
					}
					known[name] = true
				}
				return true
			})
		}
		return nil
	}))

	for name, found := range known {
		if !found {
			t.Errorf("%s no longer builds an object, remove it from the list", name)
		}
	}
}

func requireCompleteObjects(t *testing.T, call func() []reflect.Value) {
	t.Helper()
	var output bytes.Buffer
	previous := util.ObjectValueLog.Writer()
	util.ObjectValueLog.SetOutput(&output)
	defer util.ObjectValueLog.SetOutput(previous)

	var results []reflect.Value
	require.NotPanics(t, func() { results = call() })
	require.Empty(t, output.String())
	for _, result := range results {
		switch value := result.Interface().(type) {
		case attr.Value:
			requireKnown(t, value)
		case []attr.Value:
			for _, element := range value {
				requireKnown(t, element)
			}
		}
	}
}

func requireKnown(t *testing.T, value attr.Value) {
	t.Helper()
	terraformValue, err := value.ToTerraformValue(context.Background())
	require.NoError(t, err)
	require.True(t, terraformValue.IsFullyKnown(), "%s", value)
}

func answered[T any](filled bool) *T {
	return answeredValue(reflect.TypeFor[*T](), filled, 0).Interface().(*T)
}

// answeredValue returns a value of a type as the client can answer it: with nothing in it, or with every field set.
// A pointer to an entity is never nil, a list of entities has one element.
func answeredValue(valueType reflect.Type, filled bool, depth int) reflect.Value {
	value := reflect.New(valueType).Elem()
	if valueType == reflect.TypeFor[context.Context]() {
		return reflect.ValueOf(context.Background())
	}
	if valueType.Implements(reflect.TypeFor[attr.Value]()) || (depth > 0 && !filled) || depth > 8 {
		return value
	}

	switch valueType.Kind() {
	case reflect.Pointer:
		value.Set(reflect.New(valueType.Elem()))
		value.Elem().Set(answeredValue(valueType.Elem(), filled, depth+1))
	case reflect.Slice:
		value.Set(reflect.MakeSlice(valueType, 1, 1))
		element := answeredValue(valueType.Elem(), filled, depth+1)
		if element.Kind() == reflect.Pointer && element.IsNil() {
			element = reflect.New(valueType.Elem().Elem())
		}
		value.Index(0).Set(element)
	case reflect.Map:
		value.Set(reflect.MakeMap(valueType))
		value.SetMapIndex(answeredValue(valueType.Key(), true, depth+1), answeredValue(valueType.Elem(), filled, depth+1))
	case reflect.Struct:
		for i := 0; i < valueType.NumField(); i++ {
			fillField(value.Field(i), valueType.Field(i), filled, depth)
		}
	case reflect.String:
		value.SetString("text")
	case reflect.Bool:
		value.SetBool(true)
	case reflect.Int, reflect.Int16, reflect.Int32, reflect.Int64:
		value.SetInt(1)
	}
	return value
}

func fillField(field reflect.Value, description reflect.StructField, filled bool, depth int) {
	if field.CanSet() {
		field.Set(answeredValue(field.Type(), filled, depth+1))
		return
	}
	// The exported fields of an embedded type can be set, even when the type itself is not exported.
	if description.Anonymous && field.Kind() == reflect.Struct {
		for i := 0; i < field.NumField(); i++ {
			fillField(field.Field(i), field.Type().Field(i), filled, depth)
		}
	}
}
