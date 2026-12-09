package main

import (
	"fmt"
	"github.com/egoist/mygo/ui"
	"strings"
	"time"
)

var paper = ui.Hex("#f6f8fc")
var sidebar = ui.Hex("#f0f3f9")
var tint = ui.Hex("#e8efff")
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
	ui.Column(c).FillWidth().Background(ui.Hex("#ffffff")).Border(1, palette.Border).Radius(14).Padding(18, 22).Gap(10).Children(children)
}
func heading(c *ui.Context, s string) { ui.Text(c, s).FontSize(19).Bold() }
func (a *workspace) edit(add bool) {
	a.notice = ""
	a.editing = !add
	if add {
		a.form = profile{ID: uuid()}
	} else if p := a.current(); p != nil {
		a.form = *p
	}
	a.page = "edit"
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
		ui.Column(c).Width(232).Shrink(0).Padding(18).Gap(12).Background(sidebar).Children(func() {
			ui.Row(c).Gap(9).AlignItems(ui.Center).Children(func() {
				ui.Column(c).Size(36, 36).Radius(9).Background(palette.Accent).Center().Children(func() { ui.Text(c, "G").Bold().FontSize(20).TextColor(ui.Hex("#ffffff")) })
				ui.Text(c, "GeekOCTunnel").Bold().FontSize(18)
			})
			ui.Row(c).AlignItems(ui.Center).Children(func() {
				ui.Textf(c, "服务器  %d", len(a.profiles)).Grow(1).TextColor(palette.TextMuted)
				if ui.Button(c, "＋").Label("添加服务器").Disabled(a.revision == "").Clicked() {
					a.edit(true)
				}
			})
			ui.Scroll(c).Grow(1).Children(func() {
				ui.Column(c).FillWidth().Gap(5).Children(func() {
					if len(a.profiles) == 0 {
						muted(c, "还没有服务器")
					}
					for _, item := range a.profiles {
						el := ui.Button(c.Key(item.ID), item.Name).FillWidth().Label(item.Name)
						if item.ID == a.selected {
							el.Background(tint).TextColor(palette.Accent)
						}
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
			muted(c, "配置仅保存在本机")
		})
		ui.Scroll(c).Grow(1).MinWidth(0).Background(paper).Children(func() {
			ui.Column(c).FillWidth().Padding(24, 28).Gap(14).Children(func() {
				ui.Row(c).AlignItems(ui.Center).Children(func() {
					ui.Textf(c, "工作空间   ›   已连接 %d 台", connected).Grow(1).TextColor(palette.TextMuted)
					if ui.Button(c, "断开全部").Disabled(active == 0).Clicked() {
						for _, s := range a.sessions {
							a.stop(s)
						}
					}
				})
				if a.notice != "" {
					ui.Text(c, a.notice).TextColor(palette.Danger)
					if ui.Button(c, "重新加载配置").Clicked() {
						a.reload()
					}
				}
				if a.prefs.IgnoreCertificateErrors {
					ui.Text(c, "已关闭服务器证书校验").TextColor(palette.Warning)
				}
				if s.challenge != nil {
					a.challengeForm(c, s)
					return
				}
				if a.page != "" {
					a.formView(c)
					return
				}
				ui.Text(c, "连接，从这里开始。").FontSize(26).Bold()
				muted(c, "管理你的服务器，访问需要的网络。")
				card(c, func() {
					ui.Row(c).Children(func() {
						ui.Text(c, "●  "+explain(s.state)).TextColor(palette.Accent).Grow(1)
						muted(c, "OPENCONNECT")
					})
					ui.Divider(c)
					ui.Row(c).Gap(18).AlignItems(ui.Center).Children(func() {
						ui.Column(c).Size(68, 68).Radius(34).Background(tint).Center().Children(func() { ui.Text(c, "⏻").FontSize(32).TextColor(palette.Accent) })
						ui.Column(c).Grow(1).Gap(6).Children(func() {
							if p == nil {
								heading(c, "添加第一个服务器")
								if ui.PrimaryButton(c, "添加服务器").Disabled(a.revision == "").Clicked() {
									a.edit(true)
								}
								return
							}
							heading(c, p.Name)
							muted(c, p.Server)
							ui.Row(c).Gap(6).Children(func() {
								label := "连接"
								if s.id != "" {
									label = "断开连接"
								}
								if ui.PrimaryButton(c, label).Disabled(s.stopping || s.state == "failed").Clicked() {
									if s.id != "" {
										a.stop(s)
									} else {
										a.connect(false)
									}
								}
								if ui.Button(c, "换账号连接").Disabled(s.id != "" || s.state == "failed").Clicked() {
									a.connect(true)
								}
								if ui.Button(c, "编辑").Disabled(s.id != "").Clicked() {
									a.edit(false)
								}
							})
						})
					})
					ui.Divider(c)
					elapsed := s.elapsed
					if !s.started.IsZero() {
						elapsed = time.Since(s.started)
					}
					ui.Row(c).Gap(12).Children(func() {
						metric(c, "连接时长", elapsed.Truncate(time.Second).String())
						metric(c, "已接收", formatBytes(s.received))
						metric(c, "已发送", formatBytes(s.sent))
					})
					if s.problem != "" {
						ui.Text(c, s.problem).TextColor(palette.Danger)
					}
				})
				card(c, func() {
					heading(c, "连接信息")
					if s.net.Address == "" {
						muted(c, "连接后显示隧道地址、DNS 和路由。")
						return
					}
					if s.state != "connected" {
						muted(c, "上次连接快照")
					}
					for _, row := range [][2]string{{"登录用户名", s.net.Username}, {"隧道 IPv4", s.net.Address}, {"VPN 网关 IP", s.net.Gateway}, {"传输方式", s.net.Transport}, {"网卡名称", s.net.AdapterName}, {"MTU", fmt.Sprint(s.net.MTU)}, {"下发 DNS", strings.Join(s.net.DNS, ", ")}} {
						detail(c, row[0], row[1])
					}
					for _, r := range s.net.Routes {
						detail(c, "隧道路由", r.Destination)
					}
				})
				card(c, func() {
					ui.Row(c).Children(func() {
						ui.Textf(c, "连接日志  %d", len(s.logs)).Bold().Grow(1)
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
				if p != nil {
					card(c, func() {
						heading(c, "服务器详情")
						detail(c, "地址", p.Server)
						if ui.Button(c, "删除服务器").Disabled(s.id != "").Clicked() {
							a.page = "delete"
						}
					})
				}
			})
		})
	})
}
func metric(c *ui.Context, label, value string) {
	ui.Column(c).Grow(1).Gap(4).Children(func() { muted(c, label); ui.Text(c, value).Bold() })
}
func detail(c *ui.Context, k, v string) {
	if v == "" {
		v = "—"
	}
	ui.Row(c).Gap(12).Children(func() { ui.Text(c, k).Width(96).TextColor(palette.TextMuted); ui.Text(c, v).Grow(1) })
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
func (a *workspace) formView(c *ui.Context) {
	card(c.Key(a.page), func() {
		switch a.page {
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
			ui.Checkbox(c, &a.form.UDP, "启用 UDP / DTLS")
			if ui.PrimaryButton(c, "保存").Clicked() {
				a.saveProfile()
			}
		case "settings":
			heading(c, "连接设置")
			ui.Checkbox(c, &a.draft.AutoReconnect, "临时网络故障时自动重连")
			ui.Checkbox(c, &a.draft.IgnoreCertificateErrors, "忽略服务器证书错误（不推荐）")
			muted(c, "设置在下一次连接时生效")
			if ui.PrimaryButton(c, "保存设置").Clicked() {
				a.saveSettings()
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
			a.page = ""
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
		ui.Checkbox(c, &s.remember, "将登录信息保存到系统钥匙串")
		if ui.PrimaryButton(c, "登录").Clicked() {
			a.reply(s, true)
			return
		}
		if ui.Button(c, "取消登录").Clicked() {
			a.reply(s, false)
		}
	})
}
