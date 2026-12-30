package winapi

import (
	"golang.org/x/sys/windows"
)

var (
	user32  = windows.NewLazySystemDLL("user32.dll")
	shell32 = windows.NewLazySystemDLL("shell32.dll")
	dxva2   = windows.NewLazySystemDLL("dxva2.dll")

	EnumDisplayMonitors     = user32.NewProc("EnumDisplayMonitors")
	GetMonitorInfo          = user32.NewProc("GetMonitorInfoW")
	EnumDisplayDevices      = user32.NewProc("EnumDisplayDevicesW")
	RegisterHotKey          = user32.NewProc("RegisterHotKey")
	UnregisterHotKey        = user32.NewProc("UnregisterHotKey")
	RegisterClassEx         = user32.NewProc("RegisterClassExW")
	CreateWindowEx          = user32.NewProc("CreateWindowExW")
	DestroyWindow           = user32.NewProc("DestroyWindow")
	DefWindowProc           = user32.NewProc("DefWindowProcW")
	GetMessage              = user32.NewProc("GetMessageW")
	TranslateMessage        = user32.NewProc("TranslateMessage")
	DispatchMessage         = user32.NewProc("DispatchMessageW")
	PostMessage             = user32.NewProc("PostMessageW")
	PostQuitMessage         = user32.NewProc("PostQuitMessage")
	CreatePopupMenu         = user32.NewProc("CreatePopupMenu")
	AppendMenu              = user32.NewProc("AppendMenuW")
	TrackPopupMenu          = user32.NewProc("TrackPopupMenu")
	DestroyMenu             = user32.NewProc("DestroyMenu")
	SetForegroundWindow     = user32.NewProc("SetForegroundWindow")
	GetCursorPos            = user32.NewProc("GetCursorPos")
	LoadIcon                = user32.NewProc("LoadIconW")
	FindWindow              = user32.NewProc("FindWindowW")
	RegisterWindowMessage   = user32.NewProc("RegisterWindowMessageW")
	MessageBox              = user32.NewProc("MessageBoxW")
	GetDisplayConfigSizes   = user32.NewProc("GetDisplayConfigBufferSizes")
	QueryDisplayConfig      = user32.NewProc("QueryDisplayConfig")
	SetDisplayConfig        = user32.NewProc("SetDisplayConfig")
	DisplayConfigDeviceInfo = user32.NewProc("DisplayConfigGetDeviceInfo")
	ShellNotifyIcon         = shell32.NewProc("Shell_NotifyIconW")
	GetNumberOfPhysicalMons = dxva2.NewProc("GetNumberOfPhysicalMonitorsFromHMONITOR")
	GetPhysicalMonitors     = dxva2.NewProc("GetPhysicalMonitorsFromHMONITOR")
	SetVCPFeature           = dxva2.NewProc("SetVCPFeature")
	GetVCPFeature           = dxva2.NewProc("GetVCPFeatureAndVCPFeatureReply")
	DestroyPhysicalMonitors = dxva2.NewProc("DestroyPhysicalMonitors")
)

const (
	WMDestroy      = 0x0002
	WMClose        = 0x0010
	WMNull         = 0x0000
	WMCommand      = 0x0111
	WMHotkey       = 0x0312
	WMApp          = 0x8000
	WMLButtonUp    = 0x0202
	WMRButtonUp    = 0x0205
	WMContextMenu  = 0x007B
	MFString       = 0x0000
	MFGrayed       = 0x0001
	MFSeparator    = 0x0800
	TPMRightButton = 0x0002
	TPMNoNotify    = 0x0080
	TPMReturnCmd   = 0x0100
	NIMAdd         = 0x0000
	NIMModify      = 0x0001
	NIMDelete      = 0x0002
	NIFMessage     = 0x0001
	NIFIcon        = 0x0002
	NIFTip         = 0x0004
	NIFInfo        = 0x0010
	NIIFInfo       = 0x0001
	NIIFWarning    = 0x0002
	NIIFError      = 0x0003
	ModNoRepeat    = 0x4000
	IDIApplication = 32512
	HWNDMessage    = ^uintptr(2)
	MBIconInfo     = 0x0040
	EDDInterface   = 0x0001

	QDCAllPaths              = 0x0001
	SDCTopologySupplied      = 0x0010
	SDCApply                 = 0x0080
	SDCAllowPathOrderChanges = 0x2000
	PathActive               = 0x0001
	ModeIndexInvalid         = 0xFFFFFFFF
	DeviceInfoTargetName     = 2

	notifyTipSize        = 128
	notifyInfoSize       = 256
	notifyInfoTitleSize  = 64
	deviceNameSize       = 32
	deviceTextSize       = 128
	monitorTextSize      = 128
	rationalFields       = 2
	modeInfoSize         = 64
	friendlyNameSize     = 64
	targetDevicePathSize = 128
)

