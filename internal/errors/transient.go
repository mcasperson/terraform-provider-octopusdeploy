package errors

import (
	"context"
	"log"
	"strings"
	"time"
)

// TransientFailureMessage is part of the error Octopus answers when SQL Server
// picks a request as a deadlock victim: OctopusDbContext surfaces EF Core's
// "likely due to a transient failure" InvalidOperationException, after the
// request's transaction has been rolled back. Octopus does not retry these
// itself (it does not enable EnableRetryOnFailure).
//
// Terraform deletes independent resources in parallel, and deletes of sibling
// entities stored in relational tables deadlock each other: two user roles a
// just-deleted team used, or two feature flags of the same project.
const TransientFailureMessage = "likely due to a transient failure"

const (
	TransientFailureRetries    = 5
	TransientFailureRetryDelay = time.Second
)

// IsTransientFailure reports whether err is Octopus's answer to a request that
// lost a deadlock.
func IsTransientFailure(err error) bool {
	return err != nil && strings.Contains(err.Error(), TransientFailureMessage)
}

// OutOfDateMessage is part of the error Octopus answers when a document changed
// between reading and writing it. This also happens to a delete: deleting an
// environment, project or tenant removes it from every document that refers to
// it, such as a deployment freeze, so parallel deletes compete for that document.
const OutOfDateMessage = "submitted data was out of date"

// outOfDateRowMessage is the same answer for an entity that Octopus keeps in a
// relational table, where Entity Framework notices the change. A server task can
// be the other writer, such as the health check of a new Argo CD gateway.
const outOfDateRowMessage = "data may have been modified or deleted since entities were loaded"

// IsOutOfDate reports whether err is Octopus's answer to a request that lost
// such a race.
func IsOutOfDate(err error) bool {
	if err == nil {
		return false
	}
	message := strings.ToLower(err.Error())
	return strings.Contains(message, OutOfDateMessage) || strings.Contains(message, outOfDateRowMessage)
}

// RetryDelete repeats a delete that lost a deadlock, or a race for the entity or
// for a document that refers to it. Octopus reads both again each time.
func RetryDelete(ctx context.Context, description string, operation func() error) error {
	return RetryWhile(ctx, description, isRetryableDeleteFailure, operation)
}

func isRetryableDeleteFailure(err error) bool {
	return IsTransientFailure(err) || IsOutOfDate(err)
}

// RetryOnTransientFailure calls operation until it succeeds, fails with
// anything other than a transient failure, or has been retried
// TransientFailureRetries times. The losing request was rolled back, so retrying
// it is safe for an operation that is safe to repeat after a rollback, such as a
// delete.
func RetryOnTransientFailure(ctx context.Context, description string, operation func() error) error {
	return retryOnTransientFailure(ctx, description, TransientFailureRetryDelay, operation)
}

// RetryWhile is RetryOnTransientFailure for another failure that passes. retryable is
// only called with an error.
func RetryWhile(ctx context.Context, description string, retryable func(error) bool, operation func() error) error {
	return retryWhile(ctx, description, TransientFailureRetryDelay, retryable, operation)
}

func retryOnTransientFailure(ctx context.Context, description string, delay time.Duration, operation func() error) error {
	return retryWhile(ctx, description, delay, IsTransientFailure, operation)
}

func retryWhile(ctx context.Context, description string, delay time.Duration, retryable func(error) bool, operation func() error) error {
	for attempt := 0; ; attempt++ {
		err := operation()
		if err == nil || !retryable(err) || attempt == TransientFailureRetries || ctx.Err() != nil {
			return err
		}

		log.Printf("[INFO] %s failed with a transient error, retrying: %s", description, err)
		select {
		case <-ctx.Done():
			return err
		case <-time.After(delay):
		}
	}
}
