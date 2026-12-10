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
	maxBuffer    = bufferRunes * 8
	maxBackspace = 64
	maxEcho      = 40
)

type PostFunc func(t protocol.MessageType, payload any)

type Keyboard struct {
	th      *material.Theme
	post    PostFunc
	editor  widget.Editor
	fresh   string
	buffer  string
	echo    []rune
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
		th:    th,
		post:  post,
		fresh: strings.Repeat(string(sentinel), bufferRunes),
	}
	k.editor.SingleLine = true
	k.editor.Submit = true
	k.editor.InputHint = key.HintPassword
	k.reset()
	return k
}

func (k *Keyboard) reset() {
	k.buffer = k.fresh
	k.editor.SetText(k.fresh)
	n := len([]rune(k.fresh))
	k.editor.SetCaret(n, n)
}

func (k *Keyboard) Toggle(gtx layout.Context) {
	k.visible = !k.visible
	if k.visible {
		k.reset()
		k.echo = nil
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
		k.addEcho(r)
		return
	}
	k.post(protocol.TypeKey, protocol.Key{
		Key:       string(r),
		Action:    protocol.KeyPress,
		Modifiers: mods,
	})
	k.clearModifiers()
}

func (k *Keyboard) addEcho(r rune) {
	k.echo = append(k.echo, r)
	if len(k.echo) > maxEcho {
		k.echo = k.echo[len(k.echo)-maxEcho:]
	}
}

func (k *Keyboard) dropEcho() {
	if len(k.echo) > 0 {
		k.echo = k.echo[:len(k.echo)-1]
	}
}

func (k *Keyboard) sync() {
	text := k.editor.Text()
	if text == k.buffer {
		return
	}

	current := []rune(text)
	old := []rune(k.buffer)

	prefix := 0
	for prefix < len(old) && prefix < len(current) && old[prefix] == current[prefix] {
		prefix++
	}

	removed := min(len(old)-prefix, maxBackspace)
	for i := 0; i < removed; i++ {
		k.press("backspace")
		k.dropEcho()
	}
	for _, r := range current[prefix:] {
		if r != sentinel {
			k.typed(r)
		}
	}

	k.buffer = text
	if n := len(current); n < bufferRunes/2 || n > maxBuffer {
		k.reset()
	}
}

func (k *Keyboard) echoText() string {
	if len(k.echo) == 0 {
		return "Typing goes to your PC"
	}
	return string(k.echo)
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
			k.echo = nil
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
					layout.Flexed(1, k.echoBox),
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
			layout.Rigid(layout.Spacer{Height: unit.Dp(4)}.Layout),
			layout.Rigid(k.inputBox),
		)
	})
}

func (k *Keyboard) echoBox(gtx layout.Context) layout.Dimensions {
	border := widget.Border{
		Color:        color.NRGBA{R: 120, G: 120, B: 120, A: 255},
		CornerRadius: unit.Dp(4),
		Width:        unit.Dp(1),
	}
	return border.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.UniformInset(unit.Dp(8)).Layout(gtx, material.Body1(k.th, k.echoText()).Layout)
	})
}

func (k *Keyboard) inputBox(gtx layout.Context) layout.Dimensions {
	border := widget.Border{
		Color:        color.NRGBA{R: 200, G: 200, B: 200, A: 255},
		CornerRadius: unit.Dp(4),
		Width:        unit.Dp(1),
	}
	return border.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.UniformInset(unit.Dp(4)).Layout(gtx, material.Editor(k.th, &k.editor, "").Layout)
	})
}