package main

import (
	"encoding/json"
	"github.com/egoist/mygo/ui"
	"path/filepath"
	"testing"
)

func TestNativeConnectAndAuthentication(t *testing.T) {
	var command map[string]any
	d := &Desktop{sessionBridge: sessionBridge{command: func(start bool, b []byte, n uintptr) string {
		if err := json.Unmarshal(b, &command); err != nil {
			t.Fatal(err)
		}
		return ""
	}}}
	a := newWorkspace(d)
	a.profiles = []profile{{ID: "verification-native", Name: "Verification", Server: "localhost:443"}}
	a.selected = a.profiles[0].ID
	a.revision = "revision"
	view := ui.NewTester(a.view, 1080, 760)
	click := func(label string) {
		t.Helper()
		if err := view.Click(label); err != nil {
			t.Fatal(err)
		}
	}
	click("连接")
	s := a.session(a.selected)
	if s.id == "" || command["profileId"] != a.selected {
		t.Fatal("missing start")
	}
	recv := func(e event) { e.SessionID = s.id; a.receive(envelope{a.selected, e}) }
	recv(event{Event: "authentication", ChallengeID: "form-1", Fields: []field{{Name: "password", Label: "密码", Secret: true}}})
	s.challenge.Fields[0].Input = "fixture"
	group := field{Name: "group", Type: "select", Choices: []struct{ Label, Value string }{{"VPN", "first"}, {"VPN", "second"}}}
	group.Input = group.choiceLabels()[1]
	s.challenge.Fields = append(s.challenge.Fields, group)
	view.Frame()
	click("登录")
	if command["challengeId"] != "form-1" || command["values"].(map[string]any)["password"] != "fixture" || command["values"].(map[string]any)["group"] != "second" {
		t.Fatal("bad auth reply")
	}
	recv(event{Event: "certificate", ChallengeID: "cert-1", Fingerprint: "fixture fingerprint"})
	view.Frame()
	click("仅本次允许")
	if command["accept"] != true || command["fingerprint"] != "fixture fingerprint" {
		t.Fatal("bad certificate reply")
	}
	recv(event{Event: "state", State: "connected"})
	view.Frame()
	click("断开连接")
	if command["action"] != "stop" {
		t.Fatal("missing stop")
	}
	recv(event{Event: "ended", CleanupConfirmed: true})
	if s.id != "" || s.state != "idle" {
		t.Fatal("not idle")
	}
}
func TestNativeSettingsAndEditor(t *testing.T) {
	a := newWorkspace(&Desktop{})
	a.configFile = filepath.Join(t.TempDir(), "settings.json")
	a.revision = "test"
	v := ui.NewTester(a.view, 1080, 760)
	if err := v.Click("设置"); err != nil {
		t.Fatal(err)
	}
	if !v.HasText("连接设置") {
		t.Fatal(v.Texts())
	}
	a.draft.AutoReconnect = false
	if err := v.Click("保存设置"); err != nil {
		t.Fatal(err)
	}
	if a.page != "" || a.prefs.AutoReconnect {
		t.Fatal("save failed")
	}
	a.edit(true)
	v.Frame()
	if !v.HasText("服务器地址") {
		t.Fatal(v.Texts())
	}
}
