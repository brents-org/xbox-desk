package monitor

import (
	"fmt"
	"time"
	"unsafe"

	"github.com/brents-org/xbox-desk/internal/winapi"
	"golang.org/x/sys/windows"
)

const (
	reattachWait = 6 * time.Second
	reattachPoll = 250 * time.Millisecond
	highPartBits = 32
)

func reattach(modelID string) (bool, error) {
	return retopologize(modelID, Reattach)
}

func detach(modelID string) (bool, error) {
	return retopologize(modelID, Detach)
}

func retopologize(modelID string, choose func([]Path, string) ([]int, bool)) (bool, error) {
	var pathCount, modeCount uint32
	if rc, _, _ := winapi.GetDisplayConfigSizes.Call(winapi.QDCAllPaths, uintptr(unsafe.Pointer(&pathCount)), uintptr(unsafe.Pointer(&modeCount))); rc != 0 {
		return false, fmt.Errorf("GetDisplayConfigBufferSizes: %w", windows.Errno(rc))
	}
	if pathCount == 0 {
		return false, nil
	}
	raw := make([]winapi.PathInfo, pathCount)
	modes := make([]winapi.ModeInfo, modeCount+1)
	if rc, _, _ := winapi.QueryDisplayConfig.Call(winapi.QDCAllPaths, uintptr(unsafe.Pointer(&pathCount)), uintptr(unsafe.Pointer(&raw[0])), uintptr(unsafe.Pointer(&modeCount)), uintptr(unsafe.Pointer(&modes[0])), 0); rc != 0 {
		return false, fmt.Errorf("QueryDisplayConfig: %w", windows.Errno(rc))
	}
	raw = raw[:pathCount]

	paths := make([]Path, len(raw))
	for i, info := range raw {
		paths[i] = Path{
			Adapter:   uint64(info.Target.Adapter.Low) | uint64(uint32(info.Target.Adapter.High))<<highPartBits,
			Source:    info.Source.ID,
			Target:    info.Target.ID,
			Active:    info.Flags&winapi.PathActive != 0,
			Available: info.Target.Available != 0,
			Device:    targetDevicePath(info.Target),
		}
	}
	chosen, ok := choose(paths, modelID)
	if !ok {
		return false, nil
	}

	apply := make([]winapi.PathInfo, 0, len(chosen))
	for _, i := range chosen {
		info := raw[i]
		info.Flags = winapi.PathActive
		info.Source.ModeIndex = winapi.ModeIndexInvalid
		info.Target.ModeIndex = winapi.ModeIndexInvalid
		apply = append(apply, info)
	}
	flags := uintptr(winapi.SDCApply | winapi.SDCTopologySupplied | winapi.SDCAllowPathOrderChanges)
	if rc, _, _ := winapi.SetDisplayConfig.Call(uintptr(len(apply)), uintptr(unsafe.Pointer(&apply[0])), 0, 0, flags); rc != 0 {
		return false, fmt.Errorf("SetDisplayConfig: %w", windows.Errno(rc))
	}
	return true, nil
}

func targetDevicePath(target winapi.PathTargetInfo) string {
	name := winapi.TargetDeviceName{Header: winapi.DeviceInfoHeader{
		Type:    winapi.DeviceInfoTargetName,
		Size:    uint32(unsafe.Sizeof(winapi.TargetDeviceName{})),
		Adapter: target.Adapter,
		ID:      target.ID,
	}}
	if rc, _, _ := winapi.DisplayConfigDeviceInfo.Call(uintptr(unsafe.Pointer(&name))); rc != 0 {
		return ""
	}
	return windows.UTF16ToString(name.DevicePath[:])
}

func waitForMonitor(modelID string) []uintptr {
	deadline := time.Now().Add(reattachWait)
	for {
		if found := matching(modelID); len(found) > 0 || time.Now().After(deadline) {
			return found
		}
		time.Sleep(reattachPoll)
	}
}
