package octopusdeploy_framework

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

var errRunningTasks = errors.New("octopus deploy api returned an error on endpoint /api/spaces/Spaces-7 - [Cannot delete a space which contains running tasks. Wait for the tasks to complete or cancel them.]")

func TestDeleteSpaceWhenTasksFinishRetriesUntilTheTasksFinish(t *testing.T) {
	calls := 0
	err := deleteSpaceWhenTasksFinish(context.Background(), func() error {
		calls++
		if calls < 3 {
			return errRunningTasks
		}
		return nil
	}, time.Second, time.Millisecond)
	if err != nil || calls != 3 {
		t.Fatalf("expected success on the third attempt, got err=%v after %d calls", err, calls)
	}
}

func TestDeleteSpaceWhenTasksFinishDoesNotRetryOtherErrors(t *testing.T) {
	calls := 0
	other := errors.New("Cannot delete default space. You need to first change the default space.")
	err := deleteSpaceWhenTasksFinish(context.Background(), func() error {
		calls++
		return other
	}, time.Second, time.Millisecond)
	if !errors.Is(err, other) || calls != 1 {
		t.Fatalf("expected the error after one attempt, got err=%v after %d calls", err, calls)
	}
}

func TestDeleteSpaceWhenTasksFinishGivesUpAtTheTimeout(t *testing.T) {
	calls := 0
	err := deleteSpaceWhenTasksFinish(context.Background(), func() error {
		calls++
		return errRunningTasks
	}, 20*time.Millisecond, 5*time.Millisecond)
	if err == nil || !errors.Is(err, errRunningTasks) || !strings.Contains(err.Error(), "still running after waiting") {
		t.Fatalf("expected a timeout error wrapping the server's, got %v", err)
	}
	if calls < 2 {
		t.Fatalf("expected more than one attempt before giving up, got %d", calls)
	}
}

func TestDeleteSpaceWhenTasksFinishStopsWhenCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	calls := 0
	err := deleteSpaceWhenTasksFinish(ctx, func() error {
		calls++
		return errRunningTasks
	}, time.Minute, time.Minute)
	if !errors.Is(err, errRunningTasks) || calls != 1 {
		t.Fatalf("expected the server's error after one attempt, got err=%v after %d calls", err, calls)
	}
}
