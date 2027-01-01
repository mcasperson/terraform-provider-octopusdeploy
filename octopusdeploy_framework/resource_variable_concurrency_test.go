package octopusdeploy_framework

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/variables"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/stretchr/testify/require"
)

// Tests for issue #29: a variable set is written whole, so another client that writes it at the same time can remove a
// variable that was just written. The proxy stands in for the other client, because the real race depends on timing.

// variableSetProxy forwards everything to Octopus, and hands the next write of a variable set to intercept.
type variableSetProxy struct {
	*httptest.Server
	mutex     sync.Mutex
	intercept func(w http.ResponseWriter, set variables.VariableSet, forward func(http.ResponseWriter))
	writes    []variables.VariableSet
}

func newVariableSetProxy(t *testing.T) *variableSetProxy {
	t.Helper()
	target, err := url.Parse(os.Getenv("OCTOPUS_URL"))
	require.NoError(t, err)

	reverse := httputil.NewSingleHostReverseProxy(target)
	proxy := &variableSetProxy{}
	proxy.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPut || !strings.Contains(r.URL.Path, "/variables/") {
			reverse.ServeHTTP(w, r)
			return
		}

		body, _ := io.ReadAll(r.Body)
		r.Body = io.NopCloser(bytes.NewReader(body))
		var set variables.VariableSet
		_ = json.Unmarshal(body, &set)

		proxy.mutex.Lock()
		intercept := proxy.intercept
		proxy.intercept = nil
		proxy.writes = append(proxy.writes, set)
		proxy.mutex.Unlock()

		if intercept == nil {
			reverse.ServeHTTP(w, r)
			return
		}
		intercept(w, set, func(w http.ResponseWriter) { reverse.ServeHTTP(w, r) })
	}))
	t.Cleanup(proxy.Close)
	return proxy
}

func (p *variableSetProxy) next(intercept func(w http.ResponseWriter, set variables.VariableSet, forward func(http.ResponseWriter))) {
	p.mutex.Lock()
	defer p.mutex.Unlock()
	p.intercept = intercept
	p.writes = nil
}

func (p *variableSetProxy) providerConfig(space *TestSpace) string {
	return fmt.Sprintf("provider \"octopusdeploy\" {\naddress = %q\nspace_id = %q\n}\n", p.URL, space.ID)
}

// answerAsStored is what a client sees whose write is overwritten: Octopus reports success, and the change is not there.
func answerAsStored(w http.ResponseWriter, set variables.VariableSet) {
	set.Version++
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(set)
}

// writeAsAnotherClient changes the only variable set of the space.
func writeAsAnotherClient(space *TestSpace, edit func(set *variables.VariableSet)) error {
	owners, err := space.Client.LibraryVariableSets.GetAll()
	if err != nil {
		return err
	}
	set, err := variables.GetAll(space.Client, space.ID, owners[0].GetID())
	if err != nil {
		return err
	}
	edit(&set)
	_, err = variables.Update(space.Client, space.ID, owners[0].GetID(), set)
	return err
}

func addForeignVariable(set *variables.VariableSet) {
	set.Variables = append(set.Variables, variables.NewVariable(fmt.Sprintf("foreign-%d", len(set.Variables))))
}

// checkStoredVariables compares name=value of everything in Octopus, and the IDs in the state with those in Octopus.
func checkStoredVariables(space *TestSpace, want ...string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		sets, err := allVariableSets(space)
		if err != nil {
			return err
		}
		got := []string{}
		names := map[string]string{}
		for _, set := range sets {
			for _, variable := range set.Variables {
				got = append(got, variable.Name+"="+variable.Value)
				names[variable.GetID()] = variable.Name
			}
		}
		if !sameMembers(got, want) {
			return fmt.Errorf("expected the variables %v in Octopus, got %v", want, got)
		}
		for address, state := range s.RootModule().Resources {
			if state.Type == "octopusdeploy_variable" && names[state.Primary.ID] != state.Primary.Attributes["name"] {
				return fmt.Errorf("%s has the ID of the variable %q", address, names[state.Primary.ID])
			}
		}
		return nil
	}
}

