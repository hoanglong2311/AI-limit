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

type app struct {
	win      *mygo.Window
	tray     *mygo.Tray
	sched    *scheduler.Scheduler
	rows     []scheduler.State
	quitting bool
	upd      updater
	set      settings
	claude   *claude.Client
	// refreshing is true while a manual refresh runs (button disabled).
	refreshing bool
	// claudeWait is when Claude may be called again after a manual
	// refresh was refused by the cooldown; zero when none.
	claudeWait time.Time
	grok     *grokbuild.Client
	grokWait time.Time
	agy      *antigravity.Client
	agyWait  time.Time
	agyBusy  bool
}

// barColor maps view levels to theme colors.
func barColor(t *ui.Theme, l view.Level) ui.Color {
	switch l {
	case view.Red:
		return ui.Hex(view.RedHex)
	case view.Yellow:
		return ui.Hex(view.YellowHex)
	}
	return ui.Hex(view.GreenHex)
}

func (a *app) line(c *ui.Context, now time.Time, l view.Line) {
	t := c.Theme()
	s := l.State
	ui.Column(c.Key(s.ID)).Gap(2).Children(func() {
		ui.Row(c).Gap(view.ColGap).AlignItems(ui.Center).Children(func() {
			ui.Text(c, l.Label).FontSize(view.BodySize).Width(view.LabelWidth).TextColor(t.TextMuted)
			switch {
			case !s.Fresh():
				lbl := ui.Text(c, s.Label()).FontSize(view.BodySize).Grow(1)
				if s.Status == scheduler.StatusError {
					lbl.TextColor(t.Danger)
				} else {
					lbl.TextColor(t.TextMuted)
				}
			case s.Usage.Kind == provider.KindBalance:
				ui.Spacer(c)
				ui.Text(c, view.Money(s.Usage.Balance, s.Usage.Currency)).FontSize(view.BodySize).
					FontWeight(600).FontFeatures("tnum")
			default:
				p := min(max(s.Usage.UsedPercent, 0), 100)
				ui.Box(c).Width(view.BarWidth).Height(view.BarHeight).Radius(view.BarRadius).
					Background(t.TextMuted.Alpha(0.2)).Children(func() {
					ui.Box(c).Width(float32(p / 100 * view.BarWidth)).Height(view.BarHeight).
						Radius(view.BarRadius).Background(barColor(t, view.LevelFor(p)))
				})
				ui.Text(c, view.Percent(s.Usage.UsedPercent)).FontSize(view.BodySize).
					Width(view.PctWidth).TextAlign(ui.End).FontFeatures("tnum")
			}
		})
		if n := view.Note(now, s); n != "" {
			ui.Text(c, n).FontSize(view.SmallSize).TextColor(t.TextMuted).
				FontFeatures("tnum").Padding(0, 0, 0, view.SubIndent)
		}
	})
}

func (a *app) block(c *ui.Context, now time.Time, b view.Block) {
	t := c.Theme()
	ui.Column(c.Key(b.Title)).Gap(view.TitleGap).Children(func() {
		ui.Row(c).Gap(view.ColGap).Children(func() {
			ui.Text(c, b.Title).FontSize(view.TitleSize).FontWeight(600).Grow(1)
			if b.Account != "" {
				ui.Text(c, b.Account).FontSize(view.SmallSize).TextColor(t.TextMuted)
			}
		})
		wait := map[string]time.Time{
			"Claude":               a.claudeWait,
			"Grok":                 a.grokWait,
			"Antigravity · Gemini": a.agyWait,
		}
		if w, ok := wait[b.Title]; ok {
			if n := view.CooldownText(claude.CooldownLeft(w, now)); n != "" {
				ui.Text(c, n).FontSize(view.SmallSize).TextColor(t.TextMuted).FontFeatures("tnum")
			}
		}
		if b.Setup != "" {
			ui.Text(c, b.Setup).FontSize(view.SmallSize).TextColor(t.TextMuted)
			ui.Row(c).Children(func() {
				ui.Button(c, "Mở Cài đặt").FontSize(view.SmallSize).OnClick(a.openSettings)
			})
			return
		}
		ui.Column(c).Gap(view.RowGap).Children(func() {
			for _, l := range b.Lines {
				a.line(c, now, l)
			}
		})
	})
}

func (a *app) view(c *ui.Context) {
	if c.Shortcut(0, ui.KeyEscape) {
		a.win.Hide()
	}
	c.OnShortcut(ui.Cmd, ui.KeyQ, mygo.App.Quit)
	if a.set.open {
		a.settingsView(c)
		return
	}
	now := time.Now()
	t := c.Theme()
	rows := view.FilterEnabled(a.rows, a.set.enabled)
	ui.Column(c).Fill().Padding(view.Pad).Gap(view.FooterGap).Children(func() {
		ui.Scroll(c).Grow(1).Children(func() {
			ui.Column(c).Gap(view.BlockGap).Children(func() {
				for _, b := range view.Group(rows) {
					a.block(c, now, b)
				}
			})
		})
		ui.Divider(c)
		ui.Row(c).Gap(view.ColGap).AlignItems(ui.Center).Children(func() {
			ui.Text(c, footerText(now, rows)).FontSize(view.SmallSize).
				TextColor(t.TextMuted).FontFeatures("tnum").Grow(1)
			label := "Làm mới"
			if a.refreshing {
				label = "Đang làm mới…"
			}
			ui.Button(c, label).FontSize(view.SmallSize).Disabled(a.refreshing).OnClick(a.refreshNow)
		})
		ui.Row(c).Gap(view.ColGap).AlignItems(ui.Center).Children(func() {
			ui.Spacer(c)
			a.updateButton(c)
			ui.Button(c, "Cài đặt").OnClick(a.openSettings)
			ui.Button(c, "Thoát").OnClick(mygo.App.Quit)
		})
		a.updateError(c)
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
	a.win.Show()
	a.refreshAntigravityOnOpen()
}

func (a *app) refreshAntigravityOnOpen() {
	if a.agyBusy || a.refreshing || !a.set.enabled(config.Antigravity) {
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
		a.win.Update(func() { a.rows, a.agyBusy = snap, false })
	}()
}

func (a *app) ready() {
	var err error
	a.tray, err = mygo.NewTray(mygo.TrayOptions{Icon: trayIcon(), IconIsTemplate: true, ToolTip: "AI Limit"})
	if err != nil {
		log.Fatal("tray: ", err)
	}
	a.win = mygo.NewWindow(mygo.WindowOptions{
		Title: "AI Limit", Width: view.WinWidth, Height: 440, Hidden: true, Frameless: true,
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
	a.rows = a.sched.Snapshot()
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
	a := &app{claude: cl, grok: gc, agy: ac}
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
		a.win.Update(func() { a.rows = snap })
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
