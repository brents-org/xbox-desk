package monitor

import (
	"errors"
	"fmt"
	"sync"
	"unsafe"

	"github.com/brents-org/xbox-desk/internal/winapi"
	"golang.org/x/sys/windows"
)

type DDC struct{}

var (
	enumMu       sync.Mutex
	enumFound    []uintptr
	enumCallback = windows.NewCallback(func(monitor, _, _, _ uintptr) uintptr {
		enumFound = append(enumFound, monitor)
		return 1
	})
)

func (DDC) SwitchInput(modelID string, input uint32) error {
	found := matching(modelID)
	if len(found) == 0 {
		reattached, err := reattach(modelID)
		if err != nil {
			return fmt.Errorf("%s is not on the desktop and re-enabling it failed: %w", modelID, err)
		}
		if reattached {
			found = waitForMonitor(modelID)
		}
	}
	if len(found) == 0 {
		return fmt.Errorf("no attached monitor has model id %s", modelID)
	}
	if err := SelectInput(modelBus(modelID), input, DefaultTiming()); err != nil {
		return fmt.Errorf("%s: %w", modelID, err)
	}
	return nil
}

func (DDC) Detach(modelID string) error {
	if _, err := detach(modelID); err != nil {
		return fmt.Errorf("removing %s from the desktop failed: %w", modelID, err)
	}
	return nil
}

func matching(modelID string) []uintptr {
	var found []uintptr
	for _, monitor := range monitors() {
		if anyMatches(devicePaths(monitor), modelID) {
			found = append(found, monitor)
		}
	}
	return found
}

func monitors() []uintptr {
	enumMu.Lock()
	defer enumMu.Unlock()
	enumFound = nil
	_, _, _ = winapi.EnumDisplayMonitors.Call(0, 0, enumCallback, 0)
	return append([]uintptr(nil), enumFound...)
}

func anyMatches(paths []string, modelID string) bool {
	for _, path := range paths {
		if Matches(path, modelID) {
			return true
		}
	}
	return false
}

func devicePaths(monitor uintptr) []string {
	info := winapi.MonitorInfoEx{Size: uint32(unsafe.Sizeof(winapi.MonitorInfoEx{}))}
	if ok, _, _ := winapi.GetMonitorInfo.Call(monitor, uintptr(unsafe.Pointer(&info))); ok == 0 {
		return nil
	}
	var paths []string
	for index := uintptr(0); ; index++ {
		device := winapi.DisplayDevice{Size: uint32(unsafe.Sizeof(winapi.DisplayDevice{}))}
		ok, _, _ := winapi.EnumDisplayDevices.Call(uintptr(unsafe.Pointer(&info.Device[0])), index, uintptr(unsafe.Pointer(&device)), winapi.EDDInterface)
		if ok == 0 {
			return paths
		}
		paths = append(paths, windows.UTF16ToString(device.DeviceID[:]))
	}
}

type modelBus string

func (b modelBus) Set(code byte, value uint32) error {
	return b.each(func(handle uintptr) error {
		if ok, _, err := winapi.SetVCPFeature.Call(handle, uintptr(code), uintptr(value)); ok == 0 {
			return err
		}
		return nil
	})
}

func (b modelBus) Get(code byte) (uint32, error) {
	var current uint32
	err := b.each(func(handle uintptr) error {
		var maximum uint32
		if ok, _, err := winapi.GetVCPFeature.Call(handle, uintptr(code), 0, uintptr(unsafe.Pointer(&current)), uintptr(unsafe.Pointer(&maximum))); ok == 0 {
			return err
		}
		return nil
	})
	return current, err
}

func (b modelBus) each(op func(handle uintptr) error) error {
	found := matching(string(b))
	if len(found) == 0 {
		return fmt.Errorf("no attached monitor has model id %s", string(b))
	}
	var errs []error
	for _, monitor := range found {
		errs = append(errs, withPhysical(monitor, op))
	}
	return errors.Join(errs...)
}

func withPhysical(monitor uintptr, op func(handle uintptr) error) error {
	var count uint32
	if ok, _, err := winapi.GetNumberOfPhysicalMons.Call(monitor, uintptr(unsafe.Pointer(&count))); ok == 0 || count == 0 {
		return fmt.Errorf("no DDC/CI handle: %w", err)
	}
	physical := make([]winapi.PhysicalMonitor, count)
	if ok, _, err := winapi.GetPhysicalMonitors.Call(monitor, uintptr(count), uintptr(unsafe.Pointer(&physical[0]))); ok == 0 {
		return fmt.Errorf("no DDC/CI handle: %w", err)
	}
	defer winapi.DestroyPhysicalMonitors.Call(uintptr(count), uintptr(unsafe.Pointer(&physical[0])))

	var errs []error
	for _, handle := range physical {
		errs = append(errs, op(handle.Handle))
	}
	return errors.Join(errs...)
}
