// Command ai-limit is a macOS menu bar app showing AI usage limits.
package main

import (
	"bytes"
	"context"
	"flag"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"log"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/hoanglong2311/AI-limit/internal/config"
	"github.com/hoanglong2311/AI-limit/internal/provider"
	"github.com/hoanglong2311/AI-limit/internal/providers/antigravity"
	"github.com/hoanglong2311/AI-limit/internal/providers/claude"
	"github.com/hoanglong2311/AI-limit/internal/providers/codex"
	"github.com/hoanglong2311/AI-limit/internal/providers/deepseek"
	"github.com/hoanglong2311/AI-limit/internal/providers/grokbuild"
	"github.com/hoanglong2311/AI-limit/internal/providers/mock"
	"github.com/hoanglong2311/AI-limit/internal/scheduler"
	"github.com/hoanglong2311/AI-limit/internal/update"
	"github.com/hoanglong2311/AI-limit/internal/view"
)

const (
	winHeight    = 480
	cardPadX     = 12
	cardPadY     = 10
	cardBarWidth = view.BarWidth - 2*cardPadX
)

var (
	glassCard = s.Of(
		s.Width(s.Fill),
		s.Padding(cardPadY, cardPadX),
		s.Radius(10),
		s.Gap(view.TitleGap),
		s.Background(s.LightDark(s.RGBA(255, 255, 255, 0.42), s.RGBA(255, 255, 255, 0.08))),
		s.BorderWidth(0.5),
		s.BorderColor(s.LightDark(s.RGBA(0, 0, 0, 0.08), s.RGBA(255, 255, 255, 0.14))),
	)
	trackBg = s.LightDark(s.RGBA(0, 0, 0, 0.08), s.RGBA(255, 255, 255, 0.14))
)

type app struct {
	win      *mygo.Window
	tray     *mygo.Tray
	sched    *scheduler.Scheduler
	rows     *ui.Signal[[]scheduler.State]
	now      *ui.Signal[time.Time]
	quitting bool
	upd      updater
	set      settings
	claude   *claude.Client
	// refreshing is true while a manual refresh runs (button disabled).
	refreshing *ui.Signal[bool]
	// claudeWait is when Claude may be called again after a manual
	// refresh was refused by the cooldown; zero when none.
	claudeWait *ui.Signal[time.Time]
	grok       *grokbuild.Client
	grokWait   *ui.Signal[time.Time]
	agy        *antigravity.Client
	agyWait    *ui.Signal[time.Time]
	agyBusy    bool
}

func newApp(cl *claude.Client, gc *grokbuild.Client, ac *antigravity.Client) *app {
	return &app{
		rows:       ui.NewSignalFunc([]scheduler.State(nil), func(_, _ []scheduler.State) bool { return false }),
		now:        ui.NewSignal(time.Now()),
		refreshing: ui.NewSignal(false),
		claudeWait: ui.NewSignal(time.Time{}),
		grokWait:   ui.NewSignal(time.Time{}),
		agyWait:    ui.NewSignal(time.Time{}),
		claude:     cl,
		grok:       gc,
		agy:        ac,
		upd:        newUpdater(),
	}
}

// barColor maps view levels to theme colors.
func barColor(l view.Level) s.Color {
	switch l {
	case view.Red:
		return s.Hex(view.RedHex)
	case view.Yellow:
		return s.Hex(view.YellowHex)
	}
	return s.Hex(view.GreenHex)
}

func (a *app) enabledRows() []scheduler.State {
	// Read switch signals so toggling in Settings updates the view reactively.
	for _, k := range config.ServiceKeys {
		_ = a.set.on[k].Get()
	}
	return view.FilterEnabled(a.rows.Get(), a.set.enabled)
}

func (a *app) findBlock(title string) (view.Block, bool) {
	for _, b := range view.Group(a.enabledRows()) {
		if b.Title == title {
			return b, true
		}
	}
	return view.Block{}, false
}

func (a *app) findLine(title, id string) (view.Line, bool) {
	b, ok := a.findBlock(title)
	if !ok {
		return view.Line{}, false
	}
	for _, l := range b.Lines {
		if l.State.ID == id {
			return l, true
		}
	}
	return view.Line{}, false
}

