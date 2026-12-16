package ui

import (
	"image"
	"image/color"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
)

var (
	colorBg       = color.NRGBA{R: 0, G: 0, B: 0, A: 255}
	colorSurface  = color.NRGBA{R: 20, G: 20, B: 23, A: 255}
	colorSurface2 = color.NRGBA{R: 39, G: 39, B: 45, A: 255}
	colorBorder   = color.NRGBA{R: 63, G: 63, B: 72, A: 255}
	colorText     = color.NRGBA{R: 244, G: 244, B: 245, A: 255}
	colorMuted    = color.NRGBA{R: 161, G: 161, B: 170, A: 255}
	colorAccent   = color.NRGBA{R: 59, G: 130, B: 246, A: 255}
	colorDanger   = color.NRGBA{R: 220, G: 60, B: 60, A: 255}
	colorWhite    = color.NRGBA{R: 255, G: 255, B: 255, A: 255}
	colorScrim    = color.NRGBA{R: 0, G: 0, B: 0, A: 170}
)

func NewTheme() *material.Theme {
	th := material.NewTheme()
	th.Palette = material.Palette{
		Bg:         colorBg,
		Fg:         colorText,
		ContrastBg: colorAccent,
		ContrastFg: colorWhite,
	}
	return th
}

func FillBackground(gtx layout.Context) {
	paint.FillShape(gtx.Ops, colorBg, clip.Rect{Max: gtx.Constraints.Max}.Op())
}

func panel(gtx layout.Context, fill, border color.NRGBA, radius, width unit.Dp, inner layout.Widget) layout.Dimensions {
	macro := op.Record(gtx.Ops)
	dims := inner(gtx)
	call := macro.Stop()

	rect := image.Rectangle{Max: dims.Size}
	rr := gtx.Dp(radius)

	paint.FillShape(gtx.Ops, fill, clip.UniformRRect(rect, rr).Op(gtx.Ops))
	call.Add(gtx.Ops)
	paint.FillShape(gtx.Ops, border, clip.Stroke{
		Path:  clip.UniformRRect(rect, rr).Path(gtx.Ops),
		Width: float32(gtx.Dp(width)),
	}.Op())
	return dims
}

func styledEditor(gtx layout.Context, th *material.Theme, ed *widget.Editor, hint string) layout.Dimensions {
	border := colorBorder
	if gtx.Focused(ed) {
		border = colorAccent
	}
	gtx.Constraints.Min.X = gtx.Constraints.Max.X

	return panel(gtx, colorSurface2, border, unit.Dp(12), unit.Dp(1.5), func(gtx layout.Context) layout.Dimensions {
		inset := layout.Inset{
			Top:    unit.Dp(13),
			Bottom: unit.Dp(13),
			Left:   unit.Dp(16),
			Right:  unit.Dp(16),
		}
		return inset.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			e := material.Editor(th, ed, hint)
			e.HintColor = colorMuted
			return e.Layout(gtx)
		})
	})
}

func styledButton(th *material.Theme, c *widget.Clickable, text string, bg, fg color.NRGBA) material.ButtonStyle {
	b := material.Button(th, c, text)
	b.Background = bg
	b.Color = fg
	b.CornerRadius = unit.Dp(12)
	b.Inset = layout.Inset{
		Top:    unit.Dp(13),
		Bottom: unit.Dp(13),
		Left:   unit.Dp(18),
		Right:  unit.Dp(18),
	}
	return b
}

func primaryButton(th *material.Theme, c *widget.Clickable, text string) material.ButtonStyle {
	return styledButton(th, c, text, colorAccent, colorWhite)
}

func secondaryButton(th *material.Theme, c *widget.Clickable, text string) material.ButtonStyle {
	return styledButton(th, c, text, colorSurface2, colorText)
}

func dangerButton(th *material.Theme, c *widget.Clickable, text string) material.ButtonStyle {
	return styledButton(th, c, text, colorDanger, colorWhite)
}

func fill(w layout.Widget) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return w(gtx)
	}
}

func gap(h float32) layout.FlexChild {
	return layout.Rigid(layout.Spacer{Height: unit.Dp(h)}.Layout)
}

func caption(th *material.Theme, text string) layout.Widget {
	l := material.Caption(th, text)
	l.Color = colorMuted
	return l.Layout
}