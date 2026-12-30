package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/brents-org/xbox-desk/internal/auth"
	"github.com/brents-org/xbox-desk/internal/config"
	"github.com/brents-org/xbox-desk/internal/desk"
	"github.com/brents-org/xbox-desk/internal/hotkey"
	"github.com/brents-org/xbox-desk/internal/install"
	"github.com/brents-org/xbox-desk/internal/monitor"
	"github.com/brents-org/xbox-desk/internal/report"
	"github.com/brents-org/xbox-desk/internal/tray"
	"github.com/brents-org/xbox-desk/internal/update"
	"github.com/brents-org/xbox-desk/internal/xbox"
	"golang.org/x/sys/windows"
)

var version = devVersion

const (
	appTitle       = "Xbox Desk"
	windowClass    = "XboxDeskTray"
	mutexName      = `Local\XboxDesk`
	dataFolder     = "XboxDesk"
	settingsFile   = "settings.json"
	cacheFile      = "msal.cache"
	logFile        = "xbox-desk.log"
	maxLogBytes    = 1 << 20
	httpTimeout    = 60 * time.Second
	switchTimeout  = 90 * time.Second
	signInTimeout  = 5 * time.Minute
	handoverWait   = 10 * time.Second
	handoverPoll   = 200 * time.Millisecond
	finishArgCount = 3
	finishPIDArg   = 2
	devVersion     = "dev"
	dataMode       = 0o700
	logMode        = 0o600
	previousLog    = ".1"
	fileExplorer   = "explorer.exe"
	sentenceEnd    = "."
	exitLabel      = "Exit"
	localAppData   = "LOCALAPPDATA"
	errKey         = "err"
	versionKey     = "version"
	chordKey       = "chord"
	modeKey        = "mode"
	startedEvent   = "started"
	settingsEvent  = "settings"
	trayEvent      = "tray"
	hotkeyEvent    = "hotkey"
	switchEvent    = "switch"
	signInEvent    = "sign-in"
	signOutEvent   = "sign-out"
	updateEvent    = "update"
	flagPortable   = "--portable"
	appName        = "xbox-desk"
)

const (
	menuConsole = iota + 1
	menuPC
	menuAccount
	menuSignIn
	menuVersion
	menuUpdate
	menuFolder
	menuExit
)

func main() {
	self, err := os.Executable()
	if err != nil {
		tray.Alert(appTitle, err.Error())
		return
	}
	args := os.Args[1:]
	switch {
	case len(args) == finishArgCount && args[0] == install.FlagFinish:
		pid, _ := strconv.Atoi(args[finishPIDArg])
		_ = install.FinishUninstall(args[1], pid)
	case len(args) > 0 && args[0] == install.FlagUninstall:
		uninstall(self)
	case !install.IsInstalledCopy(self) && !slices.Contains(args, flagPortable):
		installAndRelaunch(self)
	default:
		os.Exit(run(self, args))
	}
}

func dataDir() string {
	return filepath.Join(os.Getenv(localAppData), dataFolder)
}

func uninstall(self string) {
	tray.CloseRunning(windowClass)
	waitForHandover()
	err := install.Uninstall(self)
	if err != nil {
		tray.Alert(appTitle, "Uninstall finished with errors: "+err.Error())
		return
	}
	tray.Alert(appTitle, "Xbox Desk was removed. Your settings stay in "+dataDir()+sentenceEnd)
}

func installAndRelaunch(self string) {
	tray.CloseRunning(windowClass)
	waitForHandover()
	installed, err := install.Install(self, version)
	if err != nil {
		tray.Alert(appTitle, "Install failed: "+err.Error())
		return
	}
	if err := exec.Command(installed, install.FlagInstalled).Start(); err != nil {
		tray.Alert(appTitle, "Installed, but it would not start: "+err.Error())
	}
}

func waitForHandover() {
	name, _ := windows.UTF16PtrFromString(mutexName)
	deadline := time.Now().Add(handoverWait)
	for time.Now().Before(deadline) {
		handle, err := windows.OpenMutex(windows.SYNCHRONIZE, false, name)
		if err != nil {
			return
		}
		_ = windows.CloseHandle(handle)
		time.Sleep(handoverPoll)
	}
}

type app struct {
	self     string
	cfg      config.Config
	log      *slog.Logger
	tray     *tray.Tray
	signIn   *auth.SignIn
	xbox     *xbox.Client
	switcher *desk.Switcher
	updater  *update.Updater
	ctx      context.Context

	signedIn atomic.Bool
	staged   atomic.Pointer[stagedUpdate]
	busy     sync.Mutex
}

