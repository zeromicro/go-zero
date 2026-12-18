package parser

import "errors"

type errorManager struct {
	errors []error
}

func newErrorManager() *errorManager {
	return &errorManager{}
}

func (e *errorManager) add(err error) {
	if err == nil {
		return
	}
	e.errors = append(e.errors, err)
}

func (e *errorManager) error() error {
	return errors.Join(e.errors...)
}