func (a *app) lineView(blockTitle, lineID string) {
	line := func() view.Line {
		l, _ := a.findLine(blockTitle, lineID)
		return l
	}
	ui.Column().Style(s.Gap(2)).Children(func() {
		ui.Row().Style(s.Gap(view.ColGap), s.Align(s.Center)).Children(func() {
			ui.Text(func() string { return line().Label }).Style(
				s.FontSize(view.BodySize), s.Width(view.LabelWidth), s.TextColor(s.Palette.TextMuted),
			)
			ui.Show(func() bool { return !line().State.Fresh() }, func() {
				ui.Text(func() string { return line().State.Label() }).Style(
					s.FontSize(view.BodySize), s.Grow(1),
					s.Dynamic(func() s.Attr {
						if line().State.Status == scheduler.StatusError {
							return s.TextColor(s.Palette.Danger)
						}
						return s.TextColor(s.Palette.TextMuted)
					}),
				)
			}, func() {
				ui.Show(func() bool { return line().State.Usage.Kind == provider.KindBalance }, func() {
					ui.Spacer()
					ui.Text(func() string {
						u := line().State.Usage
						return view.Money(u.Balance, u.Currency)
					}).Style(s.FontSize(view.BodySize), s.FontWeight(s.Semibold), s.FontFeatures("tnum"))
				}, func() {
					ui.Box().Style(
						s.Width(cardBarWidth), s.Height(view.BarHeight),
						s.Radius(view.BarRadius), s.Background(trackBg),
					).Children(func() {
						ui.Box().Style(
							s.Height(view.BarHeight), s.Radius(view.BarRadius),
							s.Dynamic(func() s.Attr {
								p := min(max(line().State.Usage.UsedPercent, 0), 100)
								return s.Of(
									s.Width(float32(p/100*cardBarWidth)),
									s.Background(barColor(view.LevelFor(p))),
								)
							}),
						)
					})
					ui.Text(func() string { return view.Percent(line().State.Usage.UsedPercent) }).Style(
						s.FontSize(view.BodySize), s.Width(view.PctWidth),
						s.TextAlign(s.End), s.FontFeatures("tnum"),
					)
				})
			})
		})
		note := func() string { return view.Note(a.now.Get(), line().State) }
		ui.Show(func() bool { return note() != "" }, func() {
			ui.Text(note).Style(
				s.FontSize(view.SmallSize), s.TextColor(s.Palette.TextMuted),
				s.FontFeatures("tnum"), s.Padding(0, 0, 0, view.SubIndent),
			)
		})
	})
}

func (a *app) cooldownFor(title string) string {
	now := a.now.Get()
	switch title {
	case "Claude":
		return view.CooldownText(claude.CooldownLeft(a.claudeWait.Get(), now))
	case "Grok":
		return view.CooldownText(claude.CooldownLeft(a.grokWait.Get(), now))
	case "Antigravity · Gemini":
		return view.CooldownText(claude.CooldownLeft(a.agyWait.Get(), now))
	}
	return ""
}

func (a *app) blockView(title string) {
	blk := func() view.Block {
		b, _ := a.findBlock(title)
		return b
	}
	ui.Column().Style(glassCard).Children(func() {
		ui.Row().Style(s.Gap(view.ColGap), s.Align(s.Center)).Children(func() {
			ui.Text(title).Style(s.FontSize(view.TitleSize), s.FontWeight(s.Semibold), s.Grow(1))
			ui.Show(func() bool { return blk().Account != "" }, func() {
				ui.Text(func() string { return blk().Account }).Style(
					s.FontSize(view.SmallSize), s.TextColor(s.Palette.TextMuted),
				)
			})
		})
		cd := func() string { return a.cooldownFor(title) }
		ui.Show(func() bool { return cd() != "" }, func() {
			ui.Text(cd).Style(s.FontSize(view.SmallSize), s.TextColor(s.Palette.TextMuted), s.FontFeatures("tnum"))
		})
		ui.Show(func() bool { return blk().Setup != "" }, func() {
			ui.Text(func() string { return blk().Setup }).Style(
				s.FontSize(view.SmallSize), s.TextColor(s.Palette.TextMuted),
			)
			ui.Row().Children(func() {
				ui.Button("Mở Cài đặt").Style(s.FontSize(view.SmallSize)).OnClick(a.openSettings)
			})
		}, func() {
			ui.Column().Style(s.Gap(view.RowGap)).Children(func() {
				ui.For(
					func() []view.Line { return blk().Lines },
					func(l view.Line) string { return l.State.ID },
					func(l view.Line) { a.lineView(title, l.State.ID) },
				)
			})
		})
	})
}

