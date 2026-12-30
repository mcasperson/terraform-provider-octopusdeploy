package errors

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"
)

const transientFailure = "Octopus API error: An exception has been raised that is likely due to a transient failure. Please try again. []"

func TestRetryOnTransientFailureRetriesADeadlock(t *testing.T) {
	calls := 0
	err := retryOnTransientFailure(context.Background(), "deleting", 0, func() error {
		calls++
		if calls == 1 {
			return errors.New(transientFailure)
		}
		return nil
	})

	require.NoError(t, err)
	require.Equal(t, 2, calls)
}

func TestRetryOnTransientFailureDoesNotRetryOtherErrors(t *testing.T) {
	calls := 0
	err := retryOnTransientFailure(context.Background(), "deleting", 0, func() error {
		calls++
		return errors.New("Octopus API error: The user role is in use.")
	})

	require.Error(t, err)
	require.Equal(t, 1, calls)
}

func TestRetryOnTransientFailureGivesUpAfterTheRetries(t *testing.T) {
	calls := 0
	err := retryOnTransientFailure(context.Background(), "deleting", 0, func() error {
		calls++
		return errors.New(transientFailure)
	})

	require.ErrorContains(t, err, "transient failure")
	require.Equal(t, TransientFailureRetries+1, calls)
}

func TestRetryOnTransientFailureStopsWhenCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	calls := 0
	err := retryOnTransientFailure(ctx, "deleting", 0, func() error {
		calls++
		return errors.New(transientFailure)
	})

	require.Error(t, err)
	require.Equal(t, 1, calls)
}

func TestIsHiddenReferenceOnlyMatchesAReferenceThatCannotBeViewed(t *testing.T) {
	require.True(t, IsHiddenReference(errors.New("Octopus API error: You do not have permission to perform this action. Please contact your Octopus administrator. You are attempting to modify environments that you do not have permission to view (Environments-14) []")))
	require.False(t, IsHiddenReference(errors.New("Octopus API error: You do not have permission to perform this action. Please contact your Octopus administrator. Missing permission: ProjectDelete []")))
	require.False(t, IsHiddenReference(nil))
}
