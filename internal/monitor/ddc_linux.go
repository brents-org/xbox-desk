package monitor

import "errors"

type DDC struct{}

func (DDC) SwitchInput(string, uint32) error {
	return errors.ErrUnsupported
}
