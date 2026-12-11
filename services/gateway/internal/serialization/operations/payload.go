package operations

import (
	"uuid"

	"lab2/gateway/internal/models/entities"
)

// actionCode belongs to the operation wire format, not to the operation model.
type actionCode uint8

const (
	actionUnknown           actionCode = 0
	actionResolveCreation   actionCode = 1
	actionCancelPayment     actionCode = 2
	actionCancelReservation actionCode = 3
	actionRollbackLoyalty   actionCode = 4
	actionDecreaseLoyalty   actionCode = 5
)

type storedAction struct {
	Type    actionCode
	Payload []byte
}

type operationPayload struct {
	Kind    entities.OperationKind
	Key     uuid.UUID
	Actions []storedAction
}
