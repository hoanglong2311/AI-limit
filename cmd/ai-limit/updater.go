package main

import (
	"context"
	"errors"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/hoanglong2311/AI-limit/internal/update"
	"github.com/hoanglong2311/AI-limit/internal/view"
)

// updater holds the update state; signals are read and written on the UI
// thread (via win.Update), the network work runs in goroutines.
type updater struct {
	checker update.Checker
	rel     *ui.Signal[*update.Release]
	busy    *ui.Signal[bool]
	poller  *update.Poller // startup, every 3 hours, and on Làm mới
	err     *ui.Signal[string]
}

func newUpdater() updater {
	return updater{
		rel:  ui.NewSignal[*update.Release](nil),
		busy: ui.NewSignal(false),
		err:  ui.NewSignal(""),
	}
}

// checkOnce asks GitHub for a newer release; offline and rate-limit
// failures (update.ErrQuiet) stay quiet.
func (a *app) checkOnce(ctx context.Context) {
	cctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	r, newer, err := a.upd.checker.Latest(cctx, update.Current)
	cancel()
	switch {
	case err != nil && !errors.Is(err, update.ErrQuiet):
		log.Print("update: ", err)
	case err == nil && newer:
		rel := r
		a.win.Update(func() { a.upd.rel.Set(&rel) })
	}
}

func downloadDir() string {
	if h, err := os.UserHomeDir(); err == nil {
		return filepath.Join(h, "Downloads")
	}
	return os.TempDir()
}

func (a *app) startUpdate() {
	rel := a.upd.rel.Peek()
	if a.upd.busy.Peek() || rel == nil {
		return
	}
	r := *rel
	a.upd.busy.Set(true)
	a.upd.err.Set("")
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
		defer cancel()
		p, err := a.upd.checker.Download(ctx, r, downloadDir())
		if err != nil {
			a.win.Update(func() {
				a.upd.busy.Set(false)
				a.upd.err.Set("Cập nhật lỗi: " + err.Error())
			})
			return
		}
		if err := selfUpdate(ctx, p, r.Version); err != nil {
			// Old app untouched: fall back to the manual install.
			msg := "Không tự cập nhật được: " + err.Error() + "."
			if exec.Command("/usr/bin/open", p).Run() == nil {
				msg += " Đã mở file dmg, kéo AI-limit vào Applications để cài."
			}
			a.win.Update(func() {
				a.upd.busy.Set(false)
				a.upd.err.Set(msg)
			})
			return
		}
		a.win.Update(a.quitForUpdate)
	}()
}

// updateButton is a compact button in the footer row, left of Thoát, only
// when a newer release exists.
func (a *app) updateButton() {
	ui.Show(func() bool { return a.upd.rel.Get() != nil }, func() {
		ui.Button(func() string {
			if a.upd.busy.Get() {
				return "Đang cập nhật…"
			}
			if r := a.upd.rel.Get(); r != nil {
				return view.UpdateLabel(r.Tag)
			}
			return ""
		}).Style(s.FontSize(view.SmallSize), s.TextColor(s.Palette.Accent)).
			Disabled(a.upd.busy).OnClick(a.startUpdate)
	})
}

// updateError is shown under the footer after a failed update.
func (a *app) updateError() {
	ui.Show(func() bool { return a.upd.err.Get() != "" }, func() {
		ui.Text(a.upd.err).Style(s.FontSize(view.SmallSize), s.TextColor(s.Palette.Danger))
	})
}
