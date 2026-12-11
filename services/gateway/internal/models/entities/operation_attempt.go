package entities

// OperationAttempt identifies one owned execution of an operation.
// Token is opaque; storage issues it and fences superseded attempts.
type OperationAttempt struct {
	Task   Operation
	Token  string
	Number uint64
}