func (a *app) view() {
	c := ui.Current()
	vibrant := c.Vibrancy()
	c.Root().Style(s.Dynamic(func() s.Attr {
		if vibrant.Get() {
			return s.Background(s.Transparent)
		}
		return s.Background(s.Palette.Background)
	}))
	ui.Shortcut(0, ui.KeyEscape, func() {
		if a.set.open.Peek() {
			a.set.open.Set(false)
			return
		}
		a.win.Hide()
	})
	ui.Shortcut(ui.Cmd, ui.KeyQ, mygo.App.Quit)

	ui.Show(a.set.open, func() {
		a.settingsView()
	}, func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(view.Pad), s.Gap(view.FooterGap)).Children(func() {
			ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill)).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
					ui.For(
						func() []view.Block { return view.Group(a.enabledRows()) },
						func(b view.Block) string { return b.Title },
						func(b view.Block) { a.blockView(b.Title) },
					)
				})
			})
			ui.Divider()
			ui.Row().Style(s.Gap(view.ColGap), s.Align(s.Center)).Children(func() {
				ui.Text(func() string { return footerText(a.now.Get(), a.enabledRows()) }).Style(
					s.FontSize(view.SmallSize), s.TextColor(s.Palette.TextMuted),
					s.FontFeatures("tnum"), s.Grow(1),
				)
				ui.Button(func() string {
					if a.refreshing.Get() {
						return "Đang làm mới…"
					}
					return "Làm mới"
				}).Style(s.FontSize(view.SmallSize)).Disabled(a.refreshing).OnClick(a.refreshNow)
			})
			ui.Row().Style(s.Gap(view.ColGap), s.Align(s.Center)).Children(func() {
				ui.Spacer()
				a.updateButton()
				ui.Button("Cài đặt").OnClick(a.openSettings)
				ui.Button("Thoát").OnClick(mygo.App.Quit)
			})
			a.updateError()
		})
	})
}

func (a *app) toggle() {
	if a.win.IsVisible() {
		a.win.Hide()
		return
	}
	if b := a.tray.Bounds(); b.Width > 0 {
		w := a.win.Bounds()
		a.win.SetPosition(b.X+(b.Width-w.Width)/2, b.Y+b.Height+6)
	} else {
		a.win.Center()
	}
	a.win.Update(func() { a.now.Set(time.Now()) })
	a.win.Show()
	a.refreshAntigravityOnOpen()
}

func (a *app) refreshAntigravityOnOpen() {
	if a.agyBusy || a.refreshing.Peek() || !a.set.enabled(config.Antigravity) {
		return
	}
	if claude.CooldownLeft(a.agy.NextAllowed(), time.Now()) > 0 {
		return
	}
	ps := a.providersFor([]string{config.Antigravity})
	if len(ps) == 0 {
		return
	}
	a.agyBusy = true
	go func() {
		a.sched.RefreshAll(context.Background(), ps)
		snap := a.sched.Snapshot()
		a.win.Update(func() {
			a.now.Set(time.Now())
			a.rows.Set(snap)
			a.agyBusy = false
		})
	}()
}

func (a *app) ready() {
	var err error
	a.tray, err = mygo.NewTray(mygo.TrayOptions{Icon: trayIcon(), IconIsTemplate: true, ToolTip: "AI Limit"})
	if err != nil {
		log.Fatal("tray: ", err)
	}
	a.win = mygo.NewWindow(mygo.WindowOptions{
		Title: "AI Limit", Width: view.WinWidth, Height: winHeight, Hidden: true, Frameless: true,
		Transparent: true, Vibrancy: mygo.VibrancyGlass,
		VibrancyTint: "light-dark(rgba(255, 255, 255, 0.22), rgba(24, 24, 30, 0.32))",
		CornerRadius: 16,
		DisableResize: true, DisableMinimize: true, DisableMaximize: true,
		DisableFullScreen: true, AlwaysOnTop: true, SkipTaskbar: true,
		Content: ui.View(a.view),
	})
	a.win.OnBlur(a.win.Hide)
	a.win.OnClose(func(e *mygo.CloseEvent) {
		if !a.quitting {
			e.PreventDefault()
			a.win.Hide()
		}
	})
	a.tray.OnClick(a.toggle)
	a.rows.Set(a.sched.Snapshot())
	markLaunched()
	ctx, cancel := context.WithCancel(context.Background())
	mygo.App.OnWillQuit(func(*mygo.QuitEvent) { cancel(); a.tray.Destroy() })
	go a.sched.Run(ctx)
	a.upd.poller = update.NewPoller(a.checkOnce)
	go a.upd.poller.Run(ctx)
}

