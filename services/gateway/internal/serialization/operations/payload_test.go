package operations

import (
	"bytes"
	"context"
	"encoding/gob"
	"errors"
	"reflect"
	"testing"
	"uuid"

	"lab2/gateway/internal/core/usecases/operations"
	"lab2/gateway/internal/models/entities"
	"lab2/gateway/internal/models/paymentifc"
)

func TestPayloadRejectsInvalidData(t *testing.T) {
	t.Parallel()
	var task entities.Operation
	if err := testCodec(t, nil).Decode([]byte("invalid gob"), &task); err == nil {
		t.Fatal("invalid payload accepted")
	}
	for _, action := range []storedAction{
		{Type: actionUnknown},
		{Type: actionCode(99)},
		{Type: actionCancelPayment, Payload: []byte("invalid gob")},
	} {
		var buffer bytes.Buffer
		if err := gob.NewEncoder(&buffer).Encode(operationPayload{Actions: []storedAction{action}}); err != nil {
			t.Fatal(err)
		}
		if err := testCodec(t, nil).Decode(buffer.Bytes(), &task); !errors.Is(err, entities.ErrInvalidInput) {
			t.Fatalf("invalid action accepted: %v", err)
		}
	}
}

func TestPayloadRoundTrip(t *testing.T) {
	t.Parallel()
	reservationID, paymentID := uuid.New(), uuid.New()
	creation := entities.NewCreationOperation("user", reservationID, paymentID)
	for _, task := range []entities.Operation{
		creation.ResolveCompensation(operations.NewActionFactory(nil, nil, nil)),
		creation.Compensation(operations.NewActionFactory(nil, nil, nil)),
		creation.Group(),
		{
			Kind: entities.OperationCancellation,
			Key:  entities.OperationKey(entities.OperationCancellation, reservationID),
			Steps: []entities.Action{
				entities.NewOperationAction(entities.CancelPaymentOperation{PaymentUID: paymentID}, nil),
				entities.NewOperationAction(entities.CancelReservationOperation{User: "user", ReservationUID: reservationID}, nil),
				entities.NewOperationAction(entities.DecreaseLoyaltyOperation{User: "user", OperationID: "cancel"}, nil),
			},
		},
	} {
		data, err := testCodec(t, nil).Encode(task)
		if err != nil {
			t.Fatal(err)
		}
		var got entities.Operation
		if err := testCodec(t, nil).Decode(data, &got); err != nil {
			t.Fatal(err)
		}
		if got.Kind != task.Kind || got.Key != task.Key || len(got.Steps) != len(task.Steps) {
			t.Fatalf("round trip = %+v, want %+v", got, task)
		}
		for i := range task.Steps {
			if !reflect.DeepEqual(got.Steps[i].Data(), task.Steps[i].Data()) {
				t.Fatalf("round trip step %d = %+v, want %+v", i, got.Steps[i].Data(), task.Steps[i].Data())
			}
		}
	}
}

func TestDecodedActionExecutesFactoryHandler(t *testing.T) {
	t.Parallel()
	paymentID := uuid.New()
	cause := errors.New("payment cancellation failed")
	calls := 0
	payments := &restoredPayment{cancel: func(ctx context.Context, id uuid.UUID) error {
		calls++
		if ctx.Done() != t.Context().Done() || id != paymentID {
			t.Fatal("restored handler received different cancellation context or UUID")
		}
		return cause
	}}
	factory := operations.NewActionFactory(nil, payments, nil)
	original := entities.Operation{
		Kind:  entities.OperationCompensation,
		Key:   uuid.New(),
		Steps: []entities.Action{factory.CancelPayment(entities.CancelPaymentOperation{PaymentUID: paymentID})},
	}
	data, err := testCodec(t, nil).Encode(original)
	if err != nil {
		t.Fatal(err)
	}
	var restored entities.Operation
	if err := testCodec(t, factory).Decode(data, &restored); err != nil {
		t.Fatal(err)
	}
	stop, err := restored.Steps[0].Accept(t.Context())
	if stop || !errors.Is(err, cause) || calls != 1 {
		t.Fatalf("restored handler: stop=%t, err=%v, calls=%d", stop, err, calls)
	}
}

type restoredPayment struct {
	paymentifc.Canceler
	cancel func(context.Context, uuid.UUID) error
}

func (p *restoredPayment) CancelPayment(ctx context.Context, id uuid.UUID) error {
	return p.cancel(ctx, id)
}

func TestDecodeTaskPreservesDestinationOnFailure(t *testing.T) {
	t.Parallel()
	original := entities.Operation{Kind: entities.OperationCancellation, Key: uuid.New()}
	task := original
	var payment bytes.Buffer
	if err := gob.NewEncoder(&payment).Encode(entities.CancelPaymentOperation{PaymentUID: uuid.New()}); err != nil {
		t.Fatal(err)
	}
	var data bytes.Buffer
	if err := gob.NewEncoder(&data).Encode(operationPayload{
		Kind: entities.OperationCompensation, Key: uuid.New(),
		Actions: []storedAction{
			{Type: actionCancelPayment, Payload: payment.Bytes()},
			{Type: actionCode(99)},
		},
	}); err != nil {
		t.Fatal(err)
	}
	err := testCodec(t, nil).Decode(data.Bytes(), &task)
	if !errors.Is(err, entities.ErrInvalidInput) || !reflect.DeepEqual(task, original) {
		t.Fatalf("failed decode changed destination: task=%+v, err=%v", task, err)
	}
}

func testCodec(t *testing.T, factory entities.ActionFactory) *Codec {
	t.Helper()
	c, err := New(factory)
	if err != nil {
		t.Fatal(err)
	}
	return c
}
