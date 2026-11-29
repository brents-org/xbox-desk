package auth

import "errors"

type DPAPI struct{}

var errNoDPAPI = errors.New("DPAPI is Windows only")

func (DPAPI) Protect([]byte) ([]byte, error) {
	return nil, errNoDPAPI
}

func (DPAPI) Unprotect([]byte) ([]byte, error) {
	return nil, errNoDPAPI
}
