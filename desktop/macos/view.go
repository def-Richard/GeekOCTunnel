package main

import (
	_ "embed"
	"fmt"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"runtime"
	"strings"
	"time"
)

//go:embed VERSION
var versionFile string

var versionLabel = "v" + strings.TrimSpace(versionFile)

//go:embed app-icon.png
var appIcon []byte
var brandImage, _ = ui.DecodeImage(appIcon)
var surface = ui.Hex("#ffffff")
var paper = ui.Hex("#f6f8fc")
var sidebar = ui.Hex("#eef2f8")
var tint = ui.Hex("#e8efff")
var successTint = ui.Hex("#e9f8ef")
var warningTint = ui.Hex("#fff5df")
var dangerTint = ui.Hex("#fff0f0")
var palette = func() *ui.Theme {
	t := *ui.LightTheme()
	t.Background = paper
	t.Text = ui.Hex("#18233b")
	t.TextMuted = ui.Hex("#59677f")
	t.Accent = ui.Hex("#2856d9")
	t.Border = ui.Hex("#dce3ef")
	return &t
}()

func muted(c *ui.Context, s string) { ui.Text(c, s).FontSize(13).TextColor(palette.TextMuted) }
func card(c *ui.Context, children func()) {
	ui.Column(c).FillWidth().Background(surface).Border(1, palette.Border).Radius(12).Padding(14, 18).Gap(8).Children(children)
}
func heading(c *ui.Context, s string) { ui.Text(c, s).FontSize(18).Bold() }
func stateTone(state string) (ui.Color, ui.Color) {
	switch state {
	case "connected":
		return ui.Hex("#16834d"), successTint
	case "failed":
		return palette.Danger, dangerTint
	case "disconnecting", "reconnecting", "preparing", "connecting", "authenticating", "permission":
		return ui.Hex("#ad6b00"), warningTint
	default:
		return palette.TextMuted, sidebar
	}
}
func stateBadge(c *ui.Context, state string) {
	foreground, background := stateTone(state)
	ui.Row(c).Gap(5).AlignItems(ui.Center).Background(background).Radius(99).Padding(4, 9).Children(func() {
		ui.Row(c).Size(8, 8).Background(foreground).Radius(4)
		ui.Text(c, explain(state)).FontSize(12).Bold().TextColor(foreground)
	})
}
func (a *workspace) edit(add bool) {
	a.notice = ""
	a.editing = !add
	if add {
		a.form = profile{ID: uuid()}
	} else if p := a.current(); p != nil {
		a.form = *p
	}
}
func (a *workspace) openEditor(add bool, profileID string) {
	if profileID != "" {
		a.selected = profileID
	}
	a.edit(add)
	a.openPopup("edit")
}
func (a *workspace) openAccount(profileID string) {
	if profileID == "" {
		return
	}
	a.selected = profileID
	if a.session(profileID).id != "" {
		return
	}
	a.notice = ""
	a.openPopup("account")
}
func (a *workspace) openDelete(profileID string) {
	if profileID == "" {
		return
	}
	a.selected = profileID
	if a.session(profileID).id != "" {
		return
	}
	a.notice = ""
	a.openPopup("delete")
}
func (a *workspace) openPopup(page string) {
	a.popupPage = page
	if a.window == nil {
		a.page = page
		return
	}
	if a.popup != nil && !a.popup.IsDestroyed() {
		a.popup.Update(func() {})
		a.popup.Focus()
		return
	}
	title := "GeekOCTunnel"
	switch page {
	case "edit":
		if a.editing {
			title = "编辑服务器"
		} else {
			title = "添加服务器"
		}
	case "account":
		title = "换账号连接"
	case "delete":
		title = "删除服务器"
	}
	popup := mygo.NewWindow(mygo.WindowOptions{
		Title: title, Parent: a.window, Modal: true,
		Width: 500, Height: 500, MinWidth: 420, MinHeight: 300,
		Content: ui.View(a.popupView),
	})
	a.popup = popup
	popup.OnClose(func(*mygo.CloseEvent) {
		if a.popup == popup {
			a.popupClosed()
		}
	})
}
func (a *workspace) popupClosed() {
	a.popup = nil
	a.popupPage = ""
	a.page = ""
	a.notice = ""
	a.selectPendingChallenge()
	if a.window != nil {
		a.window.Invalidate()
	}
}
func (a *workspace) closePopup() {
	if a.popupPage == "" {
		return
	}
	popup := a.popup
	a.popupClosed()
	if popup != nil && !popup.IsDestroyed() {
		popup.Close()
	}
}
func (a *workspace) popupView(c *ui.Context) {
	c.SetTheme(palette)
	s := a.session(a.selected)
	ui.Scroll(c).Fill().Background(paper).Children(func() {
		ui.Column(c).FillWidth().Padding(18, 20).Gap(10).Children(func() {
			if a.notice != "" {
				ui.Text(c, a.notice).TextColor(palette.Danger)
			}
			if a.popupPage == "account" && s.challenge != nil {
				a.challengeForm(c, s)
				return
			}
			switch a.popupPage {
			case "edit", "delete":
				a.formView(c, a.popupPage)
			case "account":
				a.accountPopup(c, s)
			}
		})
	})
}
func (a *workspace) accountPopup(c *ui.Context, s *sessionView) {
	card(c.Key("account-popup"), func() {
		heading(c, "换账号连接")
		if p := a.current(); p != nil {
			muted(c, p.Name+"  ·  "+p.Server)
		}
		if s.id != "" {
			stateBadge(c, s.state)
			if s.problem != "" {
				ui.Text(c, s.problem).TextColor(palette.Danger)
			}
			if s.state == "connected" {
				muted(c, "新账号已完成连接")
				if ui.PrimaryButton(c, "完成").Clicked() {
					a.closePopup()
				}
			} else {
				muted(c, "正在建立连接，随后会显示认证窗口。")
				if ui.Button(c, "取消连接").Clicked() {
					a.stop(s)
					a.closePopup()
				}
			}
		} else {
			if s.problem != "" {
				ui.Text(c, s.problem).TextColor(palette.Danger)
			}
			label := "开始换账号连接"
			if s.state == "failed" {
				label = "重试换账号连接"
			}
			if ui.PrimaryButton(c, label).Clicked() {
				a.connect(true)
			}
			if ui.Button(c, "取消").Clicked() {
				a.closePopup()
			}
		}
	})
}
func (a *workspace) activeCount() (active, connected int) {
	for _, s := range a.sessions {
		if s.id != "" {
			active++
		}
		if s.state == "connected" {
			connected++
		}
	}
	return
}
func (a *workspace) view(c *ui.Context) {
	c.SetTheme(palette)
	active, connected := a.activeCount()
	s := a.session(a.selected)
	p := a.current()
	ui.Row(c).Fill().AlignItems(ui.Stretch).Children(func() {
		ui.Column(c).Width(220).Shrink(0).Padding(16).Gap(10).Background(sidebar).Children(func() {
			ui.Row(c).Gap(9).AlignItems(ui.Center).Children(func() {
				ui.Image(c, brandImage).Size(30, 30)
				ui.Column(c).Gap(1).Children(func() {
					ui.Text(c, "GeekOCTunnel").Bold().FontSize(17)
					ui.Text(c, versionLabel).FontSize(12).TextColor(palette.TextMuted)
				})
			})
			ui.Divider(c)
			ui.Row(c).AlignItems(ui.Center).Children(func() {
				ui.Textf(c, "服务器  %d", len(a.profiles)).Grow(1).TextColor(palette.TextMuted)
				if ui.Button(c, "添加").Label("添加服务器").Disabled(a.revision == "").Clicked() {
					a.openEditor(true, "")
				}
			})
			ui.Scroll(c).Grow(1).Children(func() {
				ui.Column(c).FillWidth().Gap(5).Children(func() {
					if len(a.profiles) == 0 {
						muted(c, "还没有服务器")
					}
					for _, item := range a.profiles {
						label := item.Name
						if session := a.sessions[item.ID]; session != nil && session.id != "" {
							label += "  · " + explain(session.state)
						}
						el := ui.Button(c.Key(item.ID), item.Name).FillWidth().Label(label).Padding(8, 10).Radius(8)
						if item.ID == a.selected {
							el.Background(tint).TextColor(palette.Accent)
						}
						profileID := item.ID
						el = el.ContextMenu(func(m *ui.Menu) {
							canModify := a.session(profileID).id != ""
							if m.Item("编辑服务器").Disabled(canModify).Chosen() {
								a.openEditor(false, profileID)
							}
							if m.Item("换账号连接").Disabled(canModify).Chosen() {
								a.openAccount(profileID)
							}
							m.Separator()
							if m.Item("删除服务器").Disabled(canModify).Chosen() {
								a.openDelete(profileID)
							}
						})
						if el.Clicked() {
							a.selected = item.ID
							a.page = ""
							a.notice = ""
							a.armStats()
						}
					}
				})
			})
			ui.Divider(c)
			if ui.Button(c, "设置").FillWidth().Clicked() {
				a.draft = a.prefs
				a.page = "settings"
			}
			if ui.Button(c, "导入配置").FillWidth().Disabled(active > 0 || a.revision == "").Clicked() {
				a.page = "import"
			}
			if ui.Button(c, "导出配置").FillWidth().Disabled(len(a.profiles) == 0).Clicked() {
				a.page = "export"
			}

		})
		ui.Scroll(c).Grow(1).MinWidth(0).Background(paper).Children(func() {
			ui.Column(c).FillWidth().Padding(18, 22).Gap(10).Children(func() {
				ui.Row(c).FillWidth().AlignItems(ui.Center).Background(tint).Border(1, ui.Hex("#d7e3ff")).Radius(12).Padding(12, 16).Children(func() {
					ui.Column(c).Grow(1).Gap(3).Children(func() {
						heading(c, "连接中心")
						muted(c, "多服务器连接状态")
					})
					ui.Row(c).AlignItems(ui.Center).Gap(10).Children(func() {
						ui.Column(c).AlignItems(ui.End).Gap(1).Children(func() {
							ui.Textf(c, "%d 台在线", connected).FontSize(17).Bold().TextColor(palette.Accent)
							muted(c, fmt.Sprintf("%d 台运行中", active))
						})
						if ui.Button(c, "断开全部").Padding(6, 10).Radius(8).Disabled(active == 0).Clicked() {
							for _, s := range a.sessions {
								a.stop(s)
							}
						}
					})
				})
				if a.notice != "" && a.popup == nil {
					ui.Text(c, a.notice).TextColor(palette.Danger)
					if ui.Button(c, "重新加载配置").Disabled(a.loading).Clicked() {
						a.reloadAsync()
					}
				}
				if a.loading {
					muted(c, "正在读取服务器配置…")
				}
				if a.prefs.IgnoreCertificateErrors {
					ui.Text(c, "已关闭服务器证书校验").TextColor(palette.Warning)
				}
				if s.challenge != nil && a.popup == nil {
					a.challengeForm(c, s)
					return
				}
				if a.page != "" {
					a.formView(c, a.page)
					return
				}
				card(c, func() {
					ui.Row(c).Gap(14).AlignItems(ui.Center).Children(func() {
						ui.Column(c).Grow(1).Gap(6).Children(func() {
							if p == nil {
								heading(c, "添加第一个服务器")
								if ui.PrimaryButton(c, "添加服务器").Disabled(a.revision == "").Clicked() {
									a.openEditor(true, "")
								}
								return
							}
							stateBadge(c, s.state)
							heading(c, p.Name)
							muted(c, p.Server)
						})
						connectAction(c, a, s)
					})
					ui.Divider(c)
					elapsed := s.elapsed
					if !s.started.IsZero() {
						elapsed = time.Since(s.started)
					}
					ui.Row(c).Gap(18).Children(func() {
						metric(c, "连接时长", elapsed.Truncate(time.Second).String())
						metric(c, "已接收", formatBytes(s.received))
						metric(c, "已发送", formatBytes(s.sent))
					})
					if s.problem != "" {
						ui.Text(c, s.problem).TextColor(palette.Danger)
					}
				})
				ui.Row(c).Gap(8).Children(func() {
					for _, tab := range []string{"连接信息", "连接日志"} {
						button := ui.Button(c, tab)
						if a.section == tab || a.section == "" && tab == "连接信息" {
							button.Background(tint).TextColor(palette.Accent)
						}
						if button.Clicked() {
							a.section = tab
						}
					}
				})
				switch a.section {
				case "", "连接信息":
					card(c, func() {
						ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
							heading(c, "连接信息")
							muted(c, "IPv4 分流")
						})
						serverAddress := ""
						if p != nil {
							serverAddress = p.Server
						}
						if s.net.Address == "" {
							detail(c, "服务器地址", serverAddress)
							if s.net.AdapterName != "" {
								detail(c, "上次网卡", s.net.AdapterName)
							} else {
								muted(c, "连接后显示隧道地址、DNS 和路由。")
							}
							return
						}
						if s.state != "connected" {
							muted(c, "上次连接快照")
						}
						ui.Row(c).Gap(10).AlignItems(ui.Stretch).Children(func() {
							infoGroup(c, "隧道", [][2]string{
								{"服务器地址", serverAddress},
								{"登录用户名", s.net.Username}, {"隧道 IPv4", s.net.Address},
								{"VPN 网关 IP", s.net.Gateway}, {"传输方式", s.net.Transport},
								{"认证 Group", s.net.AuthGroup}, {"网卡名称", s.net.AdapterName}, {"MTU", fmt.Sprint(s.net.MTU)},
							})
							ui.Column(c).Grow(1).Gap(5).Children(func() {
								ui.Text(c, "路由与 DNS").FontSize(15).Bold()
								detail(c, "下发 DNS", strings.Join(s.net.DNS, ", "))
								detail(c, "路由统计", fmt.Sprintf("%d 条隧道 / %d 条绕行", len(s.net.Routes), len(s.net.Excludes)))
								for i, r := range s.net.Routes {
									if i >= 3 {
										break
									}
									detail(c, "隧道路由", r.Destination)
								}
								for i, r := range s.net.Excludes {
									if i >= 3 {
										break
									}
									detail(c, "绕行路由", r.Destination)
								}
								if len(s.net.Routes) > 3 || len(s.net.Excludes) > 3 {
									muted(c, fmt.Sprintf("其余 %d 条路由已收起，避免信息面板过高", max(0, len(s.net.Routes)-3)+max(0, len(s.net.Excludes)-3)))
								}
							})
						})
					})
				case "连接日志":
					card(c, func() {
						ui.Row(c).Children(func() {
							ui.Textf(c, "连接日志  %d", len(s.logs)).Bold().Grow(1)
							if ui.Button(c, "复制日志").Disabled(len(s.logs) == 0).Clicked() {
								mygo.Clipboard.WriteText(strings.Join(s.logs, "\n"))
							}
							if ui.Button(c, "清空").Disabled(len(s.logs) == 0).Clicked() {
								s.logs = nil
							}
						})
						if len(s.logs) == 0 {
							muted(c, "等待连接事件")
						}
						for i := len(s.logs) - 1; i >= 0; i-- {
							muted(c, s.logs[i])
						}
					})
				}
			})
		})
	})
}
func connectAction(c *ui.Context, a *workspace, s *sessionView) {
	if a.current() == nil {
		return
	}
	label := "连接"
	if s.id != "" {
		label = "断开连接"
		if s.stopping {
			label = "正在断开"
		}
	} else if s.state == "failed" {
		label = "重试连接"
	}
	action := ui.PrimaryButton(c, label).Size(84, 84).Radius(42).Padding(0).TextAlign(ui.Center).Disabled(s.stopping)
	if action.Clicked() {
		if s.id != "" {
			a.stop(s)
		} else {
			a.connect(false)
		}
	}
}
func metric(c *ui.Context, label, value string) {
	ui.Column(c).Grow(1).Gap(4).Children(func() { muted(c, label); ui.Text(c, value).Bold() })
}
func infoGroup(c *ui.Context, title string, rows [][2]string) {
	ui.Column(c).Grow(1).Gap(5).Children(func() {
		ui.Text(c, title).FontSize(15).Bold()
		for _, row := range rows {
			detail(c, row[0], row[1])
		}
	})
}
func detail(c *ui.Context, k, v string) {
	if v == "" {
		v = "—"
	}
	ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Text(c, k).Width(82).FontSize(12).TextColor(palette.TextMuted)
		ui.Text(c, v).Grow(1).FontSize(13)
	})
}
func formatBytes(n uint64) string {
	v := float64(n)
	units := []string{"B", "KiB", "MiB", "GiB", "TiB"}
	i := 0
	for v >= 1024 && i < len(units)-1 {
		v /= 1024
		i++
	}
	if i == 0 {
		return fmt.Sprintf("%d B", n)
	}
	return fmt.Sprintf("%.1f %s", v, units[i])
}
func (a *workspace) formView(c *ui.Context, page string) {
	card(c.Key(page), func() {
		switch page {
		case "edit":
			title := "添加服务器"
			if a.editing {
				title = "编辑服务器"
			}
			heading(c, title)
			muted(c, "名称")
			ui.TextInput(c, &a.form.Name).Label("名称").FillWidth()
			muted(c, "服务器地址")
			ui.TextInput(c, &a.form.Server).Label("服务器地址").Placeholder("vpn.example.com:443").FillWidth()
			if runtime.GOOS != "darwin" {
				muted(c, "网卡名称（可选）")
				ui.TextInput(c, &a.form.Adapter).Label("网卡名称").FillWidth()
				muted(c, "留空使用客户端生成的名称，异常退出后会按连接身份自动回收。")
				if runtime.GOOS == "windows" {
					muted(c, "网络类别")
					category := map[string]string{"private": "专用网络"}[a.form.Category]
					if category == "" {
						category = "公共网络"
					}
					ui.Select(c, &category, []string{"公共网络", "专用网络"})
					if category == "专用网络" {
						a.form.Category = "private"
					} else {
						a.form.Category = "public"
					}
				}
			}
			ui.Checkbox(c, &a.form.UDP, "启用 UDP / DTLS")
			if ui.PrimaryButton(c, "保存").Clicked() {
				a.saveProfile()
			}
		case "settings":
			heading(c, "连接设置")
			ui.Checkbox(c, &a.draft.DebugMode, "调试日志（脱敏，下次连接生效）")
			ui.Checkbox(c, &a.draft.AutoReconnect, "临时网络故障时自动重连")
			ui.Checkbox(c, &a.draft.IgnoreCertificateErrors, "忽略服务器证书错误（不推荐）")
			if runtime.GOOS != "darwin" {
				ui.Divider(c)
				heading(c, "窗口与托盘")
				ui.Checkbox(c, &a.draft.LightweightMode, fmt.Sprintf("极简模式 · 收起 %d 秒后释放窗口", a.draft.LightweightDelaySeconds))
				ui.Checkbox(c, &a.draft.MinimizeToTray, "最小化到托盘")
				muted(c, "关闭窗口时")
				options := map[string]string{"ask": "每次询问", "tray": "收起到托盘", "exit": "退出程序"}
				label := options[a.draft.CloseBehavior]
				ui.Select(c, &label, []string{"每次询问", "收起到托盘", "退出程序"})
				for key, text := range options {
					if text == label {
						a.draft.CloseBehavior = key
					}
				}
			}
			muted(c, "连接设置在下一次连接时生效")
			if ui.PrimaryButton(c, "保存设置").Clicked() {
				a.saveSettings()
			}
		case "close":
			heading(c, "关闭窗口")
			if ui.Button(c, "收起到托盘").Clicked() {
				a.page = ""
				a.hide()
			}
			if ui.Button(c, "退出程序").Clicked() {
				a.page = ""
				mygo.App.Quit()
			}
		case "import":
			heading(c, "导入并替换配置")
			muted(c, "所选文件将替换当前服务器列表。")
			if ui.PrimaryButton(c, "选择配置文件").Clicked() {
				a.importFile()
			}
		case "export":
			heading(c, "导出服务器配置")
			muted(c, "文件包含服务器名称及地址，请仅分享给可信的人。")
			if ui.PrimaryButton(c, "选择保存位置").Clicked() {
				if a.report(a.backend.Export(a.window)) {
					a.page = ""
				}
			}
		case "delete":
			heading(c, "删除服务器")
			if p := a.current(); p != nil {
				muted(c, "确认删除「"+p.Name+"」？")
				if ui.Button(c, "确认删除").Clicked() {
					a.remove()
				}
			}
		}
		if ui.Button(c, "取消").Clicked() {
			if a.popupPage != "" {
				a.closePopup()
			} else {
				a.page = ""
			}
			a.notice = ""
		}
	})
}
func (a *workspace) challengeForm(c *ui.Context, s *sessionView) {
	e := s.challenge
	card(c.Key(e.ChallengeID), func() {
		if p := a.current(); p != nil {
			muted(c, p.Name+"  ·  "+p.Server)
		}
		if e.Event == "certificate" {
			heading(c, "核对服务器证书")
			ui.Text(c, explain(e.Reason))
			ui.Text(c, e.Fingerprint)
			if ui.PrimaryButton(c, "仅本次允许").Clicked() {
				a.reply(s, true)
				return
			}
			if ui.Button(c, "拒绝证书").Clicked() {
				a.reply(s, false)
			}
			return
		}
		heading(c, "登录 VPN")
		if e.Rejected {
			ui.Text(c, explain("authentication_rejected")).TextColor(palette.Danger)
		}
		if e.Message != "" {
			muted(c, e.Message)
		}
		for i := range e.Fields {
			f := &e.Fields[i]
			label := f.Label
			if label == "" {
				label = f.Name
			}
			muted(c, label)
			if f.Type == "select" {
				ui.Select(c.Key(f.Name), &f.Input, f.choiceLabels()).Label(label)
			} else {
				in := ui.TextInput(c.Key(f.Name), &f.Input).Label(label).FillWidth()
				if f.Secret {
					in.Password()
				}
			}
		}
		ui.Checkbox(c, &s.remember, "将登录信息保存到系统凭据库")
		if ui.PrimaryButton(c, "登录").Clicked() {
			a.reply(s, true)
			return
		}
		if ui.Button(c, "取消登录").Clicked() {
			a.reply(s, false)
		}
	})
}
