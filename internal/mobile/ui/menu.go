package ui

import (
	"image"
	"strings"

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
	pageServer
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

	serverItem widget.Clickable
	server     widget.Editor
	saveBtn    widget.Clickable
	resetBtn   widget.Clickable
	serverList widget.List
	serverNote string
	get        func() string
	apply      func(string) (string, error)
}

func NewMenu(th *material.Theme) *Menu {
	m := &Menu{th: th}
	m.list.Axis = layout.Vertical
	m.serverList.Axis = layout.Vertical
	m.server.SingleLine = true
	m.server.InputHint = key.HintURL
	return m
}

func (m *Menu) SetServerHandlers(get func() string, apply func(string) (string, error)) {
	m.get = get
	m.apply = apply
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
	if m.serverItem.Clicked(gtx) {
		m.showServer(gtx)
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
		layout.Rigid(m.item(&m.serverItem, "Server")),
		layout.Rigid(m.divider),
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

func (m *Menu) showServer(gtx layout.Context) {
	m.page = pageServer
	m.open = false
	m.serverNote = ""
	if m.get != nil {
		m.server.SetText(m.get())
	}
	gtx.Execute(op.InvalidateCmd{})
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

	title := "Server"
	body := m.serverBody
	if m.page != pageServer {
		doc := privacyDocument
		if m.page == pageTerms {
			doc = termsDocument
		}
		title = doc.Title
		body = func(gtx layout.Context) layout.Dimensions {
			return m.documentBody(gtx, doc)
		}
	}

	layout.UniformInset(unit.Dp(16)).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(secondaryButton(m.th, &m.back, "Back").Layout),
					layout.Rigid(layout.Spacer{Width: unit.Dp(14)}.Layout),
					layout.Flexed(1, material.H6(m.th, title).Layout),
				)
			}),
			gap(12),
			layout.Flexed(1, body),
		)
	})
	return layout.Dimensions{Size: gtx.Constraints.Max}, true
}

func (m *Menu) documentBody(gtx layout.Context, doc document) layout.Dimensions {
	updated := material.Caption(m.th, doc.Updated)
	updated.Color = colorMuted

	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(updated.Layout),
		gap(10),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return material.List(m.th, &m.list).Layout(gtx, len(doc.Sections), func(gtx layout.Context, i int) layout.Dimensions {
				return m.sectionView(gtx, doc.Sections[i])
			})
		}),
	)
}

func (m *Menu) applyServer(input string) {
	if m.apply == nil {
		return
	}
	effective, err := m.apply(input)
	if err != nil {
		m.serverNote = err.Error()
		return
	}
	m.server.SetText(effective)
	m.serverNote = "Saved. Sign in again to use this server."
}

func (m *Menu) serverBody(gtx layout.Context) layout.Dimensions {
	if m.saveBtn.Clicked(gtx) {
		m.applyServer(strings.TrimSpace(m.server.Text()))
	}
	if m.resetBtn.Clicked(gtx) {
		m.applyServer("")
	}

	intro := material.Body2(m.th, "Konnect connects to this relay server. Change it only if you run your own server, for example on your home network or in the cloud. Changing it signs you out of the saved PC.")
	intro.Color = colorMuted
	note := material.Body2(m.th, m.serverNote)

	return material.List(m.th, &m.serverList).Layout(gtx, 1, func(gtx layout.Context, _ int) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(intro.Layout),
			gap(16),
			layout.Rigid(caption(m.th, "SERVER ADDRESS")),
			gap(8),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return styledEditor(gtx, m.th, &m.server, "https://your-server.example.com")
			}),
			gap(16),
			layout.Rigid(fill(primaryButton(m.th, &m.saveBtn, "Save").Layout)),
			gap(10),
			layout.Rigid(fill(secondaryButton(m.th, &m.resetBtn, "Reset to default").Layout)),
			gap(16),
			layout.Rigid(note.Layout),
			gap(16),
			layout.Rigid(caption(m.th, "Examples: https://my-server.onrender.com or 192.168.1.10:8080")),
		)
	})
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