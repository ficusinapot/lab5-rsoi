package bookings

import (
	"strings"
	"unicode/utf8"

	"lab2/gateway/internal/models/entities"

	"github.com/samber/oops"
)

func validateUser(name string) error {
	if strings.TrimSpace(name) == "" || !utf8.ValidString(name) || utf8.RuneCountInString(name) > 80 {
		return oops.Wrap(entities.ErrInvalidInput)
	}
	return nil
}
