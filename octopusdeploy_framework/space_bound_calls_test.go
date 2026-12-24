package octopusdeploy_framework

import (
	"encoding/json"
	"fmt"
	"go/ast"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

const (
	providerModule      = "github.com/OctopusDeploy/terraform-provider-octopusdeploy"
	octopusClientModule = "github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/client"
)

// The services of the client build their addresses from the space the provider was configured with. These calls do not,
// so they work for an entity of any space. Add an entry only when Octopus serves the route outside a space, or when the
// call follows a link of the entity.
var callsOfAnySpace = map[string]string{
	"CommunityActionTemplates.GetAll":         "the route has no space",
	"CommunityActionTemplates.GetByIDs":       "the route has no space",
	"CommunityActionTemplates.InstallToSpace": "takes the space",
	"Deployments.GetDeploymentSettings":       "follows a link of the project",
	"ScopedUserRoles.Add":                     "the route has no space",
	"ScopedUserRoles.DeleteByID":              "the route has no space",
	"ScopedUserRoles.GetByID":                 "the route has no space",
	"ScopedUserRoles.Update":                  "the route has no space",
	"Spaces.Add":                              "the route has no space",
	"Spaces.DeleteByID":                       "the route has no space",
	"Teams.Add":                               "the route has no space",
	"Teams.DeleteByID":                        "the route has no space",
	"Teams.Get":                               "the route has no space",
	"Teams.GetByID":                           "the route has no space",
	"Teams.GetScopedUserRoles":                "follows a link of the team",
	"Teams.Update":                            "the route has no space",
	"Tenants.GetVariables":                    "follows a link of the tenant",
	"Tenants.UpdateVariables":                 "follows a link of the tenant",
}

// Issue #265: `client.Projects.GetByID(id)` reads from the space of the provider, so a resource with a `space_id` of its
// own works until somebody points the provider at another space. The functions of the packages, such as
// `projects.GetByID(client, spaceID, id)`, take the space.
func TestNoCallIsBoundToTheSpaceOfTheProvider(t *testing.T) {
	checker := newSpaceBoundCallChecker(t)
	unused := map[string]bool{}
	for call := range callsOfAnySpace {
		unused[call] = true
	}

	for _, directory := range checker.directories {
		entries, err := os.ReadDir(directory)
		require.NoError(t, err)
		sources := map[string]any{}
		for _, entry := range entries {
			if strings.HasSuffix(entry.Name(), ".go") && !strings.HasSuffix(entry.Name(), "_test.go") {
				sources[filepath.Join(directory, entry.Name())] = nil
			}
		}
		for position, call := range checker.find(t, sources) {
			delete(unused, call)
			if _, ok := callsOfAnySpace[call]; !ok {
				t.Errorf("%s: client.%s uses the space of the provider, not the one of the resource. Call the function of the "+
					"package that takes a space ID instead, for example projects.GetByID(client, spaceID, id)", position, call)
			}
		}
	}
	for call := range unused {
		t.Errorf("nothing calls client.%s any more, remove it from callsOfAnySpace", call)
	}
}

// Every way to reach a service that the provider could use, and what looks like one and is not.
func TestSpaceBoundCallsAreFound(t *testing.T) {
	const source = `package example

import (
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/client"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/projects"
)

type config struct{ Client *client.Client }
type resource struct{ *config }
type service = client.Client
type wrapper struct{ service }
type model struct{ Projects lookup }
type lookup struct{}

func (lookup) GetByID(string) {}

func (r *resource) read(octopus *client.Client, data model, all map[string]*client.Client) {
	octopus.Projects.GetByID("1")                      // Projects.GetByID
	r.Client.Feeds.DeleteByID("1")                     // Feeds.DeleteByID
	r.config.Client.Accounts.Add(nil)                  // Accounts.Add
	(octopus).Environments.GetAll()                    // Environments.GetAll
	(*octopus).Channels.GetByID("1")                   // Channels.GetByID
	all["a"].Tenants.GetByID("1")                      // Tenants.GetByID
	wrapper{}.Lifecycles.GetByID("1")                  // Lifecycles.GetByID
	func() *client.Client { return octopus }().Machines.GetByName("1") // Machines.GetByName
	read := octopus.Runbooks.GetByID                   // Runbooks.GetByID
	service := octopus.TagSets                         // TagSets
	service.GetByID("1")
	func(any) {}(octopus.Workers)                      // Workers
	_, _ = read("1")

	projects.GetByID(octopus, "Spaces-2", "1")
	data.Projects.GetByID("1")
	_ = octopus.GetSpaceID()
	_ = octopus.HttpSession()
}
`
	checker := newSpaceBoundCallChecker(t)
	want := map[string]string{}
	for i, line := range strings.Split(source, "\n") {
		if _, call, ok := strings.Cut(line, "// "); ok {
			want[fmt.Sprintf("example.go:%d", i+1)] = call
		}
	}
	require.Len(t, want, 11)
	require.Equal(t, want, checker.find(t, map[string]any{"example.go": source}))
}

type spaceBoundCallChecker struct {
	files       *token.FileSet
	importer    types.Importer
	services    map[types.Object]bool
	directories []string
}

func newSpaceBoundCallChecker(t *testing.T) *spaceBoundCallChecker {
	t.Helper()
	// The compiled packages that go test has built already
	command := exec.Command("go", "list", "-export", "-deps", "-buildvcs=false", "-json=ImportPath,Export,Dir", providerModule+"/...")
	var stderr strings.Builder
	command.Stderr = &stderr
	output, err := command.Output()
	require.NoError(t, err, stderr.String())

	checker := &spaceBoundCallChecker{files: token.NewFileSet(), services: map[types.Object]bool{}}
	exports := map[string]string{}
	for decoder := json.NewDecoder(strings.NewReader(string(output))); ; {
		var listed struct{ ImportPath, Export, Dir string }
		if err := decoder.Decode(&listed); err == io.EOF {
			break
		} else {
			require.NoError(t, err)
		}
		exports[listed.ImportPath] = listed.Export
		if listed.ImportPath == providerModule || strings.HasPrefix(listed.ImportPath, providerModule+"/") {
			checker.directories = append(checker.directories, listed.Dir)
		}
	}
	require.Greater(t, len(checker.directories), 5)

	checker.importer = importer.ForCompiler(checker.files, "gc", func(path string) (io.ReadCloser, error) { return os.Open(exports[path]) })
	clientPackage, err := checker.importer.Import(octopusClientModule)
	require.NoError(t, err)
	client := clientPackage.Scope().Lookup("Client").Type().Underlying().(*types.Struct)
	for i := range client.NumFields() {
		if field := client.Field(i); field.Exported() {
			checker.services[field] = true
		}
	}
	require.Greater(t, len(checker.services), 50)
	return checker
}

// find answers every use of a service of the client, such as `Projects.GetByID`, by its position. A service that is not
// called right away has no method in the answer, so it is never allowed.
func (c *spaceBoundCallChecker) find(t *testing.T, sources map[string]any) map[string]string {
	t.Helper()
	var parsed []*ast.File
	for name, source := range sources {
		file, err := parser.ParseFile(c.files, name, source, parser.SkipObjectResolution)
		require.NoError(t, err)
		parsed = append(parsed, file)
	}
	info := &types.Info{Selections: map[*ast.SelectorExpr]*types.Selection{}}
	_, err := (&types.Config{Importer: c.importer}).Check("example", c.files, parsed, info)
	require.NoError(t, err)

	found := map[string]string{}
	for _, file := range parsed {
		ast.Inspect(file, func(node ast.Node) bool {
			selector, ok := node.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			position := c.files.Position(selector.Sel.Pos())
			line := fmt.Sprintf("%s:%d", position.Filename, position.Line)
			if service, ok := ast.Unparen(selector.X).(*ast.SelectorExpr); ok && c.isService(info, service) {
				found[line] = service.Sel.Name + "." + selector.Sel.Name
				return true
			}
			if _, known := found[line]; !known && c.isService(info, selector) {
				found[line] = selector.Sel.Name
			}
			return true
		})
	}
	return found
}

func (c *spaceBoundCallChecker) isService(info *types.Info, selector *ast.SelectorExpr) bool {
	selection := info.Selections[selector]
	return selection != nil && c.services[selection.Obj()]
}
