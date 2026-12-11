package converters

import (
	"testing"
	"uuid"

	"lab2/payment/ent"
	entpayment "lab2/payment/ent/payment"
	"lab2/payment/internal/models/entities"
)

func TestPayment(t *testing.T) {
	t.Parallel()
	id := uuid.New()
	want := entities.Payment{PaymentUID: id, Status: entities.StatusPaid, Price: 27000}
	got := Payment(&ent.Payment{PaymentUID: id, Status: entpayment.StatusPAID, Price: 27000})
	if got != want {
		t.Errorf("payment = %+v, want %+v", got, want)
	}
}
