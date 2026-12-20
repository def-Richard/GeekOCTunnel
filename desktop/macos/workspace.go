package main

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo"
)

type profile struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Server   string `json:"server"`
	UDP      bool   `json:"enableUdp"`
	Adapter  string `json:"adapterName,omitempty"`
	Category string `json:"networkCategory,omitempty"`
	Ignore   bool   `json:"ignoreCertificateErrors"`
}
type document struct {
	Schema   int       `json:"schemaVersion"`
	Profiles []profile `json:"profiles"`
}
type adapterState struct {
	Profiles map[string]string `json:"profiles"`
}

const maxCleanupAdapterNames = 128

type preferences struct {
	DebugMode               bool
	AutoReconnect           bool
	IgnoreCertificateErrors bool
	LightweightMode         bool
	LightweightDelaySeconds int
	MinimizeToTray          bool
	CloseBehavior           string
}
type network struct {
	Address, Gateway, Transport, AdapterName, Username, AuthGroup, CertificateVerification string
	NetworkCategory                                                                        string
	MTU                                                                                    int
	DNS                                                                                    []string
	Routes                                                                                 []struct{ Destination, Source string }
	Excludes                                                                               []struct{ Destination, Source string }
}
type field struct {
	Name, Label, Type string
	Secret            bool
	Choices           []struct{ Label, Value string }
	Input             string
}

// MyGo selects strings. Disambiguate repeated display names while retaining the gateway values.
func (f *field) choiceLabels() []string {
	labels := make([]string, len(f.Choices))
	seen := make(map[string]bool)
	duplicate := false
	for i, choice := range f.Choices {
		label := choice.Label
		if label == "" {
			label = choice.Value
		}
		duplicate = duplicate || seen[label]
		seen[label] = true
		labels[i] = label
	}
	if duplicate {
		for i, label := range labels {
			labels[i] = fmt.Sprintf("%d. %s", i+1, label)
		}
	}
	return labels
}

type event struct {
	OfferedV6                                                                                  bool
	SkippedRoutes, SkippedExcludes, SkippedDns, PlatformError                                  int
	Event, State, SessionID, Code, Error, ChallengeID, Fingerprint, Reason, Message, Transport string
	Fields                                                                                     []field
	Details                                                                                    network
	CleanupConfirmed, Rejected, Saved                                                          bool
	Received, Sent                                                                             uint64
	RetryInSeconds                                                                             int
}
type envelope struct {
	ProfileID string
	Event     event
}
type sessionView struct {
	id, state, problem string
	net                network
	challenge          *event
	remember, stopping bool
	received, sent     uint64
	started            time.Time
	elapsed            time.Duration
	logs               []string
}
type workspace struct {
	backend                          *Desktop
	window                           *mygo.Window
	popup                            *mygo.Window
	profiles                         []profile
	selected, revision, page, notice string
	popupPage                        string
	form                             profile
	editing                          bool
	sessions                         map[string]*sessionView
	prefs, draft                     preferences
	configFile                       string
	adapterStateFile                 string
	adapterNames                     map[string]string
	tray                             *mygo.Tray
	trayStatus                       string
	quitRequested                    bool
	quitBypass                       bool
	quitTimer                        *time.Timer
	releaseEpoch                     uint64
	releaseTimer                     *time.Timer
	section                          string
	stats                            *time.Timer
	loading                          bool
}

