package main

import (
	"context"
	"log"
	"strings"
	"sync"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/hoanglong2311/AI-limit/internal/config"
	"github.com/hoanglong2311/AI-limit/internal/provider"
	"github.com/hoanglong2311/AI-limit/internal/providers/claude"
	"github.com/hoanglong2311/AI-limit/internal/providers/deepseek"
	"github.com/hoanglong2311/AI-limit/internal/view"
)

// serviceNames are the Settings labels, in config.ServiceKeys order.
var serviceNames = map[string]string{
	config.Claude: "Claude", config.Codex: "Codex", config.DeepSeek: "DeepSeek",
	config.Grok: "Grok", config.Antigravity: "Antigravity",
}

// settings is the Settings screen state. Signals are read and written on the
// UI thread only; mu guards cfg, which scheduler goroutines read via skip.
type settings struct {
	open *ui.Signal[bool]
	path string
	on   map[string]*ui.Signal[bool]
	key  *ui.Signal[string]
	msg  *ui.Signal[string]
	ok   *ui.Signal[bool]
	busy *ui.Signal[bool]
	ids  map[string]string // provider ID -> service key

	mu  sync.Mutex
	cfg config.Config
}

func (st *settings) init(path string, cfg config.Config, ps []provider.Provider) {
	st.path, st.cfg = path, cfg
	st.open = ui.NewSignal(false)
	st.key = ui.NewSignal("")
	st.msg = ui.NewSignal("")
	st.ok = ui.NewSignal(false)
	st.busy = ui.NewSignal(false)
	st.on = map[string]*ui.Signal[bool]{}
	for _, k := range config.ServiceKeys {
		st.on[k] = ui.NewSignal(cfg.Enabled(k))
	}
	st.ids = map[string]string{}
	for _, p := range ps {
		st.ids[p.ID()] = view.ServiceKey(p.Service())
	}
}

func (st *settings) enabled(key string) bool {
	st.mu.Lock()
	defer st.mu.Unlock()
	return st.cfg.Enabled(key)
}

// skip is the scheduler hook: disabled services are not fetched.
func (st *settings) skip(id string) bool {
	k := st.ids[id]
	return k != "" && !st.enabled(k)
}

// sync persists switches that changed; returns the services turned on so
// they can be fetched right away.
func (st *settings) sync() (turnedOn []string) {
	st.mu.Lock()
	cfg := st.cfg
	changed := false
	for _, k := range config.ServiceKeys {
		if v := st.on[k].Get(); v != cfg.Enabled(k) {
			cfg = cfg.SetEnabled(k, v)
			changed = true
			if v {
				turnedOn = append(turnedOn, k)
			}
		}
	}
	st.cfg = cfg
	st.mu.Unlock()
	if changed && st.path != "" {
		if err := config.Save(st.path, cfg); err != nil {
			log.Print("config: ", err)
		}
	}
	return turnedOn
}

func (a *app) openSettings() {
	a.set.msg.Set("")
	a.set.open.Set(true)
}

// providersFor returns the scheduler providers of the given service keys.
func (a *app) providersFor(keys []string) []provider.Provider {
	var out []provider.Provider
	for _, p := range a.sched.Providers() {
		for _, k := range keys {
			if a.set.ids[p.ID()] == k {
				out = append(out, p)
			}
		}
	}
	return out
}

func (a *app) refreshIn(ps []provider.Provider) {
	if len(ps) == 0 {
		return
	}
	go a.sched.RefreshAll(context.Background(), ps)
}

// refreshNow refreshes every enabled service at once. Claude, Grok and
// Antigravity keep their 5-minute minimum cooldown.
func (a *app) refreshNow() {
	if a.refreshing.Peek() {
		return
	}
	now := time.Now()
	a.now.Set(now)
	wait := claude.CooldownLeft(a.claude.NextAllowed(), now)
	if wait > 0 {
		a.claudeWait.Set(now.Add(wait))
	} else {
		a.claudeWait.Set(time.Time{})
	}
	gwait := claude.CooldownLeft(a.grok.NextAllowed(), now)
	if gwait > 0 {
		a.grokWait.Set(now.Add(gwait))
	} else {
		a.grokWait.Set(time.Time{})
	}
	agwait := claude.CooldownLeft(a.agy.NextAllowed(), now)
	if agwait > 0 {
		a.agyWait.Set(now.Add(agwait))
	} else {
		a.agyWait.Set(time.Time{})
	}
	var ps []provider.Provider
	for _, p := range a.sched.Providers() {
		k := a.set.ids[p.ID()]
		if k != "" && !a.set.enabled(k) {
			continue
		}
		if (k == config.Claude && wait > 0) || (k == config.Grok && gwait > 0) ||
			(k == config.Antigravity && (agwait > 0 || a.agyBusy)) {
			continue
		}
		ps = append(ps, p)
	}
	a.refreshing.Set(true)
	if a.upd.poller != nil {
		a.upd.poller.Trigger()
	}
	go func() {
		a.sched.RefreshAll(context.Background(), ps)
		snap := a.sched.Snapshot()
		a.win.Update(func() {
			a.now.Set(time.Now())
			a.rows.Set(snap)
			a.refreshing.Set(false)
		})
	}()
}

