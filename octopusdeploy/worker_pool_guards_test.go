package octopusdeploy

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/client"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/workerpools"
	"github.com/hashicorp/go-cty/cty"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestValidateWorkerPoolName(t *testing.T) {
	for _, valid := range []string{"a", " a ", "a.b", "Hosted Ubuntu", strings.Repeat("é", 50), " " + strings.Repeat("a", 50) + " "} {
		assert.Empty(t, validateWorkerPoolName(valid, cty.Path{}), "%q", valid)
	}
	for _, invalid := range []string{"", " ", "all", " ALL ", ".", "..", ". .", "a/b", "a{b", "a}b", strings.Repeat("a", 51), strings.Repeat("😀", 26)} {
		assert.True(t, validateWorkerPoolName(invalid, cty.Path{}).HasError(), "%q", invalid)
	}
}

func TestCheckWorkerType(t *testing.T) {
	types := []*workerpools.DynamicWorkerPoolType{{Type: "Ubuntu2404"}, {Type: "Ubuntu3004"}}
	assert.NoError(t, checkWorkerType(types, "Ubuntu3004"))
	assert.ErrorContains(t, checkWorkerType(types, "ubuntu3004"), "Ubuntu2404, Ubuntu3004")
	assert.ErrorContains(t, checkWorkerType(nil, "Ubuntu3004"), "Octopus Cloud")
	assert.True(t, validateWorkerType(" Ubuntu2404", cty.Path{}).HasError())
	assert.True(t, validateWorkerType("", cty.Path{}).HasError())
	assert.Empty(t, validateWorkerType("Ubuntu3004", cty.Path{}))
}

func TestWarnAboutDeprecatedWorkerType(t *testing.T) {
	now := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
	past, future := now.AddDate(0, -1, 0), now.AddDate(0, 1, 0)
	types := []*workerpools.DynamicWorkerPoolType{{Type: "Old", DeprecationDateUtc: &past, EndOfLifeDateUtc: &future}, {Type: "Later", DeprecationDateUtc: &future}, {Type: "New"}}
	warnings := warnAboutDeprecatedWorkerType(types, "Old", now)
	require.Len(t, warnings, 1)
	assert.Contains(t, warnings[0].Detail, "2026-07-01")
	assert.Empty(t, warnAboutDeprecatedWorkerType(types, "Later", now))
	assert.Empty(t, warnAboutDeprecatedWorkerType(types, "New", now))
}

// fakeWorkerPools answers one refusal after the other, and then accepts the writes.
type fakeWorkerPools struct {
	mutex    sync.Mutex
	refusals []string
	defaults int
	active   int
	overlaps int
	writes   int
}

func (f *fakeWorkerPools) client(t *testing.T) *client.Client {
	t.Helper()
	workerPoolDelay = time.Millisecond
	t.Cleanup(func() { workerPoolDelay = time.Second })
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		answer := func(status int, body any) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(status)
			_ = json.NewEncoder(w).Encode(body)
		}
		if r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/workerpools") {
			items := []map[string]any{}
			for i := 0; i < f.defaults; i++ {
				items = append(items, map[string]any{"Id": fmt.Sprintf("WorkerPools-%d", i), "Name": "pool", "WorkerPoolType": "StaticWorkerPool", "IsDefault": true})
			}
			answer(http.StatusOK, map[string]any{"Items": items})
			return
		}
		if r.Method == http.MethodGet {
			answer(http.StatusOK, map[string]any{"Application": "Octopus Deploy", "Version": "2026.4.1", "Links": map[string]any{}, "Id": "Spaces-1", "Name": "Default"})
			return
		}
		f.mutex.Lock()
		f.writes++
		f.active++
		if f.active > 1 {
			f.overlaps++
		}
		refusal := ""
		if len(f.refusals) > 0 {
			refusal, f.refusals = f.refusals[0], f.refusals[1:]
		}
		f.mutex.Unlock()
		time.Sleep(2 * time.Millisecond)
		f.mutex.Lock()
		f.active--
		f.mutex.Unlock()
		if refusal == "404" {
			answer(http.StatusNotFound, map[string]any{"ErrorMessage": "Resource is not found"})
		} else if refusal != "" {
			answer(http.StatusBadRequest, map[string]any{"ErrorMessage": "There was a problem with your request.", "Errors": []string{refusal}})
		} else {
			answer(http.StatusOK, map[string]any{})
		}
	}))
	t.Cleanup(server.Close)
	address, err := url.Parse(server.URL)
	require.NoError(t, err)
	octopus, err := client.NewClient(nil, address, "API-FAKEFAKEFAKEFAKEFAKEFAKEFAKE", "Spaces-1")
	require.NoError(t, err)
	return octopus
}

func TestWorkerPoolWritesWaitForAnotherPool(t *testing.T) {
	const isDefault = "The default worker pool cannot be deleted"
	repeated := func(message string, count int) []string {
		return strings.Split(strings.TrimSuffix(strings.Repeat(message+"|", count), "|"), "|")
	}
	for name, test := range map[string]struct {
		refusals []string
		defaults int
		writes   int
		message  string
	}{
		"another pool becomes the default": {refusals: repeated(isDefault, 3), writes: 4},
		"no other pool":                    {refusals: repeated(isDefault, 50), defaults: 1, writes: workerPoolAttempts, message: "always needs a default"},
		"two defaults":                     {refusals: repeated(workerPoolMustStayDefault, 50), defaults: 2, writes: workerPoolAttempts, message: "more than one default"},
		"the renamed resource goes away":   {refusals: repeated(workerPoolNameTaken, 3), writes: 4},
		"another refusal":                  {refusals: []string{"in use"}, writes: 1, message: "in use"},
		"already gone":                     {refusals: []string{"404"}, writes: 1},
	} {
		t.Run(name, func(t *testing.T) {
			fake := &fakeWorkerPools{refusals: test.refusals, defaults: test.defaults}
			err := deleteWorkerPool(context.Background(), fake.client(t), "Spaces-1", "WorkerPools-1")
			if test.message == "" {
				assert.NoError(t, err)
			} else {
				assert.ErrorContains(t, err, test.message)
			}
			assert.Equal(t, test.writes, fake.writes)
		})
	}
}

// Two pools that become the default at the same moment both stay it, and Octopus can't repair that.
func TestWorkerPoolWritesDoNotOverlap(t *testing.T) {
	fake := &fakeWorkerPools{}
	octopus := fake.client(t)
	var group sync.WaitGroup
	for i := 0; i < 10; i++ {
		group.Add(1)
		spaceID := []string{"", "Spaces-1", "spaces-1"}[i%3]
		go func() {
			defer group.Done()
			assert.NoError(t, deleteWorkerPool(context.Background(), octopus, spaceID, "WorkerPools-1"))
		}()
	}
	group.Wait()
	assert.Equal(t, 10, fake.writes)
	assert.Zero(t, fake.overlaps)
}

func TestImportDynamicWorkerPool(t *testing.T) {
	for id, valid := range map[string]bool{"WorkerPools-1": true, "Spaces-2:workerpools-1": true, "all": false, "../environments": false, "Spaces-2:": false, ":WorkerPools-1": false, "a:b:WorkerPools-1": false} {
		d := schema.TestResourceDataRaw(t, getDynamicWorkerPoolSchema(), map[string]any{})
		d.SetId(id)
		_, err := importDynamicWorkerPool(context.Background(), d, nil)
		assert.Equal(t, valid, err == nil, "%q: %v", id, err)
	}
}