type stagedUpdate struct {
	path    string
	version string
}

func run(self string, args []string) int {
	name, _ := windows.UTF16PtrFromString(mutexName)
	mutex, err := windows.CreateMutex(nil, false, name)
	if errors.Is(err, windows.ERROR_ALREADY_EXISTS) {
		return 0
	}
	if err != nil {
		tray.Alert(appTitle, err.Error())
		return 1
	}

	update.Cleanup(self)
	_ = os.MkdirAll(dataDir(), dataMode)
	logPath := filepath.Join(dataDir(), logFile)
	logger, closeLog := openLog(logPath)
	defer closeLog()

	cfg, cfgErr := config.Load(filepath.Join(dataDir(), settingsFile))
	logger = slog.New(report.Handler{
		Handler: logger.Handler(),
		Reporter: &report.Reporter{
			Command:     cfg.Errors.Command,
			RepeatAfter: cfg.Errors.RepeatAfter.Duration,
			App:         appName,
			Version:     version,
			LogPath:     logPath,
			Start:       startHidden,
		},
		Skip: report.Is(xbox.ErrNotSignedIn, xbox.ErrConsoleUnreachable),
	})
	httpClient := &http.Client{Timeout: httpTimeout}
	signIn, err := auth.New(cfg.Xbox, &auth.FileCache{Path: filepath.Join(dataDir(), cacheFile), Protect: auth.DPAPI{}})
	if err != nil {
		tray.Alert(appTitle, "Sign-in setup failed: "+err.Error())
		return 1
	}
	client := xbox.NewClient(httpClient, signIn)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	a := &app{
		self:     self,
		cfg:      cfg,
		log:      logger,
		signIn:   signIn,
		xbox:     client,
		switcher: desk.NewSwitcher(monitor.DDC{}, client, cfg),
		updater:  update.New(httpClient, cfg.Updates.Repository, version),
		ctx:      ctx,
	}
	logger.Info(startedEvent, versionKey, version)

	handlers := tray.Handlers{Menu: a.menu, OnMenu: a.onMenu, OnHotkey: a.onHotkey}
	err = tray.Run(windowClass, appTitle, handlers, func(t *tray.Tray) {
		a.tray = t
		a.registerHotkeys()
		if cfgErr != nil {
			logger.Warn(settingsEvent, errKey, cfgErr)
			a.notify("Settings ignored: "+cfgErr.Error(), tray.Warning)
		}
		if len(args) > 0 && args[0] == install.FlagInstalled {
			a.notify(fmt.Sprintf("Installed. %s switches to the Xbox, %s back to the PC.", cfg.Hotkeys.Console, cfg.Hotkeys.PC), tray.Info)
		}
		go a.refreshSignedIn()
		go a.updateLoop()
	})
	cancel()
	if err != nil {
		logger.Error(trayEvent, errKey, err)
		tray.Alert(appTitle, err.Error())
		return 1
	}
	if staged := a.staged.Load(); staged != nil {
		a.restartInto(staged, mutex)
	}
	return 0
}

func openLog(path string) (*slog.Logger, func()) {
	if info, err := os.Stat(path); err == nil && info.Size() > maxLogBytes {
		_ = os.Rename(path, path+previousLog)
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, logMode)
	if err != nil {
		return slog.New(slog.DiscardHandler), func() {}
	}
	return slog.New(slog.NewTextHandler(file, nil)), func() { _ = file.Close() }
}

func startHidden(command []string, stdin []byte) error {
	cmd := exec.Command(command[0], command[1:]...)
	cmd.Stdin = bytes.NewReader(stdin)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }()
	return nil
}

func (a *app) registerHotkeys() {
	for id, text := range map[int]string{menuConsole: a.cfg.Hotkeys.Console, menuPC: a.cfg.Hotkeys.PC} {
		chord, err := hotkey.Parse(text)
		if err == nil {
			err = a.tray.RegisterHotkey(id, chord)
		}
		if err != nil {
			a.log.Warn(hotkeyEvent, chordKey, text, errKey, err)
			a.notify(fmt.Sprintf("Hotkey %s is unavailable: %v", text, err), tray.Warning)
		}
	}
}

