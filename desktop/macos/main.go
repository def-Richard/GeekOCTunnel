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
	"time"

	"github.com/egoist/mygo"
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
	cmd.Stdin = bytes.NewBufferString(request)
	result, err := cmd.Output()
	if err != nil || !json.Valid(result) {
		return "", errors.New("native_bridge_failed")
	}
	return string(result), nil
}

func (d *Desktop) Export(ctx context.Context) error {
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
	path, err := mygo.Dialog.Save(mygo.SaveDialogOptions{Parent: mygo.CallerWindow(ctx), Title: "导出服务器配置", DefaultPath: "geekoctunnel-profiles.json"})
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
	dir := filepath.Dir(exe)
	mygo.SetFrontend(os.DirFS(filepath.Join(dir, "../Resources/web")))
	sessions, err := loadSessions(filepath.Join(dir, "../Frameworks/libgeekoctunnel_session.dylib"))
	if err != nil {
		log.Fatal(err)
	}
	d := &Desktop{nativeDir: dir, sessionBridge: sessions}
	mygo.Bind(d)
	mygo.App.OnBeforeQuit(func(e *mygo.QuitEvent) {
		if d.stopAll() {
			e.PreventDefault()
		}
	})
	mygo.App.WhenReady(func() {
		window := mygo.NewWindow(mygo.WindowOptions{Title: "GeekOCTunnel", URL: "/", Width: 1080, Height: 760, MinWidth: 760, MinHeight: 600})
		go d.forward(window)
		window.OnClose(func(e *mygo.CloseEvent) {
			if d.stopAll() {
				e.PreventDefault()
			}
		})
		window.OnClosed(mygo.App.Quit)
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
