package entities

// ActionFactory creates operations with their execution visitors.
type ActionFactory interface {
	CancelPayment(CancelPaymentOperation) Action
	CancelReservation(CancelReservationOperation) Action
	RollbackLoyalty(RollbackLoyaltyOperation) Action
	DecreaseLoyalty(DecreaseLoyaltyOperation) Action
	ResolveCreation(ResolveCreationOperation) Action
}
