package operations

import (
	"context"

	"lab2/platform/auth"

	"lab2/gateway/internal/models/entities"
	"lab2/gateway/internal/models/loyaltyifc"
	"lab2/gateway/internal/models/paymentifc"
	"lab2/gateway/internal/models/reservationifc"

	"github.com/samber/oops"
)

type ActionFactory struct {
	reservations reservationifc.Canceler
	payments     paymentifc.Canceler
	loyalty      loyaltyifc.Updater
}

var _ entities.ActionFactory = (*ActionFactory)(nil)

func NewActionFactory(
	reservations reservationifc.Canceler, payments paymentifc.Canceler, loyalty loyaltyifc.Updater,
) *ActionFactory {
	return &ActionFactory{reservations: reservations, payments: payments, loyalty: loyalty}
}

func (p *ActionFactory) CancelPayment(payload entities.CancelPaymentOperation) entities.Action {
	return entities.NewOperationAction(payload, p.visitCancelPayment)
}

func (p *ActionFactory) CancelReservation(payload entities.CancelReservationOperation) entities.Action {
	return entities.NewOperationAction(payload, p.visitCancelReservation)
}

func (p *ActionFactory) RollbackLoyalty(payload entities.RollbackLoyaltyOperation) entities.Action {
	return entities.NewOperationAction(payload, p.visitRollbackLoyalty)
}

func (p *ActionFactory) DecreaseLoyalty(payload entities.DecreaseLoyaltyOperation) entities.Action {
	return entities.NewOperationAction(payload, p.visitDecreaseLoyalty)
}

func (p *ActionFactory) ResolveCreation(payload entities.ResolveCreationOperation) entities.Action {
	return entities.NewOperationAction(payload, p.visitResolveCreation)
}

func (p *ActionFactory) visitCancelPayment(
	ctx context.Context, operation entities.CancelPaymentOperation,
) (bool, error) {
	return false, oops.Wrap(p.payments.CancelPayment(auth.WithRecovery(ctx, "gateway-recovery"), operation.PaymentUID))
}

func (p *ActionFactory) visitCancelReservation(
	ctx context.Context, operation entities.CancelReservationOperation,
) (bool, error) {
	ctx = auth.WithRecovery(ctx, operation.User)
	return false, oops.Wrap(p.reservations.CancelReservation(ctx, operation.ReservationUID, operation.User))
}

func (p *ActionFactory) visitRollbackLoyalty(
	ctx context.Context, operation entities.RollbackLoyaltyOperation,
) (bool, error) {
	ctx = auth.WithRecovery(ctx, operation.User)
	return false, oops.Wrap(p.loyalty.ChangeLoyalty(ctx, operation.User, -1, operation.OperationID))
}

func (p *ActionFactory) visitDecreaseLoyalty(
	ctx context.Context, operation entities.DecreaseLoyaltyOperation,
) (bool, error) {
	ctx = auth.WithRecovery(ctx, operation.User)
	return false, oops.Wrap(p.loyalty.ChangeLoyalty(ctx, operation.User, -1, operation.OperationID))
}

func (p *ActionFactory) visitResolveCreation(
	ctx context.Context, operation entities.ResolveCreationOperation,
) (bool, error) {
	ctx = auth.WithRecovery(ctx, operation.User)
	committed, err := p.loyalty.ResolveCreation(ctx, operation.User, operation.ReservationUID)
	return committed, oops.Wrap(err)
}
