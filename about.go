package main

import (
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Override for release builds with -ldflags "-X main.version=v1.0.0".
var version = "dev"

func appVersion() string {
	if version != "dev" {
		return version
	}
	if packaged := mygo.App.Version(); packaged != "" {
		return packaged
	}
	return version
}

func (a *app) drawAbout() {
	const projectURL = "https://github.com/zc310/text-viewer"
	ui.Dialog(a.showAbout, func(panel ui.Element) {
		panel.Label(tr("aboutTitle")).Style(s.Width(520), s.Gap(16))
		ui.ScrollView().Style(s.Shrink(1), s.Gap(12)).Children(func() {
			ui.Image(aboutIcon()).Style(s.Width(64), s.Height(64), s.AlignSelf(s.Center))
			ui.Text("Text Viewer").Style(s.FontSize(22), s.FontWeight(s.Bold))
			ui.Text(tr("version", "version", appVersion())).Style(s.TextColor(s.Palette.TextMuted))
			ui.Text(tr("aboutDescription"))
			ui.Divider()
			ui.Text(tr("projectURL"))
			ui.Link(projectURL, projectURL)
			ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
				ui.Text(tr("desktopUI"))
				ui.Link("MyGo", "https://github.com/egoist/mygo")
			})
			ui.Text(tr("license"))
		})
		ui.Row().Style(s.Width(s.Fill), s.Justify(s.End)).Children(func() {
			ui.Button(tr("close")).OnClick(func() { a.showAbout.Set(false) })
		})
	})
}
