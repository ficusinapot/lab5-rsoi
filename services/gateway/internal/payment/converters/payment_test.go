package converters

import (
	"testing"
	"uuid"

	"lab2/gateway/internal/clients/contracts"
	"lab2/gateway/internal/models/entities"
)

func TestPaymentConversion(t *testing.T) {
	t.Parallel()
	id := uuid.New()
	got := InternalEntity(contracts.Payment{
		PaymentUid: id, Status: contracts.PaymentStatusPAID, Price: 27000,
	})
	if got.PaymentUID != id || got.Status != entities.PaymentPaid || got.Price != 27000 {
		t.Fatalf("payment: %+v", got)
	}
}