func trayIcon() []byte {
	img := image.NewNRGBA(image.Rect(0, 0, 32, 32))
	ink := image.NewUniform(color.NRGBA{A: 255})
	for i, h := range []int{10, 18, 26} {
		x := 5 + i*8
		draw.Draw(img, image.Rect(x, 29-h, x+6, 29), ink, image.Point{}, draw.Src)
	}
	var b bytes.Buffer
	_ = png.Encode(&b, img)
	return b.Bytes()
}

// perProvider sets intervals: Claude never more often than claude.MinInterval.
func perProvider(ps []provider.Provider, def time.Duration) map[string]time.Duration {
	m := map[string]time.Duration{"mock:Mock:demo-quota": 30 * time.Second}
	for _, p := range ps {
		switch p.(type) {
		case *claude.Provider:
			m[p.ID()] = max(def, claude.MinInterval)
		case *grokbuild.Provider:
			m[p.ID()] = max(def, grokbuild.MinInterval)
		}
	}
	return m
}

func main() {
	cfgPath, err := config.DefaultPath()
	if err != nil {
		log.Print("config: ", err)
	}
	cfg := config.Defaults()
	if cfgPath != "" {
		if cfg, err = config.Load(cfgPath); err != nil {
			log.Print(err)
		}
	}
	// Flags override the config file; launched from Finder there are none.
	interval := flag.Duration("interval", cfg.IntervalDuration(), "chu kỳ làm mới mặc định")
	claudeEmail := flag.String("claude-email", cfg.ClaudeEmail, "email tài khoản Claude")
	codexLabel := flag.String("codex-label", cfg.CodexLabel, "nhãn tài khoản Codex")
	demo := flag.Bool("demo", cfg.Demo, "hiện các provider mock")
	flag.Parse()
	if *finishUpdate {
		runFinishHelper()
	}

	var ps []provider.Provider
	if *demo {
		ps = append(ps,
			&mock.Provider{Name: "Mock", Label: "demo-quota", FailRate: 0.2},
			&mock.Provider{Name: "Mock", Label: "demo-balance", Balance: true},
		)
	}
	ps = append(ps, codex.Rows(&codex.Reader{Label: *codexLabel})...)
	cl := &claude.Client{Email: *claudeEmail}
	ps = append(ps, claude.Rows(cl)...)
	ps = append(ps,
		&deepseek.Provider{Label: "default"},
	)
	gc := &grokbuild.Client{}
	ps = append(ps, &grokbuild.Provider{Client: gc})
	ac := &antigravity.Client{}
	ps = append(ps, antigravity.Rows(ac)...)
	a := newApp(cl, gc, ac)
	a.set.init(cfgPath, cfg, ps)
	a.sched = scheduler.New(scheduler.Config{
		Skip:        a.set.skip,
		ManualOnly:  func(id string) bool { return a.set.ids[id] == config.Antigravity },
		Interval:    *interval,
		Timeout:     30 * time.Second,
		PerProvider: perProvider(ps, *interval),
	}, ps, func() {
		if a.win == nil {
			return
		}
		snap := a.sched.Snapshot()
		a.win.Update(func() {
			a.now.Set(time.Now())
			a.rows.Set(snap)
		})
	})
	mygo.App.SetName("AI Limit")
	mygo.App.SetActivationPolicy(mygo.ActivationPolicyAccessory)
	mygo.App.OnBeforeQuit(func(*mygo.QuitEvent) { a.quitting = true })
	mygo.App.WhenReady(a.ready)
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}

// footerText shows the running version (update.Current, the value the
// update checker compares against) and the last update time.
func footerText(now time.Time, rows []scheduler.State) string {
	return view.Footer(update.Current, now, rows)
}
