package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

type Desktop struct {
	nativeDir string
	sessionBridge
}

// Use the same transactional profile store and import validation as the other desktops.
func (d *Desktop) Profiles(request string) (string, error) {
	if len(request) > 300*1024 {
		return "", errors.New("request_too_large")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, filepath.Join(d.nativeDir, "geekoctunnel-bridge"))
	configureChild(cmd)
	cmd.Stdin = bytes.NewBufferString(request)
	result, err := cmd.Output()
	if err != nil || !json.Valid(result) {
		return "", errors.New("native_bridge_failed")
	}
	return string(result), nil
}

func (d *Desktop) Export(window *mygo.Window) error {
	raw, err := d.Profiles(`{"schemaVersion":1,"requestId":"export","operation":"snapshot"}`)
	if err != nil {
		return err
	}
	var reply struct {
		Ok       bool
		Document json.RawMessage
	}
	if json.Unmarshal([]byte(raw), &reply) != nil || !reply.Ok {
		return errors.New("config_read_failed")
	}
	path, err := mygo.Dialog.Save(mygo.SaveDialogOptions{Parent: window, Title: "导出服务器配置", DefaultPath: "geekoctunnel-profiles.json"})
	if err != nil || path == "" {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".geekoctunnel-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.Write(reply.Document)
	closeErr := tmp.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(tmp.Name(), path)
}

func main() {
	exe, err := os.Executable()
	if err != nil {
		log.Fatal(err)
	}
	if (runtime.GOOS == "windows" || runtime.GOOS == "linux") && os.Getenv("MYGO_GPU") == "" {
		os.Setenv("MYGO_GPU", "0")
	}
	mygo.App.SetName("GeekOCTunnel")
	if !mygo.App.RequestSingleInstanceLock() {
		return
	}
	dir, library := nativePaths(filepath.Dir(exe))
	sessions, err := loadSessions(library)
	if err != nil {
		log.Fatal(err)
	}
	d := &Desktop{nativeDir: dir, sessionBridge: sessions}
	screen := newWorkspace(d)
	mygo.App.OnBeforeQuit(func(e *mygo.QuitEvent) {
		if screen.quitBypass {
			if screen.tray != nil {
				screen.tray.Destroy()
				screen.tray = nil
			}
			return
		}
		if screen.tray != nil {
			screen.tray.Destroy()
			screen.tray = nil
		}
		if d.stopAll() {
			screen.requestQuit()
			e.PreventDefault()
		}
	})
	mygo.App.WhenReady(func() {
		screen.reloadAsync()
		screen.openWindow()
		screen.installTray()
		mygo.App.OnWindowAllClosed(func() {
			if screen.window != nil {
				mygo.App.Quit()
			}
		})
		mygo.App.OnSecondInstance(func([]string, string) { screen.show() })
		go d.forward(screen.receiveOnMain)

	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}

func (a *workspace) openWindow() {
	window := mygo.NewWindow(mygo.WindowOptions{Title: "GeekOCTunnel", Content: ui.View(a.view), Width: 1000, Height: 700, MinWidth: 760, MinHeight: 600})
	a.window = window
	if err := window.SetIcon(appIcon); err != nil {
		log.Print("window icon: ", err)
	}
	window.OnMinimize(func() {
		if a.tray != nil && a.prefs.MinimizeToTray {
			a.hide()
		}
	})
	window.OnRestore(a.armStats)
	window.OnClose(func(e *mygo.CloseEvent) {
		if a.hideOnClose() {
			e.PreventDefault()
		} else if a.backend.stopAll() {
			a.requestQuit()
			e.PreventDefault()
		}
	})
}
func (a *workspace) receiveOnMain(m envelope) {
	if a.window != nil {
		a.window.Update(func() { a.receive(m) })
	} else {
		a.receive(m)
	}
	if a.popup != nil && !a.popup.IsDestroyed() {
		a.popup.Update(func() {})
	}
}
