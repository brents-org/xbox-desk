package tray

import (
	"errors"
	"fmt"
	"runtime"
	"sync"
	"unsafe"

	"github.com/brents-org/xbox-desk/internal/hotkey"
	"github.com/brents-org/xbox-desk/internal/winapi"
	"golang.org/x/sys/windows"
)

type Level uint32

const (
	Info    Level = winapi.NIIFInfo
	Warning Level = winapi.NIIFWarning
	Error   Level = winapi.NIIFError
)

type Item struct {
	ID        int
	Label     string
	Disabled  bool
	Separator bool
}

type Handlers struct {
	Menu     func() []Item
	OnMenu   func(id int)
	OnHotkey func(id int)
}

type Tray struct {
	hwnd     uintptr
	icon     uintptr
	tip      string
	handlers Handlers
	hotkeys  []int
	mu       sync.Mutex
}

const (
	trayCallback  = winapi.WMApp + 1
	trayIconID    = 1
	taskbarReload = "TaskbarCreated"
	lowWord       = 0xFFFF
)

var (
	current        *Tray
	taskbarCreated uintptr
	wndProc        = windows.NewCallback(dispatch)
)

func Run(className, tip string, handlers Handlers, ready func(*Tray)) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	class, err := windows.UTF16PtrFromString(className)
	if err != nil {
		return err
	}
	instance, err := currentModule()
	if err != nil {
		return err
	}
	register := winapi.WndClassEx{Size: uint32(unsafe.Sizeof(winapi.WndClassEx{})), WndProc: wndProc, Instance: instance, ClassName: class}
	if atom, _, err := winapi.RegisterClassEx.Call(uintptr(unsafe.Pointer(&register))); atom == 0 {
		return fmt.Errorf("RegisterClassEx: %w", err)
	}
	reload, _ := windows.UTF16PtrFromString(taskbarReload)
	taskbarCreated, _, _ = winapi.RegisterWindowMessage.Call(uintptr(unsafe.Pointer(reload)))

	icon, _, _ := winapi.LoadIcon.Call(0, winapi.IDIApplication)
	current = &Tray{icon: icon, tip: tip, handlers: handlers}
	hwnd, _, err := winapi.CreateWindowEx.Call(0, uintptr(unsafe.Pointer(class)), uintptr(unsafe.Pointer(class)), 0, 0, 0, 0, 0, 0, 0, uintptr(instance), 0)
	if hwnd == 0 {
		return fmt.Errorf("CreateWindowEx: %w", err)
	}
	current.hwnd = hwnd
	if err := current.addIcon(); err != nil {
		return err
	}
	defer current.removeIcon()
	defer current.unregisterHotkeys()

	ready(current)

	var msg winapi.Msg
	for {
		result, _, _ := winapi.GetMessage.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
		if int32(result) <= 0 {
			return nil
		}
		_, _, _ = winapi.TranslateMessage.Call(uintptr(unsafe.Pointer(&msg)))
		_, _, _ = winapi.DispatchMessage.Call(uintptr(unsafe.Pointer(&msg)))
	}
}

func (t *Tray) RegisterHotkey(id int, chord hotkey.Chord) error {
	ok, _, err := winapi.RegisterHotKey.Call(t.hwnd, uintptr(id), uintptr(chord.Modifiers)|winapi.ModNoRepeat, uintptr(chord.VirtualKey))
	if ok == 0 {
		return err
	}
	t.hotkeys = append(t.hotkeys, id)
	return nil
}

func (t *Tray) Notify(title, text string, level Level) {
	t.mu.Lock()
	defer t.mu.Unlock()
	data := t.iconData(winapi.NIFInfo)
	winapi.CopyUTF16(data.InfoTitle[:], title)
	winapi.CopyUTF16(data.Info[:], text)
	data.InfoFlags = uint32(level)
	_, _, _ = winapi.ShellNotifyIcon.Call(winapi.NIMModify, uintptr(unsafe.Pointer(&data)))
}

func (t *Tray) Quit() {
	_, _, _ = winapi.PostMessage.Call(t.hwnd, winapi.WMClose, 0, 0)
}

func CloseRunning(className string) bool {
	class, err := windows.UTF16PtrFromString(className)
	if err != nil {
		return false
	}
	hwnd, _, _ := winapi.FindWindow.Call(uintptr(unsafe.Pointer(class)), 0)
	if hwnd == 0 {
		return false
	}
	_, _, _ = winapi.PostMessage.Call(hwnd, winapi.WMClose, 0, 0)
	return true
}

