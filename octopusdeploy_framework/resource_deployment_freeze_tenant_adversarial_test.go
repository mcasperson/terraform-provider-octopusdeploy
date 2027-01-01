package octopusdeploy_framework

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/deploymentfreezes"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/newclient"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
	"github.com/stretchr/testify/require"
)

const tenantScopeAddress = "octopusdeploy_deployment_freeze_tenant.test"

// tenantScopeTest has two tenants that are connected to one project in two environments.
type tenantScopeTest struct {
	*freezeTest
	space        *TestSpace
	project      string
	tenants      []string
	environments []string
}

func newTenantScopeTest(t *testing.T) *tenantScopeTest {
	f := &tenantScopeTest{freezeTest: newFreezeTest(t), space: NewTestSpace(t)}
	create := func(kind string, body map[string]any) string {
		t.Helper()
		created, err := newclient.Post[struct{ ID string }](octoClient.HttpSession(), "/api/"+f.space.ID+"/"+kind, body)
		require.NoError(t, err)
		return created.ID
	}
	for _, name := range []string{"First", "Second"} {
		f.environments = append(f.environments, create("environments", map[string]any{"Name": name}))
	}
	f.project = create("projects", map[string]any{"Name": "Project", "LifecycleId": f.space.LifecycleID, "ProjectGroupId": f.space.ProjectGroupID, "TenantedDeploymentMode": "Tenanted"})
	for _, name := range []string{"First", "Second"} {
		f.tenants = append(f.tenants, create("tenants", map[string]any{"Name": name, "ProjectEnvironments": map[string]any{f.project: f.environments}}))
	}
	return f
}

// connect gives every tenant these environments of the project.
func (f *tenantScopeTest) connect(t *testing.T, tenant int, environments ...string) {
	t.Helper()
	path := "/api/" + f.space.ID + "/tenants/" + f.tenants[tenant]
	document, err := newclient.Get[map[string]any](octoClient.HttpSession(), path)
	require.NoError(t, err)
	(*document)["ProjectEnvironments"] = map[string]any{f.project: environments}
	_, err = newclient.Put[map[string]any](octoClient.HttpSession(), path, *document)
	require.NoError(t, err)
}

func (f *tenantScopeTest) with(scopes string) string {
	return providerSpaceConfig(f.space.ID) + f.config("start = \"2040-01-01T00:00:00Z\"\nend = \"2040-01-02T00:00:00Z\"") + scopes
}

func (f *tenantScopeTest) scope(name string, tenant, environment string, extra ...string) string {
	return fmt.Sprintf(`
resource "octopusdeploy_deployment_freeze_tenant" %q {
  deploymentfreeze_id = octopusdeploy_deployment_freeze.test.id
  tenant_id           = %q
  project_id          = %q
  environment_id      = %q
  %s
}
`, name, tenant, f.project, environment, strings.Join(extra, "\n"))
}

// held lists the scopes in Octopus, each as the index of the tenant and that of the environment.
func (f *tenantScopeTest) held() ([]string, error) {
	freeze, err := getDeploymentFreeze(octoClient, f.id)
	if err != nil {
		return nil, err
	}
	got := []string{}
	for _, scope := range freeze.TenantProjectEnvironmentScope {
		got = append(got, fmt.Sprint(slices.Index(f.tenants, scope.TenantId), slices.Index(f.environments, scope.EnvironmentId)))
	}
	slices.Sort(got)
	return got, nil
}

func (f *tenantScopeTest) holds(want ...string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		if err := f.saveID(s); err != nil {
			return err
		}
		got, err := f.held()
		if err == nil && !slices.Equal(got, want) {
			err = fmt.Errorf("the freeze should have the scopes %v, got %v", want, got)
		}
		return err
	}
}