func (a *app) menu() []tray.Item {
	account, action := "Signed out of Xbox", "Sign in to Xbox..."
	if a.signedIn.Load() {
		account, action = "Signed in to Xbox", "Sign out"
	}
	return []tray.Item{
		{ID: menuConsole, Label: fmt.Sprintf("Switch to Xbox\t%s", a.cfg.Hotkeys.Console)},
		{ID: menuPC, Label: fmt.Sprintf("Switch to PC\t%s", a.cfg.Hotkeys.PC)},
		{Separator: true},
		{ID: menuAccount, Label: account, Disabled: true},
		{ID: menuSignIn, Label: action},
		{Separator: true},
		{ID: menuVersion, Label: "Version " + version, Disabled: true},
		{ID: menuUpdate, Label: "Check for updates"},
		{ID: menuFolder, Label: "Open settings and log folder"},
		{ID: menuExit, Label: exitLabel},
	}
}

func (a *app) onHotkey(id int) {
	a.onMenu(id)
}

func (a *app) onMenu(id int) {
	switch id {
	case menuConsole:
		go a.switchTo(desk.Console)
	case menuPC:
		go a.switchTo(desk.PC)
	case menuSignIn:
		go a.toggleSignIn()
	case menuUpdate:
		go a.checkForUpdate(true)
	case menuFolder:
		_ = exec.Command(fileExplorer, dataDir()).Start()
	case menuExit:
		a.tray.Quit()
	}
}

func (a *app) switchTo(mode desk.Mode) {
	ctx, cancel := context.WithTimeout(a.ctx, switchTimeout)
	defer cancel()
	result := a.switcher.Switch(ctx, mode)
	if err := result.Err(); err != nil {
		a.log.Warn(switchEvent, modeKey, mode, errKey, err)
		a.notify(err.Error(), tray.Warning)
		return
	}
	a.log.Info(switchEvent, modeKey, mode)
}

func (a *app) toggleSignIn() {
	if !a.busy.TryLock() {
		return
	}
	defer a.busy.Unlock()
	defer a.refreshSignedIn()

	if a.signedIn.Load() {
		if err := a.signIn.SignOut(a.ctx); err != nil {
			a.log.Warn(signOutEvent, errKey, err)
			a.notify("Sign-out failed: "+err.Error(), tray.Error)
		}
		a.xbox.Forget()
		a.switcher.Forget()
		return
	}

	ctx, cancel := context.WithTimeout(a.ctx, signInTimeout)
	defer cancel()
	consoles, err := a.xbox.SignIn(ctx)
	switch {
	case err != nil:
		a.log.Warn(signInEvent, errKey, err)
		a.notify("Sign-in failed: "+err.Error(), tray.Error)
	case len(consoles) == 0:
		a.notify("Signed in, but no Xbox is linked to this account.", tray.Warning)
	default:
		a.notify("Signed in. Controlling "+consoles[0].Name+sentenceEnd, tray.Info)
	}
}

func (a *app) refreshSignedIn() {
	a.signedIn.Store(a.signIn.SignedIn(a.ctx))
}

func (a *app) updateLoop() {
	wait := a.cfg.Updates.FirstCheckAfter.Duration
	for {
		select {
		case <-a.ctx.Done():
			return
		case <-time.After(wait):
		}
		if a.checkForUpdate(false) {
			return
		}
		wait = a.cfg.Updates.CheckEvery.Duration
	}
}

func (a *app) checkForUpdate(manual bool) bool {
	if version == devVersion {
		if manual {
			a.notify("This is a development build; it does not update itself.", tray.Info)
		}
		return false
	}
	release, err := a.updater.Latest(a.ctx)
	if errors.Is(err, update.ErrNotNewer) {
		if manual {
			a.notify("Version "+version+" is the latest.", tray.Info)
		}
		return false
	}
	if err == nil {
		var staged string
		staged, err = a.updater.Stage(a.ctx, release, a.self)
		if err == nil {
			a.log.Info("update staged", versionKey, release.Version)
			a.staged.Store(&stagedUpdate{path: staged, version: release.Version})
			a.tray.Quit()
			return true
		}
	}
	a.log.Warn(updateEvent, errKey, err)
	if manual {
		a.notify("Update check failed: "+err.Error(), tray.Warning)
	}
	return false
}

func (a *app) restartInto(staged *stagedUpdate, mutex windows.Handle) {
	if err := update.Swap(a.self, staged.path); err != nil {
		a.log.Error("update swap", errKey, err)
		return
	}
	if err := install.Register(a.self, staged.version); err != nil {
		a.log.Warn("update register", errKey, err)
	}
	_ = windows.CloseHandle(mutex)
	if err := exec.Command(a.self).Start(); err != nil {
		a.log.Error("update restart", errKey, err)
	}
	a.log.Info("restarted into update", versionKey, staged.version)
}

func (a *app) notify(text string, level tray.Level) {
	if a.tray != nil {
		a.tray.Notify(appTitle, text, level)
	}
}
