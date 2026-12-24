package octopusdeploy_framework

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand"
	"strings"
	"time"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/client"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/newclient"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/variables"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/uritemplates"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal"
	internalErrors "github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal/errors"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

// A variable set is one document in Octopus, so every change to a variable reads and writes the whole set. Other clients
// do the same: another Terraform run, the portal, and Octopus itself when an environment, a channel, a runbook or a
// deployment target is deleted. Octopus treats two overlapping changes in one of two ways:
//
//   - The set changed after it was read here: the write is refused, and has to be repeated on the current set.
//   - Both writes are handled at the same moment: both succeed, and the last one silently removes the other.
//
// writeVariableSet handles both. internal.Mutex only covers the writes of this process.

// variableSetConflictMessage is part of the error for a write that is based on an older version of the set.
const variableSetConflictMessage = "another user has made changes to the variables"

const (
	// variableSetMaxConflicts limits how often a refused write is repeated.
	variableSetMaxConflicts = 30
	// variableSetMaxLosses limits how often a write that another client removed is repeated.
	variableSetMaxLosses = 10
	// variableSetMaxSecretRewrites limits how often a secret is written again because another client changed the set.
	variableSetMaxSecretRewrites = 3

	// variableSetSettleTime is how long an overlapping write can take to show up. Octopus needs 0.1 to 0.3 seconds for one.
	variableSetSettleTime = 500 * time.Millisecond
	// variableSetContendedSettleTime applies when other clients are changing the set. Their writes also overlap with each
	// other, so a set without this change can come back later: up to 0.9 seconds later with eight clients that never pause.
	variableSetContendedSettleTime = 2500 * time.Millisecond
	variableSetMaxBackoff          = 2 * time.Second
)

// variableSetChange describes a change to one variable of a set.
type variableSetChange struct {
	// edit applies the change to the current set. It reports false when the set already holds the change.
	edit func(set *variables.VariableSet) (bool, error)
	// stored receives the answer to the write, which is the set as this write left it.
	stored func(set *variables.VariableSet)
	// holds reports whether a set that was read later still has the change.
	holds func(set *variables.VariableSet) bool
	// writesSecret is true for a change to the value of an existing secret. Octopus never returns the value, so holds
	// cannot see that it was lost.
	writesSecret bool
}

// writeVariableSet applies a change to the variable set of an owner and makes sure that it stays there. It returns the
// space of the set.
//
// The write succeeded when unconfirmed is set, but Octopus could not be asked afterwards whether it is still there.
func writeVariableSet(ctx context.Context, octopus *client.Client, spaceID string, ownerID string, change variableSetChange) (space string, unconfirmed error, err error) {
	key := octopus.HttpSession().BaseURL.String() + "|" + strings.ToLower(spaceID+"|"+ownerID)
	conflicts, losses, secretRewrites := 0, 0, 0
	written := false

	for {
		var foreignWrites int
		var changed bool
		space, foreignWrites, changed, err = tryVariableSetWrite(octopus, key, spaceID, ownerID, change)

		if err != nil {
			if !isVariableSetConflict(err) && !internalErrors.IsTransientFailure(err) {
				return space, nil, err
			}
			if conflicts == variableSetMaxConflicts || ctx.Err() != nil {
				return space, nil, err
			}
			conflicts++
			tflog.Info(ctx, fmt.Sprintf("the variables of %s changed while they were written, trying again: %s", ownerID, err))
			waitFor(ctx, variableSetBackoff(conflicts))
			continue
		}

		if !changed && !written {
			return space, nil, nil
		}
		written = true

		// Wait without the mutex, so that the other variables of this run are written in the meantime.
		held, contended, unconfirmed := checkVariableSetChange(ctx, octopus, key, spaceID, ownerID, change, foreignWrites, variableSetSettleTime)
		if held && contended {
			held, _, unconfirmed = checkVariableSetChange(ctx, octopus, key, spaceID, ownerID, change, foreignWrites, variableSetContendedSettleTime)
		}
		if unconfirmed != nil {
			return space, unconfirmed, nil
		}

		if !held {
			losses++
			if losses == variableSetMaxLosses {
				return space, nil, fmt.Errorf("another client keeps changing the same variable of %s: the change was written %d times and was gone each time", ownerID, losses)
			}
			tflog.Warn(ctx, fmt.Sprintf("another client overwrote the variables of %s, writing the change again", ownerID))
			waitFor(ctx, variableSetBackoff(losses))
			continue
		}

		if change.writesSecret && contended && secretRewrites < variableSetMaxSecretRewrites {
			secretRewrites++
			tflog.Info(ctx, fmt.Sprintf("another client changed the variables of %s, writing the secret again", ownerID))
			continue
		}

		return space, nil, nil
	}
}

