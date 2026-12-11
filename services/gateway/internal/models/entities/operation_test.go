package entities

import (
	"errors"
	"reflect"
	"testing"
	"uuid"
)

const operationUser = "user"

func validRetry() Operation {
	return Operation{
		Kind: OperationCancellation,
		Key:  testKey("cancel"),
		Steps: []Action{
			NewOperationAction(CancelPaymentOperation{PaymentUID: uuid.New()}, nil),
			NewOperationAction(CancelReservationOperation{User: operationUser, ReservationUID: uuid.New()}, nil),
			NewOperationAction(DecreaseLoyaltyOperation{User: operationUser, OperationID: "stable"}, nil),
		},
	}
}

func TestRetryValidate(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		edit func(*Operation)
	}{
		{"unknown kind", func(task *Operation) { task.Kind = OperationKindUnknown }},
		{"unsupported kind", func(task *Operation) { task.Kind = OperationKind(99) }},
		{"wrong step order", func(task *Operation) {
			task.Steps[0] = NewOperationAction(DecreaseLoyaltyOperation{User: operationUser, OperationID: "stable"}, nil)
		}},
		{"payment must precede reservation during cancellation", func(task *Operation) {
			task.Steps[0], task.Steps[1] = task.Steps[1], task.Steps[0]
		}},
		{"creation resolution cannot run during cancellation", func(task *Operation) {
			task.Steps = []Action{NewOperationAction(ResolveCreationOperation{
				User: operationUser, ReservationUID: uuid.New(),
			}, nil)}
		}},
		{"loyalty decrease cannot run during compensation", func(task *Operation) {
			task.Kind = OperationCompensation
			task.Steps = task.Steps[2:]
		}},
		{"duplicate step", func(task *Operation) {
			task.Steps = []Action{task.Steps[0], task.Steps[0]}
		}},
		{"missing DTO", func(task *Operation) { task.Steps[0] = nil }},
		{"missing key", func(task *Operation) { task.Key = testKey("") }},
		{"missing user", func(task *Operation) {
			task.Steps[1] = NewOperationAction(CancelReservationOperation{ReservationUID: uuid.New()}, nil)
		}},
		{"missing payment", func(task *Operation) {
			task.Steps[0] = NewOperationAction(CancelPaymentOperation{}, nil)
		}},
		{"missing reservation", func(task *Operation) {
			task.Steps[1] = NewOperationAction(CancelReservationOperation{User: operationUser}, nil)
		}},
		{"missing operation", func(task *Operation) {
			task.Steps[2] = NewOperationAction(DecreaseLoyaltyOperation{User: operationUser}, nil)
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			task := validRetry()
			tc.edit(&task)
			if !errors.Is(task.Validate(), ErrInvalidInput) {
				t.Fatal("invalid task accepted")
			}
		})
	}
}

func TestRetryValidateRequiresOnlyPendingSteps(t *testing.T) {
	t.Parallel()
	for _, kind := range []OperationKind{OperationCancellation, OperationCompensation} {
		task := Operation{
			Kind: kind,
			Key:  testKey("done"),
		}
		if err := task.Validate(); err != nil || !task.Done() {
			t.Fatalf("completed task = %+v, validation = %v", task, err)
		}
	}
	id := uuid.New()
	createKey := OperationKey(OperationCompensation, id)
	cancelKey := OperationKey(OperationCancellation, id)
	if createKey == uuid.Nil() || createKey == cancelKey || cancelKey != OperationKey(OperationCancellation, id) {
		t.Fatal("operation keys are not isolated and stable")
	}
	if err := validRetry().Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestOperationResult(t *testing.T) {
	t.Parallel()
	cause := errors.New("operation failed")
	for _, tc := range []struct {
		name   string
		task   Operation
		err    error
		status OperationStatus
	}{
		{"done", Operation{}, nil, OperationCompleted},
		{"pending", validRetry(), nil, OperationDeferred},
		{"failed", Operation{}, cause, OperationDeferred},
		{"pending failed", validRetry(), cause, OperationDeferred},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			result := NewOperationResult(tc.task, tc.err)
			if result.Status != tc.status || !reflect.DeepEqual(result.Task, tc.task) || !errors.Is(result.Err, tc.err) {
				t.Fatalf("result = %+v, want status %v, task %+v, error %v", result, tc.status, tc.task, tc.err)
			}
		})
	}
}

func TestOperationAllowsNoncontiguousPendingSteps(t *testing.T) {
	t.Parallel()
	task := validRetry()
	task.Steps = []Action{task.Steps[0], task.Steps[2]}
	if err := task.Validate(); err != nil {
		t.Fatalf("cancellation with completed middle step: %v", err)
	}
	task.Kind = OperationCompensation
	task.Steps = []Action{
		NewOperationAction(ResolveCreationOperation{User: operationUser, ReservationUID: uuid.New()}, nil),
		task.Steps[0],
		NewOperationAction(RollbackLoyaltyOperation{User: operationUser, OperationID: "rollback"}, nil),
	}
	if err := task.Validate(); err != nil {
		t.Fatalf("compensation with completed reservation step: %v", err)
	}
	task.Steps[0], task.Steps[1] = task.Steps[1], task.Steps[0]
	if err := task.Validate(); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("out-of-order compensation accepted: %v", err)
	}
}
