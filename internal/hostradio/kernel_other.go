// SPDX-License-Identifier: BUSL-1.1

//go:build !linux

package hostradio

import "context"

type unsupported struct{}

func newKernel() kernel { return unsupported{} }

func (unsupported) interfaces(context.Context) ([]wireless, error) { return nil, ErrUnsupported }

func (unsupported) setUp(Link, bool) error { return ErrUnsupported }

func (unsupported) serve(context.Context, uint32, AccessPoint) (serving, error) {
	return nil, ErrUnsupported
}

func (unsupported) powerPerInterface(context.Context, uint32) (bool, error) {
	return false, ErrUnsupported
}