// add adds a scope the way another client does.
func (f *tenantScopeTest) add(t *testing.T, tenant, environment int) {
	t.Helper()
	f.change(t, func(document map[string]any) {
		scopes, _ := document["TenantProjectEnvironmentScope"].([]any)
		document["TenantProjectEnvironmentScope"] = append(scopes, map[string]any{"TenantId": f.tenants[tenant], "ProjectId": f.project, "EnvironmentId": f.environments[environment]})
	})
}

func tenantScopeAction(action plancheck.ResourceActionType) resource.ConfigPlanChecks {
	return resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(tenantScopeAddress, action)}}
}

// Octopus answers its own spelling of an ID. The scope was then not found, so every apply added a copy, and a destroy
// reported success and left the tenant frozen.
func TestAccDeploymentFreezeTenantIDsInAnotherCase(t *testing.T) {
	t.Parallel()
	f := newTenantScopeTest(t)
	config := f.with(f.scope("test", strings.ToLower(f.tenants[0]), strings.ToUpper(f.environments[0])))
	f.run(t,
		resource.TestStep{Config: config, Check: f.holds("0 0")},
		resource.TestStep{Config: config, ConfigPlanChecks: tenantScopeAction(plancheck.ResourceActionNoop), Check: f.holds("0 0")},
		resource.TestStep{
			// The copy that the old version of the provider added has to go too.
			PreConfig: func() { f.add(t, 0, 0) },
			Config:    f.with(""),
			Check:     f.holds(),
		},
	)
}

// The destroy comes last with create_before_destroy, and removed the scope that was just written.
func TestAccDeploymentFreezeTenantSurvivesItsReplacement(t *testing.T) {
	t.Parallel()
	f := newTenantScopeTest(t)
	config := f.with(f.scope("test", f.tenants[0], f.environments[0], "lifecycle {\ncreate_before_destroy = true\n}"))
	f.run(t,
		resource.TestStep{Config: config, Check: f.holds("0 0")},
		resource.TestStep{Config: config, Taint: []string{tenantScopeAddress}, ConfigPlanChecks: tenantScopeAction(plancheck.ResourceActionCreateBeforeDestroy), Check: f.holds("0 0")},
	)
}

// A replacement removed the old scope before Octopus refused the new one.
func TestAccDeploymentFreezeTenantMovesInPlace(t *testing.T) {
	t.Parallel()
	f := newTenantScopeTest(t)
	f.run(t,
		resource.TestStep{Config: f.with(f.scope("test", f.tenants[0], f.environments[0])), Check: f.holds("0 0")},
		resource.TestStep{Config: f.with(f.scope("test", "Tenants-999999999", f.environments[0])), ExpectError: regexp.MustCompile(`do\s+not\s+exist`)},
		resource.TestStep{
			PreConfig: func() {
				held, err := f.held()
				require.NoError(t, err)
				require.Equal(t, []string{"0 0"}, held, "the tenant should still be frozen")
			},
			Config:           f.with(f.scope("test", f.tenants[1], f.environments[1]) + f.scope("other", f.tenants[0], f.environments[0])),
			ConfigPlanChecks: tenantScopeAction(plancheck.ResourceActionUpdate),
			Check:            f.holds("0 0", "1 1"),
		},
		// Two resources that swap their scopes must not remove the scope of each other.
		resource.TestStep{Config: f.with(f.scope("test", f.tenants[0], f.environments[0]) + f.scope("other", f.tenants[1], f.environments[1])), Check: f.holds("0 0", "1 1")},
		resource.TestStep{Config: f.with(f.scope("test", f.tenants[0], f.environments[0])), Check: f.holds("0 0")},
		// Nothing takes the old place here, so the move has to remove the old scope. The plan already shows the new ID.
		resource.TestStep{
			Config: f.with(f.scope("test", f.tenants[0], f.environments[1])),
			ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
				plancheck.ExpectResourceAction(tenantScopeAddress, plancheck.ResourceActionUpdate),
				plancheck.ExpectKnownValue(tenantScopeAddress, tfjsonpath.New("id"),
					knownvalue.StringRegexp(regexp.MustCompile(":"+f.environments[1]+"$"))),
			}},
			Check: f.holds("0 1"),
		},
	)
}

