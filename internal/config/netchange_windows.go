// SPDX-FileCopyrightText: 2026 Thomas Ascher <thomas.ascher@gmx.at>
//
// SPDX-License-Identifier: MIT

package config

import (
	"context"
	"syscall"
	"unsafe"
)

var (
	iphlpapi      = syscall.NewLazyDLL("iphlpapi.dll")
	notifyAddress = iphlpapi.NewProc("NotifyUnicastIpAddressChange")
	notifyRoute   = iphlpapi.NewProc("NotifyRouteChange2")
	cancelNotify  = iphlpapi.NewProc("CancelMibChangeNotify2")
)

// Changes sends whenever Windows reports a change of the network addresses or routes, until ctx ends.
func Changes(ctx context.Context) (<-chan struct{}, error) {
	ch := make(chan struct{}, 1)
	callback := syscall.NewCallback(func(_, _, _ uintptr) uintptr {
		signal(ch)
		return 0
	})
	var handles []uintptr
	cancel := func() {
		for _, h := range handles {
			_, _, _ = cancelNotify.Call(h)
		}
	}
	for _, notify := range []*syscall.LazyProc{notifyAddress, notifyRoute} {
		var handle uintptr
		// family, callback, its context, no first call, the handle to cancel with
		r, _, _ := notify.Call(syscall.AF_INET, callback, 0, 0,
			uintptr(unsafe.Pointer(&handle))) //nolint:gosec // the documented way to receive the handle
		if r != 0 {
			cancel()
			return nil, syscall.Errno(r)
		}
		handles = append(handles, handle)
	}
	context.AfterFunc(ctx, cancel)
	return ch, nil
}