func tryVariableSetWrite(octopus *client.Client, key string, spaceID string, ownerID string, change variableSetChange) (space string, foreignWrites int, changed bool, err error) {
	internal.Mutex.Lock()
	defer internal.Mutex.Unlock()

	set, err := variables.GetAll(octopus, spaceID, ownerID)
	if err != nil {
		return "", 0, false, err
	}
	foreignWrites = variableSetHistories.read(key, &set)

	changed, err = change.edit(&set)
	if err != nil || !changed {
		return set.SpaceID, foreignWrites, false, err
	}

	answer, err := putVariableSet(octopus, spaceID, ownerID, set)
	if err != nil {
		if isVariableSetConflict(err) || internalErrors.IsTransientFailure(err) {
			return set.SpaceID, foreignWrites, false, err
		}
		// A connection that breaks or a proxy that gives up says nothing about what Octopus did.
		current, readErr := variables.GetAll(octopus, spaceID, ownerID)
		if readErr != nil || !change.holds(&current) {
			return set.SpaceID, foreignWrites, false, err
		}
		foreignWrites = variableSetHistories.read(key, &current)
		return set.SpaceID, foreignWrites, true, nil
	}

	change.stored(answer)
	variableSetHistories.wrote(key, answer)
	return set.SpaceID, foreignWrites, true, nil
}

// checkVariableSetChange waits, and then reports whether the set still has the change and whether another client has
// changed the set since foreignWrites was counted.
func checkVariableSetChange(ctx context.Context, octopus *client.Client, key string, spaceID string, ownerID string, change variableSetChange, foreignWrites int, settleTime time.Duration) (held bool, contended bool, err error) {
	if !waitFor(ctx, settleTime) {
		return false, false, ctx.Err()
	}

	internal.Mutex.Lock()
	defer internal.Mutex.Unlock()

	set, err := variables.GetAll(octopus, spaceID, ownerID)
	if err != nil {
		return false, false, err
	}
	return change.holds(&set), variableSetHistories.read(key, &set) != foreignWrites, nil
}

// putVariableSet writes a set and returns the answer. variables.Update reads the set again instead, and by then it can
// already hold the write of another client.
func putVariableSet(octopus *client.Client, spaceID string, ownerID string, set variables.VariableSet) (*variables.VariableSet, error) {
	if spaceID == "" {
		spaceID = octopus.GetSpaceID()
	}
	path, err := octopus.URITemplateCache().Expand(uritemplates.Variables, map[string]any{
		"spaceId": spaceID,
		"id":      "variableset-" + ownerID,
	})
	if err != nil {
		return nil, err
	}

	answer, err := newclient.Put[variables.VariableSet](octopus.HttpSession(), path, set)
	if err != nil {
		return nil, err
	}
	// A write increments the version, so this answer has no content.
	if answer == nil || answer.Version == 0 {
		current, err := variables.GetAll(octopus, spaceID, ownerID)
		return &current, err
	}
	return answer, nil
}

// variableSetHistories counts how often other clients changed a set that this process writes. internal.Mutex guards it.
var variableSetHistories = variableSetHistoryMap{}

type variableSetHistoryMap map[string]*variableSetHistory

type variableSetHistory struct {
	content       string
	foreignWrites int
}

// read records a set that was read, and returns the number of times another client has changed it so far.
func (h variableSetHistoryMap) read(key string, set *variables.VariableSet) int {
	content := variableSetContent(set)
	history, known := h[key]
	if !known {
		h[key] = &variableSetHistory{content: content}
		return 0
	}
	if history.content != content {
		history.content = content
		history.foreignWrites++
	}
	return history.foreignWrites
}