func sameMembers(a, b []string) bool {
	counts := map[string]int{}
	for _, value := range a {
		counts[value]++
	}
	for _, value := range b {
		counts[value]--
	}
	for _, count := range counts {
		if count != 0 {
			return false
		}
	}
	return true
}

func TestAccVariableSurvivesALostWrite(t *testing.T) {
	t.Parallel()
	space := NewTestSpace(t)
	proxy := newVariableSetProxy(t)
	owner := proxy.providerConfig(space) + variableTestOwner(space, "first")
	variable := func(value string) string {
		return variableTestConfig(space, "test", "first", "Example", fmt.Sprintf("value = %q", value))
	}
	lose := func() {
		proxy.next(func(w http.ResponseWriter, set variables.VariableSet, _ func(http.ResponseWriter)) {
			answerAsStored(w, set)
		})
	}

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{PreConfig: lose, Config: owner + variable("one"), Check: checkStoredVariables(space, "Example=one")},
			{PreConfig: lose, Config: owner + variable("two"), Check: checkStoredVariables(space, "Example=two")},
			{PreConfig: lose, Config: owner, Check: checkStoredVariables(space)},
		},
	})
}

// The set that Octopus keeps holds the variable of the other client, which used to be taken for the new one.
func TestAccVariableIsNotMistakenForThatOfAnotherClient(t *testing.T) {
	t.Parallel()
	space := NewTestSpace(t)
	proxy := newVariableSetProxy(t)
	config := proxy.providerConfig(space) + variableTestOwner(space, "first") + variableTestConfig(space, "test", "first", "Example", `value = "one"`)
	proxy.next(func(w http.ResponseWriter, set variables.VariableSet, _ func(http.ResponseWriter)) {
		if err := writeAsAnotherClient(space, addForeignVariable); err != nil {
			t.Error(err)
		}
		answerAsStored(w, set)
	})

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{Config: config, Check: checkStoredVariables(space, "Example=one", "foreign-0=")},
			{Config: config, ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()}}},
		},
	})
}

// Octopus refuses a write when the set has changed since it was read.
func TestAccVariableRepeatsARefusedWrite(t *testing.T) {
	t.Parallel()
	space := NewTestSpace(t)
	proxy := newVariableSetProxy(t)
	owner := proxy.providerConfig(space) + variableTestOwner(space, "first")
	variable := func(value string) string {
		return variableTestConfig(space, "test", "first", "Example", fmt.Sprintf("value = %q", value))
	}
	conflict := func() {
		proxy.next(func(w http.ResponseWriter, _ variables.VariableSet, forward func(http.ResponseWriter)) {
			if err := writeAsAnotherClient(space, addForeignVariable); err != nil {
				t.Error(err)
			}
			forward(w)
		})
	}

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{PreConfig: conflict, Config: owner + variable("one"), Check: checkStoredVariables(space, "Example=one", "foreign-0=")},
			{PreConfig: conflict, Config: owner + variable("two"), Check: checkStoredVariables(space, "Example=two", "foreign-0=", "foreign-2=")},
			{PreConfig: conflict, Config: owner, Check: checkStoredVariables(space, "foreign-0=", "foreign-2=", "foreign-3=")},
		},
	})
}

// The proxy between Terraform and Octopus gives up after Octopus stored the variable.
func TestAccVariableIsKeptWhenTheAnswerIsLost(t *testing.T) {
	t.Parallel()
	space := NewTestSpace(t)
	proxy := newVariableSetProxy(t)
	owner := proxy.providerConfig(space) + variableTestOwner(space, "first")
	config := owner + variableTestConfig(space, "test", "first", "Example", `value = "one"`)
	loseAnswer := func() {
		proxy.next(func(w http.ResponseWriter, _ variables.VariableSet, forward func(http.ResponseWriter)) {
			forward(httptest.NewRecorder())
			w.WriteHeader(http.StatusBadGateway)
		})
	}

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{PreConfig: loseAnswer, Config: config, Check: checkStoredVariables(space, "Example=one")},
			{PreConfig: loseAnswer, Config: owner, Check: checkStoredVariables(space)},
		},
	})
}

