package opstreamifc

import "lab2/gateway/internal/models/entities"

// Codec translates operations to and from their storage representation.
type Codec interface {
	Encode(entities.Operation) ([]byte, error)
	Decode([]byte, *entities.Operation) error
}