func (h variableSetHistoryMap) wrote(key string, set *variables.VariableSet) {
	h[key].content = variableSetContent(set)
}

// variableSetContent identifies the content of a set. The version is not enough, because two overlapping writes give the
// set the same one.
func variableSetContent(set *variables.VariableSet) string {
	content := sha256.New()
	fmt.Fprintf(content, "%d", set.Version)
	for _, variable := range set.Variables {
		fmt.Fprintf(content, "\n%s", variableContent(variable))
	}
	return string(content.Sum(nil))
}

// variableContent identifies the content of a variable, apart from what depends on the request: whether the caller can
// edit it, and the links.
func variableContent(variable *variables.Variable) string {
	copied := *variable
	copied.IsEditable = false
	copied.Links = nil
	content, err := json.Marshal(copied)
	if err != nil {
		return variable.GetID()
	}
	return string(content)
}

func isVariableSetConflict(err error) bool {
	return err != nil && strings.Contains(err.Error(), variableSetConflictMessage)
}

// variableSetBackoff returns a random time, so that two runs that refuse each other do not stay in step.
func variableSetBackoff(attempt int) time.Duration {
	limit := min(time.Duration(attempt)*100*time.Millisecond, variableSetMaxBackoff)
	return limit/4 + time.Duration(rand.Int63n(int64(limit)))
}

// waitFor returns false when the context ended first.
func waitFor(ctx context.Context, duration time.Duration) bool {
	select {
	case <-ctx.Done():
		return false
	case <-time.After(duration):
		return true
	}
}

// addVariableChange adds a variable. The ID is chosen here instead of by Octopus, so that the variable can be told apart
// from one that another client added at the same time.
func addVariableChange(id string, variable *variables.Variable) variableSetChange {
	var existingIDs map[string]bool
	variable.ID = id

	return variableSetChange{
		edit: func(set *variables.VariableSet) (bool, error) {
			if findVariableByID(set.Variables, variable.ID) != nil {
				return false, nil
			}
			existingIDs = make(map[string]bool, len(set.Variables))
			for _, existing := range set.Variables {
				existingIDs[existing.GetID()] = true
			}
			set.Variables = append(set.Variables, variable)
			return true, nil
		},
		stored: func(set *variables.VariableSet) {
			if findVariableByID(set.Variables, variable.ID) != nil {
				return
			}
			// Not seen so far: Octopus kept the variable under an ID of its own.
			if created, err := findCreatedVariable(existingIDs, set.Variables, variable); err == nil {
				variable.ID = created.GetID()
			}
		},
		holds: func(set *variables.VariableSet) bool {
			return findVariableByID(set.Variables, variable.ID) != nil
		},
	}
}

func updateVariableChange(variable *variables.Variable) variableSetChange {
	var storedContent string

	return variableSetChange{
		edit: func(set *variables.VariableSet) (bool, error) {
			for i, existing := range set.Variables {
				if existing.GetID() == variable.ID {
					set.Variables[i] = variable
					return true, nil
				}
			}
			return false, errors.New("the variable no longer exists in Octopus")
		},
		stored: func(set *variables.VariableSet) {
			storedContent = ""
			if stored := findVariableByID(set.Variables, variable.ID); stored != nil {
				storedContent = variableContent(stored)
			}
		},
		holds: func(set *variables.VariableSet) bool {
			current := findVariableByID(set.Variables, variable.ID)
			return current != nil && storedContent != "" && variableContent(current) == storedContent
		},
		writesSecret: variable.IsSensitive,
	}
}

func deleteVariableChange(id string) variableSetChange {
	return variableSetChange{
		edit: func(set *variables.VariableSet) (bool, error) {
			for i, existing := range set.Variables {
				if existing.GetID() == id {
					set.Variables = append(set.Variables[:i], set.Variables[i+1:]...)
					return true, nil
				}
			}
			return false, nil
		},
		stored: func(*variables.VariableSet) {},
		holds: func(set *variables.VariableSet) bool {
			return findVariableByID(set.Variables, id) == nil
		},
	}
}
