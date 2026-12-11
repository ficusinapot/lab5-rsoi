package operations

import (
	"bytes"
	"encoding/gob"
	"errors"
	"testing"
	"uuid"

	"lab2/gateway/internal/models/entities"
)

func TestCodecRejectsConflictingRegistration(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name   string
		action actionCodec
	}{
		{"reserved code", codecFor(actionUnknown, nil, entities.ActionFactory.CancelPayment)},
		{"duplicate code", codecFor(actionCancelPayment, nil, entities.ActionFactory.ResolveCreation)},
		{"duplicate type", codecFor(actionCode(99), nil, entities.ActionFactory.CancelPayment)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			c := testCodec(t, nil)
			if err := c.register(tc.action); !errors.Is(err, entities.ErrInvalidInput) {
				t.Fatalf("conflicting registration accepted: %v", err)
			}
			action := entities.NewOperationAction(entities.CancelPaymentOperation{PaymentUID: uuid.New()}, nil)
			if stored, err := c.encodeAction(action); err != nil || stored.Type != actionCancelPayment {
				t.Fatalf("failed registration changed existing mapping: code=%d, err=%v", stored.Type, err)
			}
			if _, err := c.decodeAction(actionCode(99), nil); !errors.Is(err, entities.ErrInvalidInput) {
				t.Fatalf("failed registration added a decoder: %v", err)
			}
		})
	}
}

func TestCodecPreservesStoredActionCodes(t *testing.T) {
	t.Parallel()
	const user = "user"
	id := uuid.New()
	for _, tc := range []struct {
		name   string
		action entities.Action
		code   actionCode
	}{
		{"resolve creation", entities.NewOperationAction(entities.ResolveCreationOperation{
			User: user, ReservationUID: id,
		}, nil), 1},
		{"cancel payment", entities.NewOperationAction(entities.CancelPaymentOperation{PaymentUID: id}, nil), 2},
		{"cancel reservation", entities.NewOperationAction(entities.CancelReservationOperation{
			User: user, ReservationUID: id,
		}, nil), 3},
		{"rollback loyalty", entities.NewOperationAction(entities.RollbackLoyaltyOperation{
			User: user, OperationID: "rollback",
		}, nil), 4},
		{"decrease loyalty", entities.NewOperationAction(entities.DecreaseLoyaltyOperation{
			User: user, OperationID: "cancel",
		}, nil), 5},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			data, err := testCodec(t, nil).Encode(entities.Operation{
				Kind: entities.OperationCompensation, Key: id, Steps: []entities.Action{tc.action},
			})
			if err != nil {
				t.Fatal(err)
			}
			var stored operationPayload
			if err := gob.NewDecoder(bytes.NewReader(data)).Decode(&stored); err != nil {
				t.Fatal(err)
			}
			if len(stored.Actions) != 1 || stored.Actions[0].Type != tc.code {
				t.Fatalf("stored action code changed: %+v, want %d", stored.Actions, tc.code)
			}
		})
	}
}
