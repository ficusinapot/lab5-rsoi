package converters

import (
	"testing"

	"lab2/loyalty/ent"
	entloyalty "lab2/loyalty/ent/loyalty"
	"lab2/loyalty/internal/models/entities"
)

func TestLoyalty(t *testing.T) {
	t.Parallel()
	want := entities.Loyalty{Status: entities.StatusGold, Discount: 10, ReservationCount: 25}
	got := Loyalty(&ent.Loyalty{Status: entloyalty.StatusGOLD, Discount: 10, ReservationCount: 25})
	if got != want {
		t.Errorf("loyalty = %+v, want %+v", got, want)
	}
}