type Point struct {
	X, Y int32
}

type Msg struct {
	Hwnd     uintptr
	Message  uint32
	WParam   uintptr
	LParam   uintptr
	Time     uint32
	Pt       Point
	LPrivate uint32
}

type WndClassEx struct {
	Size       uint32
	Style      uint32
	WndProc    uintptr
	ClsExtra   int32
	WndExtra   int32
	Instance   windows.Handle
	Icon       uintptr
	Cursor     uintptr
	Background uintptr
	MenuName   *uint16
	ClassName  *uint16
	IconSm     uintptr
}

type NotifyIconData struct {
	Size            uint32
	Wnd             uintptr
	ID              uint32
	Flags           uint32
	CallbackMessage uint32
	Icon            uintptr
	Tip             [notifyTipSize]uint16
	State           uint32
	StateMask       uint32
	Info            [notifyInfoSize]uint16
	Version         uint32
	InfoTitle       [notifyInfoTitleSize]uint16
	InfoFlags       uint32
	GUIDItem        windows.GUID
	BalloonIcon     uintptr
}

type Rect struct {
	Left, Top, Right, Bottom int32
}

type MonitorInfoEx struct {
	Size    uint32
	Monitor Rect
	Work    Rect
	Flags   uint32
	Device  [deviceNameSize]uint16
}

type DisplayDevice struct {
	Size         uint32
	DeviceName   [deviceNameSize]uint16
	DeviceString [deviceTextSize]uint16
	StateFlags   uint32
	DeviceID     [deviceTextSize]uint16
	DeviceKey    [deviceTextSize]uint16
}

type PhysicalMonitor struct {
	Handle      uintptr
	Description [monitorTextSize]uint16
}

type LUID struct {
	Low  uint32
	High int32
}

type PathSourceInfo struct {
	Adapter     LUID
	ID          uint32
	ModeIndex   uint32
	StatusFlags uint32
}

type PathTargetInfo struct {
	Adapter          LUID
	ID               uint32
	ModeIndex        uint32
	OutputTechnology uint32
	Rotation         uint32
	Scaling          uint32
	RefreshRate      [rationalFields]uint32
	ScanLineOrdering uint32
	Available        int32
	StatusFlags      uint32
}

type PathInfo struct {
	Source PathSourceInfo
	Target PathTargetInfo
	Flags  uint32
}

type ModeInfo [modeInfoSize]byte

type DeviceInfoHeader struct {
	Type    uint32
	Size    uint32
	Adapter LUID
	ID      uint32
}

type TargetDeviceName struct {
	Header            DeviceInfoHeader
	Flags             uint32
	OutputTechnology  uint32
	ManufacturerID    uint16
	ProductCodeID     uint16
	ConnectorInstance uint32
	FriendlyName      [friendlyNameSize]uint16
	DevicePath        [targetDevicePathSize]uint16
}

func CopyUTF16(dst []uint16, text string) {
	encoded, _ := windows.UTF16FromString(text)
	if len(encoded) > len(dst) {
		encoded = encoded[:len(dst)]
		encoded[len(encoded)-1] = 0
	}
	copy(dst, encoded)
}
