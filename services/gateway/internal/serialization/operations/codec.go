package operations

import (
	"bytes"
	"encoding/gob"
	"errors"
	"reflect"

	"lab2/gateway/internal/models/entities"

	"github.com/samber/oops"
)

type actionEncoder func(entities.OperationPayload) ([]byte, error)

type actionDecoder func([]byte) (entities.Action, error)

type actionCodec struct {
	code        actionCode
	payloadType reflect.Type
	encode      actionEncoder
	decode      actionDecoder
}

// Codec serializes operation data and restores execution handlers.
type Codec struct {
	encoders map[reflect.Type]actionCodec
	decoders map[actionCode]actionDecoder
}

// New attaches execution handlers; a nil factory supports metadata-only inspection.
func New(factory entities.ActionFactory) (*Codec, error) {
	c := &Codec{
		encoders: make(map[reflect.Type]actionCodec),
		decoders: make(map[actionCode]actionDecoder),
	}
	for _, action := range []actionCodec{
		codecFor(actionCancelPayment, factory, entities.ActionFactory.CancelPayment),
		codecFor(actionCancelReservation, factory, entities.ActionFactory.CancelReservation),
		codecFor(actionResolveCreation, factory, entities.ActionFactory.ResolveCreation),
		codecFor(actionRollbackLoyalty, factory, entities.ActionFactory.RollbackLoyalty),
		codecFor(actionDecreaseLoyalty, factory, entities.ActionFactory.DecreaseLoyalty),
	} {
		if err := c.register(action); err != nil {
			return nil, err
		}
	}
	return c, nil
}

// register is used during construction; the lookup tables are read-only afterward.
func (c *Codec) register(action actionCodec) error {
	if action.code == actionUnknown {
		return oops.Wrapf(entities.ErrInvalidInput, "invalid stored action code")
	}
	if _, exists := c.decoders[action.code]; exists {
		return oops.With("action_code", action.code).Wrapf(entities.ErrInvalidInput, "duplicate stored action code")
	}
	if _, exists := c.encoders[action.payloadType]; exists {
		return oops.With("payload_type", action.payloadType.String()).
			Wrapf(entities.ErrInvalidInput, "duplicate stored action type")
	}
	c.encoders[action.payloadType] = action
	c.decoders[action.code] = action.decode
	return nil
}

func codecFor[T entities.OperationPayload](
	code actionCode, factory entities.ActionFactory, create func(entities.ActionFactory, T) entities.Action,
) actionCodec {
	return actionCodec{
		code: code, payloadType: reflect.TypeFor[T](),
		encode: func(payload entities.OperationPayload) ([]byte, error) {
			typed, ok := payload.(T)
			if !ok {
				return nil, oops.Wrapf(entities.ErrInvalidInput, "invalid stored action type")
			}
			var data bytes.Buffer
			err := gob.NewEncoder(&data).Encode(typed)
			return data.Bytes(), oops.Wrapf(err, "encode operation DTO")
		},
		decode: func(data []byte) (entities.Action, error) {
			return decodeDTO(data, factory, create)
		},
	}
}

func (c *Codec) encodeAction(action entities.Action) (storedAction, error) {
	if action == nil {
		return storedAction{}, oops.Wrapf(entities.ErrInvalidInput, "unknown stored action type")
	}
	payload := action.Data()
	encoder, ok := c.encoders[reflect.TypeOf(payload)]
	if !ok {
		return storedAction{}, oops.Wrapf(entities.ErrInvalidInput, "unknown stored action type")
	}
	data, err := encoder.encode(payload)
	if err != nil {
		return storedAction{}, err
	}
	return storedAction{Type: encoder.code, Payload: data}, nil
}

func (c *Codec) Encode(task entities.Operation) ([]byte, error) {
	payload := operationPayload{Kind: task.Kind, Key: task.Key}
	for _, action := range task.Steps {
		stored, err := c.encodeAction(action)
		if err != nil {
			return nil, err
		}
		payload.Actions = append(payload.Actions, stored)
	}
	var buffer bytes.Buffer
	err := gob.NewEncoder(&buffer).Encode(payload)
	return buffer.Bytes(), oops.Wrap(err)
}

func (c *Codec) Decode(data []byte, task *entities.Operation) error {
	var payload operationPayload
	if err := gob.NewDecoder(bytes.NewReader(data)).Decode(&payload); err != nil {
		return oops.Wrapf(err, "decode operation payload")
	}
	decoded := entities.Operation{Kind: payload.Kind, Key: payload.Key}
	for index, action := range payload.Actions {
		dto, err := c.decodeAction(action.Type, action.Payload)
		if err != nil {
			return oops.With("action_index", index, "action_code", action.Type).Wrap(err)
		}
		decoded.Steps = append(decoded.Steps, dto)
	}
	*task = decoded
	return nil
}

func (c *Codec) decodeAction(code actionCode, data []byte) (entities.Action, error) {
	decode, ok := c.decoders[code]
	if !ok {
		return nil, oops.With("action_code", code).Wrapf(entities.ErrInvalidInput, "unknown stored action code")
	}
	action, err := decode(data)
	return action, oops.Wrap(err)
}

func decodeDTO[T entities.OperationPayload](
	data []byte, factory entities.ActionFactory, create func(entities.ActionFactory, T) entities.Action,
) (entities.Action, error) {
	var dto T
	err := gob.NewDecoder(bytes.NewReader(data)).Decode(&dto)
	if err != nil {
		return nil, oops.Wrapf(errors.Join(entities.ErrInvalidInput, err), "decode operation DTO")
	}
	// Inspection reads payloads without attaching execution dependencies.
	if factory == nil {
		return entities.NewOperationAction(dto, nil), nil
	}
	return create(factory, dto), nil
}