// Octopus never returns a secret, so the provider cannot see that it was lost. It writes it again when another client
// changed the set.
func TestAccVariableWritesASecretAgainAfterAForeignWrite(t *testing.T) {
	t.Parallel()
	space := NewTestSpace(t)
	proxy := newVariableSetProxy(t)
	config := func(secret string) string {
		return proxy.providerConfig(space) + variableTestOwner(space, "first") + strings.Replace(
			variableTestConfig(space, "test", "first", "Example", fmt.Sprintf("is_sensitive = true\nsensitive_value = %q", secret)),
			`"String"`, `"Sensitive"`, 1)
	}

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{Config: config("one")},
			{
				PreConfig: func() {
					proxy.next(func(w http.ResponseWriter, set variables.VariableSet, _ func(http.ResponseWriter)) {
						if err := writeAsAnotherClient(space, addForeignVariable); err != nil {
							t.Error(err)
						}
						for _, variable := range set.Variables {
							variable.Value = ""
						}
						answerAsStored(w, set)
					})
				},
				Config: config("two"),
				Check: func(s *terraform.State) error {
					// The first of these never reached Octopus.
					if len(proxy.writes) < 2 {
						return fmt.Errorf("expected the secret to be written again, got %d writes", len(proxy.writes))
					}
					if value := proxy.writes[1].Variables[0].Value; value != "two" {
						return fmt.Errorf("expected the new secret in the second write, got %q", value)
					}
					return checkStoredVariables(space, "Example=", "foreign-1=")(s)
				},
			},
			{
				// Without another client, one write is enough.
				PreConfig: func() { proxy.next(nil) },
				Config:    config("three"),
				Check: func(*terraform.State) error {
					if len(proxy.writes) != 1 {
						return fmt.Errorf("expected one write, got %d", len(proxy.writes))
					}
					return nil
				},
			},
		},
	})
}

// The real race: another client keeps changing the set during the apply.
func TestAccVariablesSurviveAnotherClient(t *testing.T) {
	t.Parallel()
	space := NewTestSpace(t)
	const count = 8
	config := func(value string, count int) string {
		return space.ProviderConfig() + variableTestOwner(space, "first") + strings.Replace(
			variableTestConfig(space, "test", "first", "example-${count.index}", fmt.Sprintf("value = %q", value)),
			"{", fmt.Sprintf("{\n  count = %d", count), 1)
	}

	var stop chan struct{}
	var other sync.WaitGroup
	start := func() {
		stop = make(chan struct{})
		other.Add(1)
		go func() {
			defer other.Done()
			for {
				select {
				case <-stop:
					return
				default:
					// A refused write is expected here.
					_ = writeAsAnotherClient(space, func(set *variables.VariableSet) {
						for _, variable := range set.Variables {
							if variable.Name == "foreign" {
								variable.Description += "."
								return
							}
						}
						set.Variables = append(set.Variables, variables.NewVariable("foreign"))
					})
				}
			}
		}()
	}
	check := func(value string, count int) resource.TestCheckFunc {
		return func(s *terraform.State) error {
			close(stop)
			other.Wait()
			// The other client loses writes as well, so its variable may be missing.
			if err := writeAsAnotherClient(space, func(set *variables.VariableSet) {
				kept := []*variables.Variable{}
				for _, variable := range set.Variables {
					if variable.Name != "foreign" {
						kept = append(kept, variable)
					}
				}
				set.Variables = kept
			}); err != nil {
				return err
			}
			want := []string{}
			for i := 0; i < count; i++ {
				want = append(want, fmt.Sprintf("example-%d=%s", i, value))
			}
			return checkStoredVariables(space, want...)(s)
		}
	}

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{Config: space.ProviderConfig() + variableTestOwner(space, "first")},
			{PreConfig: start, Config: config("one", count), Check: check("one", count)},
			{PreConfig: start, Config: config("two", count), Check: check("two", count)},
			{PreConfig: start, Config: config("two", 1), Check: check("two", 1)},
		},
	})
}