func TestAccDeploymentFreezeTenantDrift(t *testing.T) {
	t.Parallel()
	f := newTenantScopeTest(t)
	config := f.with(f.scope("test", f.tenants[0], f.environments[0]))
	f.run(t,
		resource.TestStep{Config: config, Check: f.holds("0 0")},
		resource.TestStep{
			PreConfig: func() {
				f.change(t, func(document map[string]any) { document["TenantProjectEnvironmentScope"] = []any{} })
				f.add(t, 1, 1)
			},
			// The scope stays in the state, because Octopus also hides it from a user who cannot view the tenant.
			Config: config, ConfigPlanChecks: tenantScopeAction(plancheck.ResourceActionUpdate), Check: f.holds("0 0", "1 1"),
		},
		resource.TestStep{Config: config, ConfigPlanChecks: tenantScopeAction(plancheck.ResourceActionNoop)},
	)
}

// Octopus checks every tenant scope in every write. Each destroy was refused because of the other scope, also when repeated.
func TestAccDeploymentFreezeTenantOfDisconnectedTenants(t *testing.T) {
	t.Parallel()
	f := newTenantScopeTest(t)
	scopes := f.scope("test", f.tenants[0], f.environments[0]) + f.scope("other", f.tenants[1], f.environments[0])
	f.run(t,
		resource.TestStep{Config: f.with(scopes), Check: f.holds("0 0", "1 0")},
		resource.TestStep{
			PreConfig: func() {
				f.connect(t, 0, f.environments[1])
				f.connect(t, 1, f.environments[1])
			},
			Config: f.with(""), Check: f.holds(),
		},
	)
}

// A scope that still blocks deployments must not be dropped from the state while Octopus keeps it.
func TestAccDeploymentFreezeTenantNextToADisconnectedTenant(t *testing.T) {
	t.Parallel()
	f := newTenantScopeTest(t)
	config := f.with(f.scope("test", f.tenants[0], f.environments[0]))
	f.run(t,
		resource.TestStep{Config: config, Check: f.holds("0 0")},
		resource.TestStep{
			PreConfig: func() {
				f.add(t, 1, 0)
				f.connect(t, 1, f.environments[1])
			},
			Config: f.with(""), ExpectError: regexp.MustCompile(`refuses\s+every\s+change`),
		},
		resource.TestStep{
			PreConfig: func() { f.connect(t, 1, f.environments...) },
			Config:    config, ConfigPlanChecks: tenantScopeAction(plancheck.ResourceActionNoop), Check: f.holds("0 0", "1 0"),
		},
	)
}

func TestAccDeploymentFreezeTenantImport(t *testing.T) {
	t.Parallel()
	f := newTenantScopeTest(t)
	config := f.with(f.scope("test", f.tenants[0], f.environments[0]))
	const format = "Expected <deployment-freeze-id>:<tenant-id>:<project-id>:<environment-id>"
	imported := func(id func() string, want string) resource.TestStep {
		step := resource.TestStep{Config: config, ResourceName: tenantScopeAddress, ImportState: true, ImportStateIdFunc: func(*terraform.State) (string, error) { return id(), nil }}
		if want == "" {
			step.ImportStateVerify = true
		} else {
			step.ExpectError = regexp.MustCompile(strings.ReplaceAll(want, " ", `\s+`))
		}
		return step
	}
	id := func(tenant int) string {
		return strings.Join([]string{f.id, f.tenants[tenant], f.project, f.environments[0]}, ":")
	}
	f.run(t,
		resource.TestStep{Config: config, Check: f.holds("0 0")},
		imported(func() string { return id(0) }, ""),
		imported(func() string { return strings.ToLower(id(0)) }, ""),
		imported(func() string { return id(1) }, "has no scope for"),
		imported(func() string { return f.id }, format),
		imported(func() string { return id(0) + ":x" }, format),
	)
}

