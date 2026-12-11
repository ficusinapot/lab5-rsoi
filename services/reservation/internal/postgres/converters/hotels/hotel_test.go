package hotels

import (
	"reflect"
	"testing"
	"uuid"

	"lab2/reservation/ent"
	"lab2/reservation/internal/models/entities"
)

func TestHotel(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name  string
		stars *int
	}{
		{name: "rated hotel", stars: new(5)},
		{name: "unrated hotel"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			id := uuid.New()
			got := Hotel(&ent.Hotel{
				HotelUID: id,
				Name:     "Hotel",
				Country:  "Russia",
				City:     "Moscow",
				Address:  "Street",
				Stars:    tc.stars,
				Price:    100,
			})
			want := entities.Hotel{
				HotelUID: id,
				Name:     "Hotel",
				Country:  "Russia",
				City:     "Moscow",
				Address:  "Street",
				Stars:    tc.stars,
				Price:    100,
			}
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("Hotel = %+v, want %+v", got, want)
			}
		})
	}
}
