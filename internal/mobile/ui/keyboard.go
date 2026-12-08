package ui

import (
	"image/color"
	"strings"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"github.com/Moen-nganga/konnect/internal/protocol"
)

const (
	sentinel     = '\u200b'
	bufferRunes  = 24
	maxBackspace = 64
)

type PostFunc func(t protocol.MessageType, payload any)

type Keyboard struct {
	th      *material.Theme
	post    PostFunc
	editor  widget.Editor
	buffer  string
	visible bool
	done    widget.Clickable
	esc     widget.Clickable
	tab     widget.Clickable
	ctrl    widget.Bool
	alt     widget.Bool
	win     widget.Bool
}

func NewKeyboard(th *material.Theme, post PostFunc) *Keyboard {
	k := &Keyboard{
		th:     th,
		post:   post,
		buffer: strings.Repeat(string(sentinel), bufferRunes),
	}
	k.editor.SingleLine = true
	k.editor.Submit = true
	k.editor.InputHint = key.HintPassword
	k.reset()
	return k
}

func (k *Keyboard) reset() {
	k.editor.SetText(k.buffer)
	n := len([]rune(k.buffer))
	k.editor.SetCaret(n, n)
}

func (k *Keyboard) Toggle(gtx layout.Context) {
	k.visible = !k.visible
	if k.visible {
		k.reset()
		gtx.Execute(key.FocusCmd{Tag: &k.editor})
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

func (k *Keyboard) sync() {
	if k.editor.Text() == k.buffer {
		return
	}

	current := []rune(k.editor.Text())
	old := []rune(k.buffer)

	prefix := 0
	for prefix < len(old) && prefix < len(current) && old[prefix] == current[prefix] {
		prefix++
	}

	removed := min(len(old)-prefix, maxBackspace)
	for i := 0; i < removed; i++ {
		k.press("backspace")
	}
	for _, r := range current[prefix:] {
		if r != sentinel {
			k.typed(r)
		}
	}
	k.reset()
}

func (k *Keyboard) Layout(gtx layout.Context) layout.Dimensions {
	if !k.visible {
		return layout.Dimensions{}
	}

	for {
		ev, ok := k.editor.Update(gtx)
		if !ok {
			break
		}
		if _, submitted := ev.(widget.SubmitEvent); submitted {
			k.press("enter")
		}
	}
	k.sync()

	if k.done.Clicked(gtx) {
		k.Toggle(gtx)
		return layout.Dimensions{}
	}
	if k.esc.Clicked(gtx) {
		k.press("esc")
	}
	if k.tab.Clicked(gtx) {
		k.press("tab")
	}

	gap := layout.Spacer{Width: unit.Dp(6)}.Layout

	return layout.UniformInset(unit.Dp(4)).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Flexed(1, k.inputBox),
					layout.Rigid(gap),
					layout.Rigid(material.Button(k.th, &k.done, "Done").Layout),
				)
			}),
			layout.Rigid(layout.Spacer{Height: unit.Dp(4)}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(material.Button(k.th, &k.esc, "Esc").Layout),
					layout.Rigid(gap),
					layout.Rigid(material.Button(k.th, &k.tab, "Tab").Layout),
					layout.Rigid(gap),
					layout.Rigid(material.CheckBox(k.th, &k.ctrl, "Ctrl").Layout),
					layout.Rigid(material.CheckBox(k.th, &k.alt, "Alt").Layout),
					layout.Rigid(material.CheckBox(k.th, &k.win, "Win").Layout),
				)
			}),
		)
	})
}

func (k *Keyboard) inputBox(gtx layout.Context) layout.Dimensions {
	border := widget.Border{
		Color:        color.NRGBA{R: 120, G: 120, B: 120, A: 255},
		CornerRadius: unit.Dp(4),
		Width:        unit.Dp(1),
	}
	return border.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.UniformInset(unit.Dp(8)).Layout(gtx, material.Editor(k.th, &k.editor, "Typing goes to your PC").Layout)
	})
}