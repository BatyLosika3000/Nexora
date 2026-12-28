package main

import (
	"github.com/lxn/walk"
	. "github.com/lxn/walk/declarative"
	"github.com/lxn/win"
)

type bridgePages struct {
	pages    [3]*walk.Composite
	buttons  [3]*walk.CustomWidget
	selected int
}

func (n *bridgePages) SetCurrentIndex(i int) {
	if i < 0 || i >= len(n.pages) || n.pages[i] == nil {
		return
	}
	n.selected = i
	for j, pg := range n.pages {
		if pg != nil && j != i {
			pg.SetVisible(false)
		}
	}
	n.pages[i].SetVisible(true)
	for _, w := range n.buttons {
		if w != nil {
			w.Invalidate()
		}
	}
}

func (n *bridgePages) nav(i int, icon, text string) Widget {
	choose := func() { n.SetCurrentIndex(i) }
	return CustomWidget{
		AssignTo: &n.buttons[i], Name: text, ToolTipText: text, Style: win.WS_TABSTOP,
		MinSize: Size{Width: 192, Height: 48}, MaxSize: Size{Height: 48}, PaintMode: PaintBuffered, InvalidatesOnResize: true,
		OnMouseDown: func(x, y int, b walk.MouseButton) {
			if b == walk.LeftButton {
				n.buttons[i].SetFocus()
				choose()
			}
		},
		OnKeyDown: func(k walk.Key) {
			if k == walk.KeyReturn || k == walk.KeySpace {
				choose()
			}
		},
		Paint: func(c *walk.Canvas, _ walk.Rectangle) error {
			w := n.buttons[i]
			if w == nil {
				return nil
			}
			bounds := w.ClientBounds()
			bg, e := walk.NewSolidColorBrush(mdColor(mdBase))
			if e != nil {
				return e
			}
			defer bg.Dispose()
			c.FillRectangle(bg, bounds)
			color := mdColor(mdMuted)
			hot := mdSkins[w.Handle()] != nil && mdSkins[w.Handle()].hover
			if n.selected == i || w.Focused() || hot {
				shade := mdColor(mdRaised)
				color = mdColor(mdText)
				if n.selected == i {
					shade = mdColor(mdSelected)
					color = mdColor(mdOnSelected)
				}
				b, e := walk.NewSolidColorBrush(shade)
				if e != nil {
					return e
				}
				defer b.Dispose()
				c.FillRoundedRectangle(b, bounds, walk.Size{Width: 40, Height: 40})
			}
			f, e := walk.NewFont("Segoe MDL2 Assets", 13, 0)
			if e != nil {
				return e
			}
			defer f.Dispose()
			format := walk.TextSingleLine | walk.TextVCenter
			c.DrawText(icon, f, color, walk.Rectangle{Width: 46, Height: bounds.Height}, format|walk.TextCenter)
			return c.DrawText(text, w.Font(), color, walk.Rectangle{X: 46, Width: bounds.Width - 48, Height: bounds.Height}, format)
		}}
}
