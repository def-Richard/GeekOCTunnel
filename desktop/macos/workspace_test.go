package main

import (
	"encoding/json"
	"github.com/egoist/mygo/ui"
	"os"
	"path/filepath"
	"strings"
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
	a.prefs.DebugMode = true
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
	if s.id == "" || command["profileId"] != a.selected || command["debugMode"] != true {
		t.Fatal("missing start")
	}
	recv := func(e event) { e.SessionID = s.id; a.receive(envelope{a.selected, e}) }
	recv(event{Event: "diagnostic", OfferedV6: true, SkippedRoutes: 2, SkippedDns: 1, Message: "sensitive.fixture", Details: network{Username: "sensitive.fixture"}})
	if len(s.logs) == 0 || strings.Contains(s.logs[len(s.logs)-1], "sensitive.fixture") || !strings.Contains(s.logs[len(s.logs)-1], "路由 2") {
		t.Fatal("unsafe or incomplete diagnostic")
	}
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
func TestFailedConnectionCanBeRetried(t *testing.T) {
	var command map[string]any
	d := &Desktop{sessionBridge: sessionBridge{command: func(start bool, b []byte, n uintptr) string {
		if !start {
			t.Fatal("retry must start a new session")
		}
		if err := json.Unmarshal(b, &command); err != nil {
			t.Fatal(err)
		}
		return ""
	}}}
	a := newWorkspace(d)
	a.profiles = []profile{{ID: "verification-retry", Name: "Verification", Server: "localhost:443"}}
	a.selected = a.profiles[0].ID
	a.revision = "revision"
	s := a.session(a.selected)
	s.state = "failed"
	s.problem = "network_cleanup_unconfirmed"
	view := ui.NewTester(a.view, 1080, 760)
	if err := view.Click("重试连接"); err != nil {
		t.Fatal(err)
	}
	if s.id == "" || s.state != "preparing" || command["profileId"] != a.selected {
		t.Fatal("failed connection did not restart")
	}
}
func TestMultipleProfilesCanConnectIndependently(t *testing.T) {
	var starts []string
	d := &Desktop{sessionBridge: sessionBridge{command: func(start bool, b []byte, n uintptr) string {
		if !start {
			t.Fatal("expected only start commands")
		}
		var request struct {
			ProfileID string `json:"profileId"`
		}
		if err := json.Unmarshal(b, &request); err != nil {
			t.Fatal(err)
		}
		starts = append(starts, request.ProfileID)
		return ""
	}}}
	a := newWorkspace(d)
	a.profiles = []profile{
		{ID: "verification-one", Name: "One", Server: "one.example.test"},
		{ID: "verification-two", Name: "Two", Server: "two.example.test"},
	}
	a.revision = "revision"
	a.selected = a.profiles[0].ID
	a.connect(false)
	first := a.session(a.selected)
	a.selected = a.profiles[1].ID
	a.connect(false)
	second := a.session(a.selected)
	if len(starts) != 2 || starts[0] != a.profiles[0].ID || starts[1] != a.profiles[1].ID {
		t.Fatalf("unexpected start commands: %#v", starts)
	}
	if first.id == "" || second.id == "" || first.id == second.id {
		t.Fatal("profiles did not receive independent sessions")
	}
	a.receive(envelope{ProfileID: a.profiles[0].ID, Event: event{Event: "state", State: "connected", SessionID: first.id}})
	a.receive(envelope{ProfileID: a.profiles[1].ID, Event: event{Event: "state", State: "connected", SessionID: second.id}})
	active, connected := a.activeCount()
	if active != 2 || connected != 2 {
		t.Fatalf("unexpected active counts: %d active, %d connected", active, connected)
	}
}
func TestAdapterNameIsPersistedPerProfile(t *testing.T) {
	a := newWorkspace(&Desktop{})
	a.adapterStateFile = filepath.Join(t.TempDir(), "adapter-state.json")
	a.profiles = []profile{{ID: "verification-adapter", Name: "Verification", Server: "vpn.example.test"}}
	a.selected = a.profiles[0].ID
	s := a.session(a.selected)
	s.id = "session"
	a.receive(envelope{ProfileID: a.selected, Event: event{
		Event:     "adapter",
		SessionID: s.id,
		Details:   network{AdapterName: "GeekOC-Verification"},
	}})
	raw, err := os.ReadFile(a.adapterStateFile)
	if err != nil {
		t.Fatal(err)
	}
	var state adapterState
	if err := json.Unmarshal(raw, &state); err != nil || state.Profiles[a.selected] != "GeekOC-Verification" {
		t.Fatalf("adapter state was not persisted: %s", raw)
	}
	if a.session(a.selected).net.AdapterName != "GeekOC-Verification" {
		t.Fatal("adapter name was not retained in session state")
	}
}
func TestStartCarriesSavedAdapterNames(t *testing.T) {
	var request map[string]any
	d := &Desktop{sessionBridge: sessionBridge{command: func(start bool, b []byte, n uintptr) string {
		if !start {
			t.Fatal("expected a start command")
		}
		if err := json.Unmarshal(b, &request); err != nil {
			t.Fatal(err)
		}
		return ""
	}}}
	a := newWorkspace(d)
	a.profiles = []profile{{ID: "verification-alias", Name: "Verification", Server: "vpn.example.test"}}
	a.selected = a.profiles[0].ID
	a.revision = "revision"
	a.adapterNames = map[string]string{"old-profile": "LegacyVPN"}
	a.connect(false)
	aliases, ok := request["cleanupAdapterNames"].([]any)
	if !ok || len(aliases) != 1 || aliases[0] != "LegacyVPN" {
		t.Fatalf("saved adapter aliases were not sent: %#v", request["cleanupAdapterNames"])
	}
}
func TestTrayIconsAreCached(t *testing.T) {
	if len(trayIconBytes(0, 0)) == 0 || len(trayIconBytes(3, 7)) == 0 {
		t.Fatal("tray icon cache did not load")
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
	a.page = "edit"
	v.Frame()
	if !v.HasText("服务器地址") {
		t.Fatal(v.Texts())
	}
}
func TestDetailNavigation(t *testing.T) {
	a := newWorkspace(&Desktop{})
	a.profiles = []profile{{ID: "demo", Name: "测试服务器", Server: "vpn.example.test"}}
	a.selected = "demo"
	a.revision = "1"
	v := ui.NewTester(a.view, 760, 600)
	if !v.HasText(versionLabel) {
		t.Fatal("home version missing")
	}
	for _, tab := range []string{"连接日志", "连接信息"} {
		if err := v.Click(tab); err != nil {
			t.Fatal(err)
		}
		if a.section != tab {
			t.Fatalf("section %s", a.section)
		}
	}
	if err := v.Click("设置"); err != nil {
		t.Fatal(err)
	}
	if err := v.Click("取消"); err != nil {
		t.Fatal(err)
	}
	if a.page != "" {
		t.Fatal("settings did not return to connection")
	}
}
func TestConnectionInfoShowsTwoColumnsAndExcludes(t *testing.T) {
	a := newWorkspace(&Desktop{})
	a.profiles = []profile{{ID: "demo", Name: "测试服务器", Server: "vpn.example.test"}}
	a.selected = "demo"
	a.revision = "1"
	s := a.session("demo")
	s.id = "session"
	s.state = "connected"
	s.net = network{Address: "192.0.2.10", Gateway: "192.0.2.1", Username: "tester", AuthGroup: "engineering", DNS: []string{"192.0.2.53"}, Routes: []struct{ Destination, Source string }{{"10.0.0.0/8", "server"}}, Excludes: []struct{ Destination, Source string }{{"10.20.0.0/16", "exclude"}}}
	v := ui.NewTester(a.view, 1000, 700)
	if !v.HasText("隧道") || !v.HasText("路由与 DNS") || !v.HasText("认证 Group") || !v.HasText("engineering") || !v.HasText("绕行路由") || !v.HasText("10.20.0.0/16") {
		t.Fatal(v.Texts())
	}
}

func TestConnectionInfoShowsServerAddressBeforeConnect(t *testing.T) {
	a := newWorkspace(&Desktop{})
	a.profiles = []profile{{ID: "demo", Name: "测试服务器", Server: "vpn.example.test"}}
	a.selected = "demo"
	a.revision = "1"
	v := ui.NewTester(a.view, 1000, 700)
	if !v.HasText("服务器地址") || !v.HasText("vpn.example.test") {
		t.Fatal(v.Texts())
	}
}

func TestRightClickServerOpensContextMenu(t *testing.T) {
	a := newWorkspace(&Desktop{})
	a.profiles = []profile{{ID: "demo", Name: "测试服务器", Server: "vpn.example.test"}}
	a.selected = "demo"
	a.revision = "1"
	v := ui.NewTester(a.view, 1000, 700)
	if err := v.RightClick("测试服务器"); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(v.Menu(), "|"); got != "编辑服务器|换账号连接|-|删除服务器" {
		t.Fatal(v.Texts())
	}
	v.CloseMenu()
}

func TestPopupKeepsTargetDuringAnotherLogin(t *testing.T) {
	for _, action := range []string{"编辑服务器", "删除服务器", "换账号连接"} {
		t.Run(action, func(t *testing.T) {
			a := newWorkspace(&Desktop{})
			a.profiles = []profile{{ID: "verification-one", Name: "One"}, {ID: "verification-two", Name: "Two"}}
			a.selected = a.profiles[0].ID
			a.revision = "1"
			v := ui.NewTester(a.view, 1000, 700)
			if err := v.RightClick("Two"); err != nil {
				t.Fatal(err)
			}
			if err := v.ChooseMenuItem(action); err != nil {
				t.Fatal(err)
			}
			s := a.session("verification-one")
			s.id = "other"
			a.receive(envelope{"verification-one", event{SessionID: s.id, Event: "authentication"}})
			if a.selected != "verification-two" || a.popupPage == "" {
				t.Fatal("another connection changed the popup target")
			}
			popup := ui.NewTester(a.popupView, 500, 500)
			if err := popup.Click("取消"); err != nil {
				t.Fatal(err)
			}
			if a.selected != "verification-one" || a.popupPage != "" || s.challenge == nil {
				t.Fatal("pending login was not restored")
			}
		})
	}
}

func TestAccountPopupStartsPromptedSession(t *testing.T) {
	var request struct {
		ProfileID   string
		PromptLogin bool
	}
	a := newWorkspace(&Desktop{sessionBridge: sessionBridge{command: func(start bool, data []byte, n uintptr) string {
		if !start || json.Unmarshal(data, &request) != nil {
			t.Fatal("invalid session command")
		}
		return ""
	}}})
	a.profiles = []profile{{ID: "verification-login", Name: "Demo"}}
	a.selected = a.profiles[0].ID
	a.openAccount(a.selected)
	popup := ui.NewTester(a.popupView, 500, 500)
	if err := popup.Click("开始换账号连接"); err != nil {
		t.Fatal(err)
	}
	if !request.PromptLogin || request.ProfileID != a.selected {
		t.Fatal("missing account prompt")
	}
	s := a.session(a.selected)
	a.receive(envelope{a.selected, event{SessionID: s.id, Event: "authentication", Fields: []field{{Name: "password", Secret: true}}}})
	popup.Frame()
	if err := popup.Click("登录"); err != nil {
		t.Fatal(err)
	}
	if !popup.HasText("请填写全部登录字段") {
		t.Fatal("missing validation message inside modal")
	}
}

func TestQuitRequestWithoutSessions(t *testing.T) {
	a := newWorkspace(&Desktop{sessionBridge: sessionBridge{stopAll: func() bool { return false }}})
	a.requestQuit()
}
