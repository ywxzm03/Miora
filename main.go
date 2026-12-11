package main

import (
	"log"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func bootstrapView() {
	ui.Column().Style(
		s.Width(s.Fill),
		s.Height(s.Fill),
		s.Align(s.Center),
		s.Justify(s.Center),
	).Children(func() {
		ui.Text("MDX").Style(s.FontSize(26), s.FontWeight(s.Bold))
	})
}

func main() {
	mygo.App.WhenReady(func() {
		mygo.NewWindow(mygo.WindowOptions{
			Title:         "MDX",
			Width:         1120,
			Height:        720,
			MinWidth:      680,
			MinHeight:     460,
			StateKey:      "main",
			TitleBarStyle: mygo.TitleBarHiddenInset,
			Content:       ui.View(bootstrapView),
		})
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
