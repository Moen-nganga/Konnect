package ui

import (
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"github.com/Moen-nganga/konnect/internal/protocol"
)

type PostFunc func(t protocol.MessageType, payload any)

var keyNames = map[key.Name]string{
	key.NameReturn:         "enter",
	key.NameEnter:          "enter",
	key.NameDeleteBackward: "backspace",
	key.NameDeleteForward:  "delete",
	key.NameTab:            "tab",
	key.NameEscape:         "esc",
	key.NameUpArrow:        "up",
	key.NameDownArrow:      "down",
	key.NameLeftArrow:      "left",
	key.NameRightArrow:     "right",
	key.NameHome:           "home",
	key.NameEnd:            "end",
	key.NamePageUp:         "pageup",
	key.NamePageDown:       "pagedown",
}

type Keyboard struct {
	th      *material.Theme
	post    PostFunc
	tag     int
	filters []event.Filter
	visible bool
	esc     widget.Clickable
	tab     widget.Clickable
	ctrl    widget.Bool
	alt     widget.Bool
	win     widget.Bool
}

func NewKeyboard(th *material.Theme, post PostFunc) *Keyboard {
	k := &Keyboard{th: th, post: post}
	k.filters = append(k.filters, key.FocusFilter{Target: &k.tag})
	for name := range keyNames {
		k.filters = append(k.filters, key.Filter{Focus: &k.tag, Name: name})
	}
	return k
}

func (k *Keyboard) Toggle(gtx layout.Context) {
	k.visible = !k.visible
	if k.visible {
		gtx.Execute(key.FocusCmd{Tag: &k.tag})
		gtx.Execute(key.SoftKeyboardCmd{Show: true})
		return
	}
	gtx.Execute(key.FocusCmd{Tag: nil})
	gtx.Execute(key.SoftKeyboardCmd{Show: false})
	k.clearModifiers()
}

func (k *Keyboard) modifiers() []protocol.Modifier {
	var mods []protocol.Modifier
	if k.ctrl.Value {
		mods = append(mods, protocol.ModCtrl)
	}
	if k.alt.Value {
		mods = append(mods, protocol.ModAlt)
	}
	if k.win.Value {
		mods = append(mods, protocol.ModMeta)
	}
	return mods
}

func (k *Keyboard) clearModifiers() {
	k.ctrl.Value = false
	k.alt.Value = false
	k.win.Value = false
}

func (k *Keyboard) press(name string) {
	k.post(protocol.TypeKey, protocol.Key{
		Key:       name,
		Action:    protocol.KeyPress,
		Modifiers: k.modifiers(),
	})
	k.clearModifiers()
}

func (k *Keyboard) typed(r rune) {
	mods := k.modifiers()
	if len(mods) == 0 {
		k.post(protocol.TypeText, protocol.Text{Text: string(r)})
		return
	}
	k.post(protocol.TypeKey, protocol.Key{
		Key:       string(r),
		Action:    protocol.KeyPress,
		Modifiers: mods,
	})
	k.clearModifiers()
}

func (k *Keyboard) Layout(gtx layout.Context) layout.Dimensions {
	if !k.visible {
		return layout.Dimensions{}
	}

	event.Op(gtx.Ops, &k.tag)
	key.InputHintOp{Tag: &k.tag, Hint: key.HintAny}.Add(gtx.Ops)

	for {
		ev, ok := gtx.Event(k.filters...)
		if !ok {
			break
		}
		switch e := ev.(type) {
		case key.EditEvent:
			for _, r := range e.Text {
				k.typed(r)
			}
		case key.Event:
			if e.State != key.Press {
				continue
			}
			if name, ok := keyNames[e.Name]; ok {
				k.press(name)
			}
		}
	}

	if k.esc.Clicked(gtx) {
		k.press("esc")
	}
	if k.tab.Clicked(gtx) {
		k.press("tab")
	}

	return layout.UniformInset(unit.Dp(4)).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(material.Button(k.th, &k.esc, "Esc").Layout),
			layout.Rigid(layout.Spacer{Width: unit.Dp(6)}.Layout),
			layout.Rigid(material.Button(k.th, &k.tab, "Tab").Layout),
			layout.Rigid(layout.Spacer{Width: unit.Dp(6)}.Layout),
			layout.Rigid(material.CheckBox(k.th, &k.ctrl, "Ctrl").Layout),
			layout.Rigid(material.CheckBox(k.th, &k.alt, "Alt").Layout),
			layout.Rigid(material.CheckBox(k.th, &k.win, "Win").Layout),
		)
	})
}