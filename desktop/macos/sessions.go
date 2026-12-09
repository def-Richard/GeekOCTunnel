package main

import (
	"encoding/json"
	"errors"
	"github.com/ebitengine/purego"
	"github.com/egoist/mygo"
)

var vpnEvent = mygo.NewEvent[string]("vpn-event")

// The library is kept loaded for the lifetime of the MyGo application.
type sessionBridge struct {
	command func(bool, []byte, uintptr) string
	stopAll func() bool
	next    func([]byte, uintptr) int
}

func loadSessions(path string) (sessionBridge, error) {
	lib, err := purego.Dlopen(path, purego.RTLD_NOW|purego.RTLD_LOCAL)
	if err != nil {
		return sessionBridge{}, err
	}
	var b sessionBridge
	purego.RegisterLibFunc(&b.command, lib, "geekoc_session_command")
	purego.RegisterLibFunc(&b.stopAll, lib, "geekoc_session_close")
	purego.RegisterLibFunc(&b.next, lib, "geekoc_session_next")
	return b, nil
}
func (b *sessionBridge) forward(window *mygo.Window) {
	buf := make([]byte, 128*1024)
	for {
		n := b.next(buf, uintptr(len(buf)))
		if n == 0 {
			mygo.App.Quit()
			return
		}
		if n < 0 {
			return
		}
		vpnEvent.Emit(window, string(buf[:n]))
	}
}
func (d *Desktop) Start(id, profile string, prompt, reconnect, ignoreCert bool) error {
	data, err := json.Marshal(map[string]any{"schemaVersion": 1, "sessionId": id, "profileId": profile, "promptLogin": prompt, "autoReconnect": reconnect, "ignoreCertificateErrors": ignoreCert})
	if err != nil {
		return err
	}
	return d.submit(true, data)
}
func (d *Desktop) Send(raw string) error { return d.submit(false, []byte(raw)) }
func (d *Desktop) submit(start bool, data []byte) error {
	if len(data) == 0 {
		return errors.New("invalid_request")
	}
	if code := d.command(start, data, uintptr(len(data))); code != "" {
		return errors.New(code)
	}
	return nil
}