func Alert(title, text string) {
	t, _ := windows.UTF16PtrFromString(title)
	m, _ := windows.UTF16PtrFromString(text)
	_, _, _ = winapi.MessageBox.Call(0, uintptr(unsafe.Pointer(m)), uintptr(unsafe.Pointer(t)), winapi.MBIconInfo)
}

func (t *Tray) iconData(flags uint32) winapi.NotifyIconData {
	data := winapi.NotifyIconData{
		Size:            uint32(unsafe.Sizeof(winapi.NotifyIconData{})),
		Wnd:             t.hwnd,
		ID:              trayIconID,
		Flags:           flags,
		CallbackMessage: trayCallback,
		Icon:            t.icon,
	}
	winapi.CopyUTF16(data.Tip[:], t.tip)
	return data
}

func (t *Tray) addIcon() error {
	t.mu.Lock()
	defer t.mu.Unlock()
	data := t.iconData(winapi.NIFMessage | winapi.NIFIcon | winapi.NIFTip)
	if ok, _, _ := winapi.ShellNotifyIcon.Call(winapi.NIMAdd, uintptr(unsafe.Pointer(&data))); ok == 0 {
		return errors.New("Shell_NotifyIcon could not add the tray icon")
	}
	return nil
}

func (t *Tray) removeIcon() {
	t.mu.Lock()
	defer t.mu.Unlock()
	data := t.iconData(0)
	_, _, _ = winapi.ShellNotifyIcon.Call(winapi.NIMDelete, uintptr(unsafe.Pointer(&data)))
}

func (t *Tray) unregisterHotkeys() {
	for _, id := range t.hotkeys {
		_, _, _ = winapi.UnregisterHotKey.Call(t.hwnd, uintptr(id))
	}
}

func (t *Tray) showMenu() {
	menu, _, _ := winapi.CreatePopupMenu.Call()
	if menu == 0 {
		return
	}
	defer winapi.DestroyMenu.Call(menu)
	for _, item := range t.handlers.Menu() {
		if item.Separator {
			_, _, _ = winapi.AppendMenu.Call(menu, winapi.MFSeparator, 0, 0)
			continue
		}
		flags := uintptr(winapi.MFString)
		if item.Disabled {
			flags |= winapi.MFGrayed
		}
		label, _ := windows.UTF16PtrFromString(item.Label)
		_, _, _ = winapi.AppendMenu.Call(menu, flags, uintptr(item.ID), uintptr(unsafe.Pointer(label)))
	}
	var cursor winapi.Point
	_, _, _ = winapi.GetCursorPos.Call(uintptr(unsafe.Pointer(&cursor)))
	_, _, _ = winapi.SetForegroundWindow.Call(t.hwnd)
	chosen, _, _ := winapi.TrackPopupMenu.Call(menu, winapi.TPMRightButton|winapi.TPMReturnCmd|winapi.TPMNoNotify, uintptr(cursor.X), uintptr(cursor.Y), 0, t.hwnd, 0)
	_, _, _ = winapi.PostMessage.Call(t.hwnd, winapi.WMNull, 0, 0)
	if chosen != 0 {
		t.handlers.OnMenu(int(chosen))
	}
}

func dispatch(hwnd, message, wParam, lParam uintptr) uintptr {
	t := current
	switch {
	case t == nil || t.hwnd != hwnd && t.hwnd != 0:
	case message == trayCallback && (lParam&lowWord == winapi.WMRButtonUp || lParam&lowWord == winapi.WMLButtonUp):
		t.showMenu()
		return 0
	case message == winapi.WMHotkey:
		t.handlers.OnHotkey(int(wParam))
		return 0
	case message == taskbarCreated && taskbarCreated != 0:
		_ = t.addIcon()
		return 0
	case message == winapi.WMClose:
		_, _, _ = winapi.DestroyWindow.Call(hwnd)
		return 0
	case message == winapi.WMDestroy:
		_, _, _ = winapi.PostQuitMessage.Call(0)
		return 0
	}
	result, _, _ := winapi.DefWindowProc.Call(hwnd, message, wParam, lParam)
	return result
}

func currentModule() (windows.Handle, error) {
	var module windows.Handle
	err := windows.GetModuleHandleEx(0, nil, &module)
	return module, err
}