func (a *app) saveKey() {
	err := deepseek.SaveKey(a.set.key.Peek())
	a.set.key.Set("")
	if err != nil {
		a.set.msg.Set("Không lưu được key: " + err.Error())
		a.set.ok.Set(false)
		return
	}
	a.set.msg.Set("Đã lưu key vào Keychain")
	a.set.ok.Set(true)
	a.refreshIn(a.providersFor([]string{config.DeepSeek}))
}

// checkKey calls the balance API with the typed key, or the saved one when
// the field is empty, and shows only valid/invalid.
func (a *app) checkKey() {
	if a.set.busy.Peek() {
		return
	}
	typed := strings.TrimSpace(a.set.key.Peek())
	p := &deepseek.Provider{Label: "check"}
	if typed != "" {
		p.Key = func(context.Context) (string, error) { return typed, nil }
	}
	a.set.busy.Set(true)
	a.set.msg.Set("Đang kiểm tra…")
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		_, err := p.Fetch(ctx)
		a.win.Update(func() {
			a.set.busy.Set(false)
			a.set.msg.Set(deepseek.CheckText(err))
			a.set.ok.Set(err == nil)
		})
	}()
}

func (a *app) settingsView() {
	ui.Effect(func() {
		if on := a.set.sync(); len(on) > 0 {
			a.refreshIn(a.providersFor(on))
		}
	})
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(view.Pad), s.Gap(view.BlockGap)).Children(func() {
		ui.Text("Cài đặt").Style(s.FontSize(view.TitleSize), s.FontWeight(s.Semibold))
		ui.Column().Style(glassCard, s.Gap(view.RowGap)).Children(func() {
			ui.Text("Dịch vụ hiển thị").Style(s.FontSize(view.SmallSize), s.TextColor(s.Palette.TextMuted))
			for _, k := range config.ServiceKeys {
				name := serviceNames[k]
				ui.Row().Style(s.Gap(view.ColGap), s.Align(s.Center)).Children(func() {
					ui.Text(name).Style(s.FontSize(view.BodySize), s.Grow(1))
					ui.Switch(a.set.on[k], "").Label(name)
				})
			}
		})
		ui.Column().Style(glassCard, s.Gap(view.RowGap)).Children(func() {
			ui.Text("API key DeepSeek").Style(s.FontSize(view.BodySize))
			ui.TextInput(a.set.key).Password(true).Placeholder("sk-…").Style(s.FontSize(view.BodySize))
			ui.Row().Style(s.Gap(view.ColGap), s.Align(s.Center)).Children(func() {
				ui.Button("Lưu vào Keychain").Style(s.FontSize(view.SmallSize)).
					Disabled(func() bool { return strings.TrimSpace(a.set.key.Get()) == "" }).
					OnClick(a.saveKey)
				ui.Button("Kiểm tra").Style(s.FontSize(view.SmallSize)).
					Disabled(a.set.busy).OnClick(a.checkKey)
			})
			ui.Show(func() bool { return a.set.msg.Get() != "" }, func() {
				ui.Text(a.set.msg).Style(
					s.FontSize(view.SmallSize),
					s.Dynamic(func() s.Attr {
						if a.set.ok.Get() {
							return s.TextColor(s.Hex(view.GreenHex))
						}
						if !a.set.busy.Get() {
							return s.TextColor(s.Palette.Danger)
						}
						return s.TextColor(s.Palette.TextMuted)
					}),
				)
			})
			ui.Text("Key chỉ lưu trong macOS Keychain (mục ai-limit.deepseek).").Style(
				s.FontSize(view.SmallSize), s.TextColor(s.Palette.TextMuted),
			)
		})
		ui.Spacer()
		ui.Row().Children(func() {
			ui.Spacer()
			ui.Button("Xong").OnClick(func() { a.set.open.Set(false) })
		})
	})
}
