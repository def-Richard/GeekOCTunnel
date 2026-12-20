package main

import (
	"bytes"
	_ "embed"
	"github.com/egoist/mygo"
	"image"
	"image/png"
	"runtime"
	"runtime/debug"
	"strings"
	"sync"
	"time"
)

//go:embed tray-states.png
var trayAtlas []byte

var (
	trayIconOnce sync.Once
	trayIcons    [4][8][]byte
)

func trayIconBytes(column, row int) []byte {
	if column < 0 || column >= len(trayIcons) || row < 0 || row >= len(trayIcons[column]) {
		return nil
	}
	trayIconOnce.Do(func() {
		atlas, err := png.Decode(bytes.NewReader(trayAtlas))
		if err != nil {
			return
		}
		sheet, ok := atlas.(interface {
			SubImage(image.Rectangle) image.Image
		})
		if !ok {
			return
		}
		for column := range trayIcons {
			for row := range trayIcons[column] {
				var encoded bytes.Buffer
				icon := sheet.SubImage(image.Rect(column*32, row*32, (column+1)*32, (row+1)*32))
				if png.Encode(&encoded, icon) == nil {
					trayIcons[column][row] = append([]byte(nil), encoded.Bytes()...)
				}
			}
		}
	})
	return trayIcons[column][row]
}

func (a *workspace) show() {
	a.releaseEpoch++
	if a.releaseTimer != nil {
		a.releaseTimer.Stop()
		a.releaseTimer = nil
	}
	if a.window == nil && a.tray != nil {
		a.openWindow()
	}
	if a.window != nil {
		if a.window.IsMinimized() {
			a.window.Restore()
		}
		a.window.Show()
		a.window.Focus()
		a.armStats()
	}
}
func (a *workspace) hideOnClose() bool {
	if a.tray == nil {
		return false
	}
	switch a.prefs.CloseBehavior {
	case "exit":
		return false
	case "tray":
		a.hide()
	default:
		a.page = "close"
		a.window.Update(func() {})
	}
	return true
}
func (a *workspace) installTray() {
	if runtime.GOOS == "darwin" {
		return
	}
	menu := mygo.NewMenu([]*mygo.MenuItem{{Label: "打开 GeekOCTunnel", Click: func(*mygo.MenuItem, *mygo.Window) { a.show() }}, {Label: "退出", Click: func(*mygo.MenuItem, *mygo.Window) { a.requestQuit() }}})
	tray, err := mygo.NewTray(mygo.TrayOptions{ID: "GeekOCTunnel", Menu: menu})
	if err != nil {
		return
	}
	a.tray = tray
	tray.OnClick(a.show)
	a.refreshTray()
}
func (a *workspace) refreshTray() {
	if a.tray == nil {
		return
	}
	active, connected := a.activeCount()
	names := []string{}
	for _, p := range a.profiles {
		if s := a.sessions[p.ID]; s != nil && s.id != "" {
			names = append(names, p.Name+" · "+explain(s.state))
		}
	}
	status := strings.Join(names, "\n")
	if status == "" {
		status = "无活跃连接"
	}
	if a.trayStatus == status {
		return
	}
	a.trayStatus = status
	a.tray.SetToolTip(status)
	col := 0
	if active > 0 {
		col = 2
		if connected == active {
			col = 1
		} else if connected > 0 {
			col = 3
		}
	}
	row := min(7, max(0, connected-1))
	if icon := trayIconBytes(col, row); len(icon) > 0 {
		a.tray.SetIcon(icon, false)
	}
}

func (a *workspace) hide() {
	a.closePopup()
	w := a.window
	if w == nil {
		return
	}
	w.Hide()
	if !a.prefs.LightweightMode {
		return
	}
	a.releaseEpoch++
	epoch := a.releaseEpoch
	if a.releaseTimer != nil {
		a.releaseTimer.Stop()
	}
	delay := a.prefs.LightweightDelaySeconds
	if delay <= 0 || delay > 3600 {
		delay = 30
	}
	a.releaseTimer = time.AfterFunc(time.Duration(delay)*time.Second, func() {
		mygo.RunOnMain(func() {
			if a.releaseEpoch != epoch || a.window != w || w.IsVisible() {
				return
			}
			a.window = nil
			a.releaseTimer = nil
			w.Destroy()
			go debug.FreeOSMemory()
		})
	})
}
