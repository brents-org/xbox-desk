package install

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const (
	appFolder         = "xbox-desk"
	exeName           = "xbox-desk.exe"
	programsFolder    = "Programs"
	runKeyPath        = `Software\Microsoft\Windows\CurrentVersion\Run`
	uninstallKeyPath  = `Software\Microsoft\Windows\CurrentVersion\Uninstall\xbox-desk`
	runValue          = "XboxDesk"
	displayName       = "Xbox Desk"
	publisher         = "brents-org"
	FlagUninstall     = "--uninstall"
	FlagFinish        = "--finish-uninstall"
	FlagInstalled     = "--installed"
	oldSuffix         = ".old"
	waitForExitMillis = 30_000
	localAppData      = "LOCALAPPDATA"
	programDirMode    = 0o755
	nameValue         = "DisplayName"
	versionValue      = "DisplayVersion"
	publisherValue    = "Publisher"
	iconValue         = "DisplayIcon"
	locationValue     = "InstallLocation"
	uninstallValue    = "UninstallString"
	noModifyValue     = "NoModify"
	noRepairValue     = "NoRepair"
	doubleQuote       = `"`
)

func Dir() string {
	return filepath.Join(os.Getenv(localAppData), programsFolder, appFolder)
}

func ExePath() string {
	return filepath.Join(Dir(), exeName)
}

func IsInstalledCopy(self string) bool {
	return strings.EqualFold(filepath.Clean(self), filepath.Clean(ExePath()))
}

func Install(self, version string) (string, error) {
	target := ExePath()
	if err := os.MkdirAll(Dir(), programDirMode); err != nil {
		return "", err
	}
	_ = os.Remove(target + oldSuffix)
	if _, err := os.Stat(target); err == nil {
		if err := os.Rename(target, target+oldSuffix); err != nil {
			return "", fmt.Errorf("the installed copy is locked: %w", err)
		}
	}
	if err := copyFile(self, target); err != nil {
		_ = os.Rename(target+oldSuffix, target)
		return "", err
	}
	return target, Register(target, version)
}

func Register(exe, version string) error {
	run, _, err := registry.CreateKey(registry.CURRENT_USER, runKeyPath, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer run.Close()
	if err := run.SetStringValue(runValue, quote(exe)); err != nil {
		return err
	}

	entry, _, err := registry.CreateKey(registry.CURRENT_USER, uninstallKeyPath, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer entry.Close()
	values := map[string]string{
		nameValue:      displayName,
		versionValue:   version,
		publisherValue: publisher,
		iconValue:      exe,
		locationValue:  filepath.Dir(exe),
		uninstallValue: quote(exe) + " " + FlagUninstall,
	}
	for name, value := range values {
		if err := entry.SetStringValue(name, value); err != nil {
			return err
		}
	}
	for _, name := range []string{noModifyValue, noRepairValue} {
		if err := entry.SetDWordValue(name, 1); err != nil {
			return err
		}
	}
	return nil
}

func Uninstall(self string) error {
	var errs []error
	if run, err := registry.OpenKey(registry.CURRENT_USER, runKeyPath, registry.SET_VALUE); err == nil {
		if err := run.DeleteValue(runValue); err != nil && !errors.Is(err, registry.ErrNotExist) {
			errs = append(errs, err)
		}
		run.Close()
	}
	if err := registry.DeleteKey(registry.CURRENT_USER, uninstallKeyPath); err != nil && !errors.Is(err, registry.ErrNotExist) {
		errs = append(errs, err)
	}
	errs = append(errs, scheduleRemoval(self))
	return errors.Join(errs...)
}

func scheduleRemoval(self string) error {
	helper := filepath.Join(os.TempDir(), fmt.Sprintf("xbox-desk-uninstall-%d.exe", os.Getpid()))
	if err := copyFile(self, helper); err != nil {
		return err
	}
	command := exec.Command(helper, FlagFinish, Dir(), strconv.Itoa(os.Getpid()))
	return command.Start()
}

func FinishUninstall(dir string, pid int) error {
	if process, err := windows.OpenProcess(windows.SYNCHRONIZE, false, uint32(pid)); err == nil {
		_, _ = windows.WaitForSingleObject(process, waitForExitMillis)
		_ = windows.CloseHandle(process)
	}
	if !strings.EqualFold(filepath.Clean(dir), filepath.Clean(Dir())) {
		return fmt.Errorf("refusing to remove %s: it is not the install directory", dir)
	}
	return os.RemoveAll(dir)
}

func copyFile(from, to string) error {
	source, err := os.Open(from)
	if err != nil {
		return err
	}
	defer source.Close()
	target, err := os.Create(to)
	if err != nil {
		return err
	}
	_, copyErr := io.Copy(target, source)
	return errors.Join(copyErr, target.Close())
}

func quote(path string) string {
	return doubleQuote + path + doubleQuote
}