func TestAccDeploymentFreezeTenantOfADeletedFreeze(t *testing.T) {
	t.Parallel()
	f := newTenantScopeTest(t)
	f.run(t,
		resource.TestStep{Config: f.with(f.scope("test", f.tenants[0], f.environments[0])), Check: f.holds("0 0")},
		resource.TestStep{
			Config: f.with(f.scope("test", f.tenants[1], f.environments[0])),
			ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{betweenPlanAndApply(func() error {
				return newclient.Delete(octoClient.HttpSession(), deploymentFreezePath(f.id))
			})}},
			ExpectError: regexp.MustCompile(`does\s+not\s+exist`),
		},
		resource.TestStep{Config: f.with(f.scope("test", f.tenants[1], f.environments[0])), Check: f.holds("1 0")},
	)
}

func TestAccDeploymentFreezeTenantRefusesInvalidValues(t *testing.T) {
	t.Parallel()
	for name, test := range map[string]struct{ freeze, tenant, project, environment, want string }{
		"freeze":      {"DeploymentFreezes-1?x=1", "Tenants-1", "Projects-1", "Environments-1", "must be the ID of a deployment freeze"},
		"tenant slug": {"DeploymentFreezes-1", "my-tenant", "Projects-1", "Environments-1", "must be the ID of a tenant"},
		"separator":   {"DeploymentFreezes-1", "Tenants-1:Projects-1", "Projects-1", "Environments-1", "must be the ID of a tenant"},
		"project":     {"DeploymentFreezes-1", "Tenants-1", " Projects-1", "Environments-1", "must be the ID of a project"},
		"environment": {"DeploymentFreezes-1", "Tenants-1", "Projects-1", "", "must be the ID of an environment"},
	} {
		t.Run(name, func(t *testing.T) {
			resource.Test(t, resource.TestCase{
				PreCheck:                 func() { TestAccPreCheck(t) },
				ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
				Steps: []resource.TestStep{{
					Config: fmt.Sprintf("resource \"octopusdeploy_deployment_freeze_tenant\" \"test\" {\ndeploymentfreeze_id = %q\ntenant_id = %q\nproject_id = %q\nenvironment_id = %q\n}",
						test.freeze, test.tenant, test.project, test.environment),
					PlanOnly: true, ExpectError: regexp.MustCompile(strings.ReplaceAll(test.want, " ", `\s+`)),
				}},
			})
		})
	}
}

// tenantFreezeServer holds one freeze. Like Octopus, it refuses a write that leaves a scope of a disconnected tenant. intercept
// runs before each write and can change the freeze or refuse the write.
type tenantFreezeServer struct {
	*deploymentFreezeTenantResource
	lock         sync.Mutex
	scopes       []deploymentfreezes.TenantProjectEnvironment
	disconnected []string
	intercept    func(write int) (refusal string)
	writes       int
}

