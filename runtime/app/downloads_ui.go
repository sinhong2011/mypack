//go:build !mypack_lite

package app

import (
	"path/filepath"
	"sync"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type dlNoticeUI struct {
	mu  sync.Mutex
	sig *ui.Signal[*dlNotice]
}

func (a *App) dlNoticeSignal() *ui.Signal[*dlNotice] {
	a.dlUI.mu.Lock()
	defer a.dlUI.mu.Unlock()
	if a.dlUI.sig == nil {
		a.mu.Lock()
		cur := a.dlNotice
		a.mu.Unlock()
		a.dlUI.sig = ui.NewSignal(cur)
	}
	return a.dlUI.sig
}

func (a *App) syncDownloadNotice(n *dlNotice) {
	mygo.RunOnMain(func() {
		a.dlNoticeSignal().Set(n)
	})
}

func (a *App) setDownloadNotice(n *dlNotice) {
	a.dlNoticeSignal().Set(n)
}

// drawDownloadNotice is a pill over the page after a download ends: the
// file name, Show (Finder / Explorer / the file manager), and Dismiss.
func (a *App) drawDownloadNotice() {
	notice := a.dlNoticeSignal()
	ui.DynamicOn(notice.Get, func(n *dlNotice) {
		if n == nil {
			return
		}
		failed := n.err != ""
		ui.Row().Key("dl-notice").Style(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Bottom(16), s.Justify(s.Center)).PassThrough(true).Children(func() {
			bar := ui.Row().Style(s.Gap(10), s.Padding(10, 14), s.Radius(12), s.Align(s.Center), s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.MaxWidth(460))
			bar.Children(func() {
				ui.Column().Style(s.Gap(2), s.MinWidth(0), s.Grow(1)).Children(func() {
					title := "Downloaded " + filepath.Base(n.path)
					if failed {
						title = "Download failed"
					}
					col := s.Palette.Text
					if failed {
						col = s.Palette.Danger
					}
					ui.Text(title).Style(s.FontWeight(s.Bold), s.TextColor(col), s.SingleLine(true))
					sub := n.path
					if failed {
						sub = n.err
					}
					if sub != "" {
						ui.Text(sub).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
					}
				})
				if !failed && n.path != "" {
					path := n.path
					id := n.id
					ui.PrimaryButton("Show").OnClick(func() {
						go mygo.Shell.ShowItemInFolder(path)
						a.clearDownloadNotice(id)
					})
				}
				id := n.id
				ui.Button("Dismiss").OnClick(func() {
					a.clearDownloadNotice(id)
				})
			})
		})
	})
}
