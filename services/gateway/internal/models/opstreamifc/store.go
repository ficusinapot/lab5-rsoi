package opstreamifc

import (
	"context"
	"uuid"

	"lab2/gateway/internal/models/entities"
)

// Store owns atomic publication, leases and finalization; it never calls downstream services.
type Store interface {
	Reserve(context.Context, uuid.UUID, entities.OperationKind) (bool, error)
	Release(context.Context, uuid.UUID) error
	Pending(context.Context, uuid.UUID) (entities.Operation, bool, error)
	Prepare(context.Context, entities.Operation) error
	Start(context.Context, entities.Operation) (entities.OperationAttempt, bool, error)
	// ReadyKeys receives deliveries for this store; abandoned deliveries become claimable after the lease.
	ReadyKeys(context.Context, string) ([]uuid.UUID, error)
	Take(context.Context, uuid.UUID) (entities.OperationAttempt, bool, error)
	Finish(context.Context, entities.OperationAttempt, entities.OperationResult) (bool, error)
	Remaining(context.Context) (int, error)
}
