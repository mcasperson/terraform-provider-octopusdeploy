package octopusdeploy

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"
)

const transientFailure = "Octopus API error: An exception has been raised that is likely due to a transient failure. Please try again. []"

func TestDeleteUserRoleRetriesADeadlock(t *testing.T) {
	calls := 0
	err := deleteUserRoleWithDeadlockRetry(context.Background(), func() error {
		calls++
		if calls == 1 {
			return errors.New(transientFailure)
		}
		return nil
	})

	require.NoError(t, err)
	require.Equal(t, 2, calls)
}

func TestDeleteUserRoleDoesNotRetryOtherErrors(t *testing.T) {
	calls := 0
	err := deleteUserRoleWithDeadlockRetry(context.Background(), func() error {
		calls++
		return errors.New("Octopus API error: The user role is in use.")
	})

	require.Error(t, err)
	require.Equal(t, 1, calls)
}

func TestDeleteUserRoleGivesUpAfterTheRetries(t *testing.T) {
	calls := 0
	err := deleteUserRoleWithDeadlockRetry(context.Background(), func() error {
		calls++
		return errors.New(transientFailure)
	})

	require.ErrorContains(t, err, "transient failure")
	require.Equal(t, userRoleDeleteRetries+1, calls)
}
