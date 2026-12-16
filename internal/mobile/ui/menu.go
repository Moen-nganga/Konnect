package ui

import (
	"image"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
)

type legalPage int

const (
	pageNone legalPage = iota
	pagePrivacy
	pageTerms
)

type Menu struct {
	th      *material.Theme
	open    bool
	page    legalPage
	toggle  widget.Clickable
	scrim   widget.Clickable
	privacy widget.Clickable
	terms   widget.Clickable
	back    widget.Clickable
	list    widget.List
}

func NewMenu(th *material.Theme) *Menu {
	m := &Menu{th: th}
	m.list.Axis = layout.Vertical
	return m
}

func (m *Menu) handleBack(gtx layout.Context) {
	if !m.open && m.page == pageNone {
		return
	}
	for {
		ev, ok := gtx.Event(key.Filter{Name: key.NameBack})
		if !ok {
			return
		}
		if ke, ok := ev.(key.Event); ok && ke.State == key.Press {
			if m.page != pageNone {
				m.page = pageNone
			} else {
				m.open = false
			}
		}
	}
}

func (m *Menu) Button(gtx layout.Context) layout.Dimensions {
	if m.toggle.Clicked(gtx) {
		m.open = !m.open
		gtx.Execute(op.InvalidateCmd{})
	}
	return m.toggle.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		side := gtx.Dp(unit.Dp(44))
		lineW := gtx.Dp(unit.Dp(22))
		lineH := max(gtx.Dp(unit.Dp(2.5)), 2)
		spacing := gtx.Dp(unit.Dp(5))

		x := (side - lineW) / 2
		total := 3*lineH + 2*spacing
		y0 := (side - total) / 2

		for i := 0; i < 3; i++ {
			y := y0 + i*(lineH+spacing)
			rect := image.Rect(x, y, x+lineW, y+lineH)
			paint.FillShape(gtx.Ops, colorText, clip.UniformRRect(rect, lineH/2).Op(gtx.Ops))
		}
		return layout.Dimensions{Size: image.Pt(side, side)}
	})
}

func (m *Menu) LayoutDrawer(gtx layout.Context) {
	if !m.open {
		return
	}

	if m.scrim.Clicked(gtx) {
		m.open = false
		gtx.Execute(op.InvalidateCmd{})
		return
	}
	if m.privacy.Clicked(gtx) {
		m.show(gtx, pagePrivacy)
		return
	}
	if m.terms.Clicked(gtx) {
		m.show(gtx, pageTerms)
		return
	}

	size := gtx.Constraints.Max
	panelW := min(gtx.Dp(unit.Dp(300)), size.X*85/100)

	offset := op.Offset(image.Pt(panelW, 0)).Push(gtx.Ops)
	scrimGtx := gtx
	scrimGtx.Constraints = layout.Exact(image.Pt(size.X-panelW, size.Y))
	m.scrim.Layout(scrimGtx, func(gtx layout.Context) layout.Dimensions {
		paint.FillShape(gtx.Ops, colorScrim, clip.Rect{Max: gtx.Constraints.Max}.Op())
		return layout.Dimensions{Size: gtx.Constraints.Max}
	})
	offset.Pop()

	panelGtx := gtx
	panelGtx.Constraints = layout.Exact(image.Pt(panelW, size.Y))
	paint.FillShape(gtx.Ops, colorSurface, clip.Rect{Max: image.Pt(panelW, size.Y)}.Op())
	paint.FillShape(gtx.Ops, colorBorder, clip.Rect{Min: image.Pt(panelW-1, 0), Max: image.Pt(panelW, size.Y)}.Op())

	layout.UniformInset(unit.Dp(20)).Layout(panelGtx, m.drawerContent)
}

func (m *Menu) show(gtx layout.Context, page legalPage) {
	m.page = page
	m.open = false
	m.list.Position = layout.Position{}
	gtx.Execute(op.InvalidateCmd{})
}

func (m *Menu) drawerContent(gtx layout.Context) layout.Dimensions {
	title := material.H5(m.th, "Konnect")
	subtitle := material.Body2(m.th, "Control your PC from anywhere")
	subtitle.Color = colorMuted

	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(title.Layout),
		layout.Rigid(subtitle.Layout),
		gap(28),
		layout.Rigid(m.item(&m.privacy, "Privacy Policy")),
		layout.Rigid(m.divider),
		layout.Rigid(m.item(&m.terms, "Terms of Use")),
		layout.Rigid(m.divider),
	)
}

func (m *Menu) item(c *widget.Clickable, text string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return c.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return layout.Inset{Top: unit.Dp(16), Bottom: unit.Dp(16)}.Layout(gtx, material.Body1(m.th, text).Layout)
		})
	}
}

func (m *Menu) divider(gtx layout.Context) layout.Dimensions {
	size := image.Pt(gtx.Constraints.Max.X, max(gtx.Dp(unit.Dp(1)), 1))
	paint.FillShape(gtx.Ops, colorBorder, clip.Rect{Max: size}.Op())
	return layout.Dimensions{Size: size}
}

func (m *Menu) LayoutPage(gtx layout.Context) (layout.Dimensions, bool) {
	if m.page == pageNone {
		return layout.Dimensions{}, false
	}
	if m.back.Clicked(gtx) {
		m.page = pageNone
		gtx.Execute(op.InvalidateCmd{})
		return layout.Dimensions{}, false
	}

	doc := privacyDocument
	if m.page == pageTerms {
		doc = termsDocument
	}

	updated := material.Caption(m.th, doc.Updated)
	updated.Color = colorMuted

	layout.UniformInset(unit.Dp(16)).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(secondaryButton(m.th, &m.back, "Back").Layout),
					layout.Rigid(layout.Spacer{Width: unit.Dp(14)}.Layout),
					layout.Flexed(1, material.H6(m.th, doc.Title).Layout),
				)
			}),
			gap(10),
			layout.Rigid(updated.Layout),
			gap(10),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return material.List(m.th, &m.list).Layout(gtx, len(doc.Sections), func(gtx layout.Context, i int) layout.Dimensions {
					return m.sectionView(gtx, doc.Sections[i])
				})
			}),
		)
	})
	return layout.Dimensions{Size: gtx.Constraints.Max}, true
}

func (m *Menu) sectionView(gtx layout.Context, s section) layout.Dimensions {
	heading := material.Subtitle1(m.th, s.Heading)
	body := material.Body2(m.th, s.Body)
	body.Color = colorMuted

	return layout.Inset{Bottom: unit.Dp(18)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(heading.Layout),
			gap(6),
			layout.Rigid(body.Layout),
		)
	})
}