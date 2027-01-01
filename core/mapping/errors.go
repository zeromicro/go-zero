package mapping

import "errors"

var (
	// ErrUnexportedEmbeddedPointer is returned when an embedded pointer to an unexported struct type
	// cannot be allocated, so the caller has to allocate it before unmarshalling.
	ErrUnexportedEmbeddedPointer = errors.New("cannot set embedded pointer to unexported struct")

	errTypeMismatch     = errors.New("type mismatch")
	errValueNotSettable = errors.New("value is not settable")
	errValueNotStruct   = errors.New("value type is not struct")
)
