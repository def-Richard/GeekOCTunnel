package main

import (
	"encoding/json"
	"github.com/egoist/mygo/ui"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Opt-in integration test. The caller provisions an isolated loopback VPN profile
// and places this test executable in the application's normal installation layout.
func TestLoopbackTunnel(t *testing.T) {
	id := os.Getenv("GEEKOC_TEST_PROFILE")
	if id == "" {
		t.Skip("requires isolated VPN fixture")
	}
	if !strings.HasPrefix(id, "verification-") {
		t.Fatal("invalid fixture profile")
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	dir, path := nativePaths(filepath.Dir(exe))
	b, err := loadSessions(path)
	if err != nil {
		t.Fatal(err)
	}
	d := &Desktop{nativeDir: dir, sessionBridge: b}
	a := newWorkspace(d)
	a.reload()
	a.selected = id
	p := a.current()
	if p == nil || (!strings.HasPrefix(p.Server, "localhost:") && !strings.HasPrefix(p.Server, "127.0.0.1:")) {
		t.Fatal("missing loopback profile")
	}
	a.prefs.IgnoreCertificateErrors = true
	a.prefs.AutoReconnect = false
	a.prefs.DebugMode = os.Getenv("GEEKOC_TEST_DEBUG") == "1"
	var cred struct{ Username, Password string }
	data, err := os.ReadFile(os.Getenv("GEEKOC_TEST_CREDENTIAL_FILE"))
	if err != nil || json.Unmarshal(data, &cred) != nil || cred.Username == "" || cred.Password == "" {
		t.Fatal("missing fixture credentials")
	}
	events := make(chan envelope, 16)
	go func() {
		buf := make([]byte, 128*1024)
		for {
			n := b.next(buf, uintptr(len(buf)))
			if n <= 0 {
				return
			}
			var e envelope
			if json.Unmarshal(buf[:n], &e) == nil {
				events <- e
			}
		}
	}()
	v := ui.NewTester(a.view, 1080, 760)
	if err = v.RightClick(p.Name); err != nil {
		t.Fatal(err)
	}
	if err = v.ChooseMenuItem("换账号连接"); err != nil {
		t.Fatal(err)
	}
	if err = ui.NewTester(a.popupView, 500, 500).Click("开始换账号连接"); err != nil {
		t.Fatal(err)
	}
	s := a.session(id)
	defer a.stop(s)
	deadline := time.After(60 * time.Second)
	connected := false
	diagnostic := false
	for {
		select {
		case <-deadline:
			t.Fatal("session timed out", s.state)
		case m := <-events:
			a.receive(m)
			switch m.Event.Event {
			case "diagnostic":
				diagnostic = true
			case "authentication":
				if m.Event.Rejected {
					t.Fatal("fixture rejected")
				}
				for i := range s.challenge.Fields {
					f := &s.challenge.Fields[i]
					switch {
					case f.Type == "select":
						labels := f.choiceLabels()
						f.Input = labels[len(labels)-1]
					case f.Secret:
						f.Input = cred.Password
					default:
						f.Input = cred.Username
					}
				}
				a.reply(s, true)
			case "state":
				if s.state == "connected" {
					connected = true
					if s.net.Username != cred.Username || s.net.Address == "" {
						t.Fatal("missing connection information")
					}
					client := http.Client{Timeout: 5 * time.Second}
					res, err := client.Get("http://192.0.2.1:8080/")
					if err != nil {
						t.Fatal("tunnel probe failed")
					}
					body, err := io.ReadAll(io.LimitReader(res.Body, 100))
					res.Body.Close()
					if err != nil || string(body) != "GeekOCTunnel isolated Windows lab\n" {
						t.Fatal("unexpected tunnel response")
					}
					a.stop(s)
				}
			case "ended":
				if diagnostic != a.prefs.DebugMode {
					t.Fatal("debug switch mismatch")
				}
				for _, text := range s.logs {
					for _, secret := range []string{cred.Username, cred.Password, p.Server, s.net.Address, s.net.Gateway} {
						if len(secret) > 3 && strings.Contains(text, secret) {
							t.Fatal("private fixture data found in connection logs")
						}
					}
				}
				if !connected || !m.Event.CleanupConfirmed {
					t.Fatal("session ended", s.problem)
				}
				return
			}
		}
	}
}