func newTenantFreezeServer(t *testing.T, tenants ...string) *tenantFreezeServer {
	s := &tenantFreezeServer{intercept: func(int) string { return "" }}
	for _, tenant := range tenants {
		s.scopes = append(s.scopes, deploymentfreezes.TenantProjectEnvironment(tenantScope(tenant)))
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.lock.Lock()
		defer s.lock.Unlock()
		w.Header().Set("Content-Type", "application/json")
		if _, tenant, found := strings.Cut(r.URL.Path, "/tenants/"); found {
			connections := map[string][]string{"Projects-1": {"Environments-1"}}
			if slices.Contains(s.disconnected, tenant) {
				connections = map[string][]string{"Projects-1": {"Environments-2"}}
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"Id": tenant, "ProjectEnvironments": connections})
			return
		}
		if !strings.HasPrefix(r.URL.Path, "/api/deploymentfreezes/") {
			_, _ = w.Write([]byte(`{"Version":"2099.1.1","Id":"Spaces-1","Name":"Default","Items":[{"Id":"Spaces-1","Name":"Default","IsDefault":true}],"Links":{"Self":"/api","Spaces":"/api/spaces{/id}"}}`))
			return
		}
		if r.Method == http.MethodPut {
			var request struct {
				TenantProjectEnvironmentScope []deploymentfreezes.TenantProjectEnvironment
			}
			_ = json.NewDecoder(r.Body).Decode(&request)
			s.writes++
			refusal := s.intercept(s.writes)
			for _, scope := range request.TenantProjectEnvironmentScope {
				if refusal == "" && slices.Contains(s.disconnected, scope.TenantId) {
					refusal = "Invalid tenant-project-environment combinations: Tenant '" + scope.TenantId + "' is not connected to environment 'Environments-1' for project 'Projects-1'"
				}
			}
			if refusal != "" {
				w.WriteHeader(http.StatusBadRequest)
				_ = json.NewEncoder(w).Encode(map[string]any{"ErrorMessage": "There was a problem with your request.", "Errors": []string{refusal}})
				return
			}
			s.scopes = request.TenantProjectEnvironmentScope
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"Id": "DeploymentFreezes-1", "Name": "Freeze", "Start": "2040-01-01T00:00:00Z", "End": "2040-01-02T00:00:00Z", "TenantProjectEnvironmentScope": s.scopes})
	}))
	t.Cleanup(server.Close)
	config := &Config{Address: server.URL, ApiKey: "API-AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA", SpaceID: "Spaces-1"}
	require.Empty(t, config.SetOctopus(t.Context()).Errors())
	s.deploymentFreezeTenantResource = &deploymentFreezeTenantResource{Config: config}
	return s
}

func tenantScope(tenant string) freezeTenantScope {
	return freezeTenantScope{TenantId: tenant, ProjectId: "Projects-1", EnvironmentId: "Environments-1"}
}

func (s *tenantFreezeServer) held() []string {
	s.lock.Lock()
	defer s.lock.Unlock()
	tenants := []string{}
	for _, scope := range s.scopes {
		tenants = append(tenants, scope.TenantId)
	}
	slices.Sort(tenants)
	return tenants
}

// Two Terraform runs that add scopes to one freeze lost up to half of them.
func TestDeploymentFreezeTenantScopeIsNotLostToAnotherClient(t *testing.T) {
	t.Parallel()
	t.Run("refused write", func(t *testing.T) {
		s := newTenantFreezeServer(t)
		s.intercept = func(write int) string {
			if write > 1 {
				return ""
			}
			s.scopes = append(s.scopes, deploymentfreezes.TenantProjectEnvironment(tenantScope("Tenants-2")))
			return "Modification failed because submitted data was out of date. Refresh the document and try again."
		}
		require.NoError(t, s.writeTenantScope(t.Context(), "DeploymentFreezes-1", tenantScope("Tenants-1"), nil))
		require.Equal(t, []string{"Tenants-1", "Tenants-2"}, s.held())
	})
	t.Run("overwritten change", func(t *testing.T) {
		s := newTenantFreezeServer(t)
		time.AfterFunc(freezeSettleTime/2, func() {
			s.lock.Lock()
			defer s.lock.Unlock()
			s.scopes = []deploymentfreezes.TenantProjectEnvironment{deploymentfreezes.TenantProjectEnvironment(tenantScope("Tenants-2"))}
		})
		require.NoError(t, s.writeTenantScope(t.Context(), "DeploymentFreezes-1", tenantScope("Tenants-1"), nil))
		require.Equal(t, []string{"Tenants-1", "Tenants-2"}, s.held())
	})
}

