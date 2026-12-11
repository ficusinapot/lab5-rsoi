package entities

// plan defines allowed steps in execution order. Completed steps may be omitted.
func (k OperationKind) plan() []func(Action) bool {
	if k == OperationCompensation {
		return []func(Action) bool{
			matchesAction[ResolveCreationOperation],
			matchesAction[CancelReservationOperation],
			matchesAction[CancelPaymentOperation],
			matchesAction[RollbackLoyaltyOperation],
		}
	}
	return []func(Action) bool{
		matchesAction[CancelPaymentOperation],
		matchesAction[CancelReservationOperation],
		matchesAction[DecreaseLoyaltyOperation],
	}
}

func matchesAction[T OperationPayload](action Action) bool {
	_, ok := action.(OperationAction[T])
	return ok
}