func newWorkspace(d *Desktop) *workspace {
	a := &workspace{backend: d, sessions: map[string]*sessionView{}, adapterNames: map[string]string{}, prefs: preferences{AutoReconnect: true, MinimizeToTray: true, LightweightMode: true, LightweightDelaySeconds: 30, CloseBehavior: "ask"}}
	if dir, err := os.UserConfigDir(); err == nil {
		configDir := filepath.Join(dir, "GeekOCTunnel")
		a.configFile = filepath.Join(configDir, "native-settings.json")
		a.adapterStateFile = filepath.Join(configDir, "adapter-state.json")
		data, err := os.ReadFile(a.configFile)
		if os.IsNotExist(err) && runtime.GOOS != "darwin" {
			data, err = os.ReadFile(filepath.Join(dir, "io.github.def-richard.geekoctunnel.desktop-preview", "window-preferences.json"))
		}
		if err == nil {
			p := a.prefs
			if json.Unmarshal(data, &p) == nil {
				a.prefs = p
			}
		}
		if data, err := os.ReadFile(a.adapterStateFile); err == nil {
			var state adapterState
			if json.Unmarshal(data, &state) == nil && state.Profiles != nil {
				a.adapterNames = state.Profiles
			}
		}
	}
	return a
}
func uuid() string {
	var b [16]byte
	rand.Read(b[:])
	b[6] = b[6]&15 | 64
	b[8] = b[8]&63 | 128
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[:4], b[4:6], b[6:8], b[8:10], b[10:])
}
func (a *workspace) current() *profile {
	for i := range a.profiles {
		if a.profiles[i].ID == a.selected {
			return &a.profiles[i]
		}
	}
	return nil
}
func (a *workspace) session(id string) *sessionView {
	if a.sessions[id] == nil {
		a.sessions[id] = &sessionView{state: "idle", net: network{AdapterName: a.adapterNames[id]}}
	}
	return a.sessions[id]
}
func (a *workspace) saveAdapterName(profileID, name string) {
	if profileID == "" || name == "" || a.adapterStateFile == "" {
		return
	}
	a.adapterNames[profileID] = name
	data, err := json.Marshal(adapterState{Profiles: a.adapterNames})
	if err != nil {
		return
	}
	if err = os.MkdirAll(filepath.Dir(a.adapterStateFile), 0700); err != nil {
		return
	}
	tmp, err := os.CreateTemp(filepath.Dir(a.adapterStateFile), ".adapter-state-*")
	if err != nil {
		return
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err = tmp.Write(data); err == nil {
		err = tmp.Chmod(0600)
	}
	if closeErr := tmp.Close(); err == nil {
		err = closeErr
	}
	if err == nil {
		// The rename keeps the last complete state file if the process stops mid-write.
		_ = os.Rename(tmpName, a.adapterStateFile)
	}
}
func (a *workspace) applyDocument(document document, revision string) {
	a.profiles = document.Profiles
	a.revision = revision
	if a.current() == nil {
		a.selected = ""
		if len(a.profiles) > 0 {
			a.selected = a.profiles[0].ID
		}
	}
}
func (a *workspace) profileRequest(op string, doc any, revision string) (document, string, error) {
	req := map[string]any{"schemaVersion": 1, "requestId": uuid(), "operation": op}
	if doc != nil {
		req["document"] = doc
		req["revision"] = revision
	}
	data, err := json.Marshal(req)
	if err != nil {
		return document{}, "", err
	}
	raw, err := a.backend.Profiles(string(data))
	if err != nil {
		return document{}, "", err
	}
	var r struct {
		OK              bool
		Document        document
		Revision, Error string
	}
	if err = json.Unmarshal([]byte(raw), &r); err != nil {
		return document{}, "", err
	}
	if !r.OK {
		return document{}, "", errors.New(r.Error)
	}
	return r.Document, r.Revision, nil
}
func (a *workspace) request(op string, doc any) error {
	document, revision, err := a.profileRequest(op, doc, a.revision)
	if err != nil {
		return err
	}
	a.applyDocument(document, revision)
	return nil
}
func (a *workspace) report(err error) bool {
	if err != nil {
		a.notice = explain(err.Error())
		return false
	}
	a.notice = ""
	return true
}
func (a *workspace) reload() { a.report(a.request("snapshot", nil)) }
func (a *workspace) reloadAsync() {
	if a.loading {
		return
	}
	a.loading = true
	go func(revision string) {
		document, nextRevision, err := a.profileRequest("snapshot", nil, revision)
		mygo.RunOnMain(func() {
			apply := func() {
				a.loading = false
				if err != nil {
					a.report(err)
					return
				}
				a.applyDocument(document, nextRevision)
				a.notice = ""
			}
			if a.window != nil {
				a.window.Update(apply)
			} else {
				apply()
			}
		})
	}(a.revision)
}
func (a *workspace) saveProfile() {
	next := append([]profile{}, a.profiles...)
	if a.editing {
		for i, p := range next {
			if p.ID == a.form.ID {
				next[i] = a.form
			}
		}
	} else {
		next = append(next, a.form)
	}
	if a.report(a.request("replace", document{1, next})) {
		a.selected = a.form.ID
		if a.popupPage != "" {
			a.closePopup()
		} else {
			a.page = ""
		}
	}
}
func (a *workspace) remove() {
	next := slices.DeleteFunc(append([]profile{}, a.profiles...), func(p profile) bool { return p.ID == a.selected })
	if a.report(a.request("replace", document{1, next})) {
		if a.popupPage != "" {
			a.closePopup()
		} else {
			a.page = ""
		}
	}
}
func (a *workspace) importFile() {
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: a.window, Title: "导入服务器配置"})
	if !a.report(err) || len(paths) == 0 {
		return
	}
	f, err := os.Open(paths[0])
	if !a.report(err) {
		return
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, 256*1024+1))
	if !a.report(err) {
		return
	}
	if len(data) > 256*1024 {
		a.report(errors.New("config_too_large"))
		return
	}
	if !json.Valid(data) {
		a.report(errors.New("invalid_json"))
		return
	}
	if a.report(a.request("replace", json.RawMessage(data))) {
		a.page = ""
	}
}
func (a *workspace) saveSettings() {
	data, err := json.Marshal(a.draft)
	if err == nil {
		err = os.MkdirAll(filepath.Dir(a.configFile), 0700)
	}
	if err == nil {
		var f *os.File
		f, err = os.CreateTemp(filepath.Dir(a.configFile), ".settings-*")
		if err == nil {
			defer os.Remove(f.Name())
			_, err = f.Write(data)
			closeErr := f.Close()
			if err == nil {
				err = closeErr
			}
			if err == nil {
				err = os.Rename(f.Name(), a.configFile)
			}
		}
	}
	if a.report(err) {
		a.prefs = a.draft
		a.page = ""
	}
}
func (a *workspace) connect(prompt bool) {
	p := a.current()
	if p == nil {
		return
	}
	id := uuid()
	s := a.session(p.ID)
	if s.id != "" {
		return
	}
	adapterNames := make([]string, 0, len(a.adapterNames))
	for _, name := range a.adapterNames {
		adapterNames = append(adapterNames, name)
	}
	slices.Sort(adapterNames)
	if len(adapterNames) > maxCleanupAdapterNames {
		adapterNames = adapterNames[:maxCleanupAdapterNames]
	}
	if a.report(a.backend.Start(id, p.ID, prompt, a.prefs.AutoReconnect, a.prefs.IgnoreCertificateErrors, a.prefs.DebugMode, adapterNames)) {
		*s = sessionView{id: id, state: "preparing", logs: s.logs}
	}
}
func (a *workspace) send(s *sessionView, action string, body map[string]any) bool {
	if body == nil {
		body = map[string]any{}
	}
	body["sessionId"] = s.id
	body["action"] = action
	data, err := json.Marshal(body)
	if err == nil {
		err = a.backend.Send(string(data))
	}
	return a.report(err)
}
func (a *workspace) stop(s *sessionView) {
	if s.id != "" && !s.stopping && a.send(s, "stop", nil) {
		s.stopping = true
		s.state = "disconnecting"
		s.challenge = nil
	}
}
func (a *workspace) requestQuit() {
	if a.backend.stopAll() {
		a.quitRequested = true
		if a.quitTimer != nil {
			a.quitTimer.Stop()
		}
		a.quitTimer = time.AfterFunc(25*time.Second, func() { mygo.RunOnMain(a.forceQuit) })
		return
	}
	a.forceQuit()
}
func (a *workspace) forceQuit() {
	a.quitRequested = false
	a.quitBypass = true
	if a.quitTimer != nil {
		a.quitTimer.Stop()
		a.quitTimer = nil
	}
	if a.tray != nil {
		a.tray.Destroy()
		a.tray = nil
	}
	a.closePopup()
	mygo.App.Quit()
}
func (a *workspace) armStats() {
	if a.window == nil || a.stats != nil || (a.window.IsMinimized() || !a.window.IsVisible()) {
		return
	}
	s := a.session(a.selected)
	if s.state != "connected" {
		return
	}
	a.stats = time.AfterFunc(2*time.Second, func() {
		mygo.RunOnMain(func() {
			a.stats = nil
			if a.window == nil {
				return
			}
			if s == a.session(a.selected) && s.state == "connected" && a.window.IsVisible() && !a.window.IsMinimized() {
				a.send(s, "stats", nil)
			}
			a.armStats()
		})
	})
}
func (s *sessionView) log(text string) {
	if text == "" {
		return
	}
	if len(s.logs) >= 200 {
		s.logs = s.logs[1:]
	}
	s.logs = append(s.logs, time.Now().Format("15:04:05")+"   "+text)
}
func (a *workspace) receive(m envelope) {
	s := a.sessions[m.ProfileID]
	e := m.Event
	if s == nil || s.id == "" || s.id != e.SessionID {
		return
	}
	switch e.Event {
	case "state":
		if s.stopping && e.State != "idle" && e.State != "failed" && e.State != "disconnecting" {
			return
		}
		s.state = e.State
		if e.State == "connected" {
			s.started = time.Now()
			s.problem = ""
			s.challenge = nil
		}
		if e.State != "connected" && !s.started.IsZero() {
			s.elapsed = time.Since(s.started)
			s.started = time.Time{}
		}
		if e.State == "disconnecting" || e.State == "reconnecting" {
			s.challenge = nil
		}
		s.log(explain(e.State))
	case "permission":
		if !s.stopping {
			s.state = "permission"
		}
	case "network":
		s.net = e.Details
	case "adapter":
		transport := s.net.Transport
		s.net = e.Details
		if transport != "" {
			s.net.Transport = transport
		}
		a.saveAdapterName(m.ProfileID, s.net.AdapterName)
	case "transport":
		s.net.Transport = e.Transport
	case "statistics":
		s.received = e.Received
		s.sent = e.Sent
	case "authentication", "certificate":
		if !s.stopping {
			s.challenge = &e
			if a.popup == nil || a.popup.IsDestroyed() {
				a.show()
			} else {
				a.popup.Focus()
			}
			for i := range e.Fields {
				if len(e.Fields[i].Choices) > 0 {
					e.Fields[i].Input = e.Fields[i].choiceLabels()[0]
				}
			}
			// A modal's actions belong to its original server. Wait for it
			// to close before switching to another session's login prompt.
			if a.popupPage == "" && a.session(a.selected).challenge == nil {
				a.selected = m.ProfileID
			}
			s.log(explain(e.Event))
		}
	case "diagnostic":
		s.log(fmt.Sprintf("调试 · IPv4 分流校验：下发 IPv6 隧道地址=%t；已跳过 IPv6 路由 %d、排除路由 %d、DNS %d。", e.OfferedV6, e.SkippedRoutes, e.SkippedExcludes, e.SkippedDns))
	case "log":
		s.log(explain(e.Code))
	case "error":
		s.problem = explain(e.Code)
		if e.PlatformError > 0 {
			s.problem += fmt.Sprintf("（系统错误 %d）", e.PlatformError)
		}
		s.log(s.problem)
	case "credential":
		if e.Saved {
			s.log("登录信息已保存至系统凭据库")
		} else {
			s.log("系统凭据库保存失败")
		}
	case "ended":
		s.challenge = nil
		s.stopping = false
		s.id = ""
		s.state = "idle"
		if !e.CleanupConfirmed {
			s.state = "failed"
		}
		if e.Error != "" {
			s.problem = explain(e.Error)
		}
		s.log(explain(s.state))
	}
	if e.Event == "state" || e.Event == "ended" || e.Event == "error" {
		a.refreshTray()
	}
	if e.Event == "ended" && a.quitRequested {
		active, _ := a.activeCount()
		if active == 0 {
			a.forceQuit()
		}
	}
	a.armStats()
}
func (a *workspace) reply(s *sessionView, accept bool) {
	e := s.challenge
	if e == nil {
		return
	}
	body := map[string]any{"challengeId": e.ChallengeID}
	if e.Event == "certificate" {
		body["accept"] = accept
		body["fingerprint"] = e.Fingerprint
	} else {
		body["cancel"] = !accept
		values := map[string]string{}
		for _, f := range e.Fields {
			v := f.Input
			if f.Type == "select" {
				for i, label := range f.choiceLabels() {
					if label == v {
						v = f.Choices[i].Value
						break
					}
				}
			}
			if accept && v == "" {
				a.notice = "请填写全部登录字段"
				return
			}
			values[f.Name] = v
		}
		body["values"] = values
		body["remember"] = s.remember
	}
	if a.send(s, "reply", body) {
		s.challenge = nil
		a.selectPendingChallenge()
	}
}
func (a *workspace) selectPendingChallenge() {
	if a.popupPage != "" || a.session(a.selected).challenge != nil {
		return
	}
	for _, p := range a.profiles {
		if s := a.sessions[p.ID]; s != nil && s.challenge != nil {
			a.selected = p.ID
			return
		}
	}
}
func explain(code string) string {
	if s := messages[code]; s != "" {
		return s
	}
	return strings.ReplaceAll(code, "_", " ")
}