// The published example created the scope and the connection of the tenant at the same time, and failed in 7 of 12 runs.
func TestDeploymentFreezeTenantWaitsForTheConnection(t *testing.T) {
	t.Parallel()
	s := newTenantFreezeServer(t)
	s.disconnected = []string{"Tenants-1"}
	time.AfterFunc(700*time.Millisecond, func() {
		s.lock.Lock()
		defer s.lock.Unlock()
		s.disconnected = nil
	})
	require.NoError(t, s.writeTenantScope(t.Context(), "DeploymentFreezes-1", tenantScope("Tenants-1"), nil))
	require.Equal(t, []string{"Tenants-1"}, s.held())

	s.disconnected = []string{"Tenants-2"}
	require.ErrorContains(t, s.writeTenantScope(t.Context(), "DeploymentFreezes-1", tenantScope("Tenants-2"), nil), "octopusdeploy_tenant_project")
}

// With -parallelism=1 the removals run one after the other, and the last one has to take the others with it.
func TestDeploymentFreezeTenantRemovesDisconnectedTenantsTogether(t *testing.T) {
	t.Parallel()
	s := newTenantFreezeServer(t, "Tenants-1", "Tenants-2")
	s.disconnected = []string{"Tenants-1", "Tenants-2"}

	diags := s.removeTenantScope(t.Context(), "DeploymentFreezes-1", tenantScope("Tenants-1"))
	require.False(t, diags.HasError())
	require.Len(t, diags, 1, "the scope is still in Octopus")
	require.Equal(t, []string{"Tenants-1", "Tenants-2"}, s.held())

	require.Empty(t, s.removeTenantScope(t.Context(), "DeploymentFreezes-1", tenantScope("Tenants-2")))
	require.Empty(t, s.held())
}

func TestDeploymentFreezeTenantKeepsAScopeOfTheSameRun(t *testing.T) {
	t.Parallel()
	s := newTenantFreezeServer(t, "Tenants-1", "Tenants-2")
	first, second := tenantScope("Tenants-1"), tenantScope("Tenants-2")

	require.NoError(t, s.writeTenantScope(t.Context(), "DeploymentFreezes-1", second, &first))
	require.NoError(t, s.writeTenantScope(t.Context(), "DeploymentFreezes-1", tenantScope("Tenants-3"), &second))
	require.Equal(t, []string{"Tenants-2", "Tenants-3"}, s.held(), "the scopes of count that move up by one")

	writes := s.writes
	require.Empty(t, s.removeTenantScope(t.Context(), "DeploymentFreezes-1", tenantScope("tenants-2")))
	require.Equal(t, []string{"Tenants-2", "Tenants-3"}, s.held())
	require.Equal(t, writes, s.writes)

	// A scope can also be destroyed first and then be created by a renamed resource.
	require.Empty(t, s.removeTenantScope(t.Context(), "DeploymentFreezes-1", first))
	require.NoError(t, s.writeTenantScope(t.Context(), "DeploymentFreezes-1", first, nil))
	require.NoError(t, s.writeTenantScope(t.Context(), "DeploymentFreezes-1", tenantScope("Tenants-4"), nil))
	require.Equal(t, []string{"Tenants-1", "Tenants-2", "Tenants-3", "Tenants-4"}, s.held())
}

// Octopus lets the deployment of a frozen tenant succeed while this toggle is off.
func TestDeploymentFreezeTenantWarnsWhenOctopusDoesNotCheckTenants(t *testing.T) {
	for name, test := range map[string]struct {
		toggles  map[string]bool
		warnings int
	}{
		"off":      {map[string]bool{deploymentFreezePreconditionToggle: false}, 1},
		"on":       {map[string]bool{deploymentFreezePreconditionToggle: true}, 0},
		"retired":  {map[string]bool{"other": false}, 0},
		"unlisted": {nil, 0},
	} {
		t.Run(name, func(t *testing.T) {
			require.Len(t, (&deploymentFreezeTenantResource{Config: &Config{FeatureToggles: test.toggles}}).warnAboutUncheckedTenants(), test.warnings)
		})
	}
}
