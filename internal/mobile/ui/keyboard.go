package ui

import (
	"image/color"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/driver/mobile"
	"fyne.io/fyne/v2/widget"

	"github.com/Moen-nganga/konnect/internal/protocol"
)

type PostFunc func(t protocol.MessageType, payload any)

var keyNames = map[fyne.KeyName]string{
	fyne.KeyReturn:    "enter",
	fyne.KeyEnter:     "enter",
	fyne.KeyBackspace: "backspace",
	fyne.KeyTab:       "tab",
	fyne.KeyEscape:    "esc",
	fyne.KeyDelete:    "delete",
	fyne.KeyUp:        "up",
	fyne.KeyDown:      "down",
	fyne.KeyLeft:      "left",
	fyne.KeyRight:     "right",
	fyne.KeyHome:      "home",
	fyne.KeyEnd:       "end",
	fyne.KeyPageUp:    "pageup",
	fyne.KeyPageDown:  "pagedown",
}

type Keyboard struct {
	cv      fyne.Canvas
	post    PostFunc
	catcher *keyCatcher
	bar     *fyne.Container
	ctrl    *widget.Check
	alt     *widget.Check
	win     *widget.Check
	visible bool
}

func NewKeyboard(cv fyne.Canvas, post PostFunc) *Keyboard {
	k := &Keyboard{cv: cv, post: post}
	k.catcher = newKeyCatcher(k)
	k.ctrl = widget.NewCheck("Ctrl", nil)
	k.alt = widget.NewCheck("Alt", nil)
	k.win = widget.NewCheck("Win", nil)

	esc := widget.NewButton("Esc", func() { k.press("esc") })
	tab := widget.NewButton("Tab", func() { k.press("tab") })

	k.bar = container.NewHBox(k.catcher, esc, tab, k.ctrl, k.alt, k.win)
	k.bar.Hide()
	return k
}

func (k *Keyboard) Bar() fyne.CanvasObject {
	return k.bar
}

func (k *Keyboard) Toggle() {
	if k.visible {
		k.Hide()
		return
	}
	k.Show()
}

func (k *Keyboard) Show() {
	k.visible = true
	k.bar.Show()
	k.cv.Focus(k.catcher)
}

func (k *Keyboard) Hide() {
	k.visible = false
	k.bar.Hide()
	k.cv.Unfocus()
	k.clearModifiers()
}

func (k *Keyboard) modifiers() []protocol.Modifier {
	var mods []protocol.Modifier
	if k.ctrl.Checked {
		mods = append(mods, protocol.ModCtrl)
	}
	if k.alt.Checked {
		mods = append(mods, protocol.ModAlt)
	}
	if k.win.Checked {
		mods = append(mods, protocol.ModMeta)
	}
	return mods
}

func (k *Keyboard) clearModifiers() {
	k.ctrl.SetChecked(false)
	k.alt.SetChecked(false)
	k.win.SetChecked(false)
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

type keyCatcher struct {
	widget.BaseWidget
	owner *Keyboard
}

func newKeyCatcher(owner *Keyboard) *keyCatcher {
	c := &keyCatcher{owner: owner}
	c.ExtendBaseWidget(c)
	return c
}

func (c *keyCatcher) CreateRenderer() fyne.WidgetRenderer {
	return widget.NewSimpleRenderer(canvas.NewRectangle(color.Transparent))
}

func (c *keyCatcher) FocusGained() {}

func (c *keyCatcher) FocusLost() {}

func (c *keyCatcher) TypedRune(r rune) {
	c.owner.typed(r)
}

func (c *keyCatcher) TypedKey(ev *fyne.KeyEvent) {
	if name, ok := keyNames[ev.Name]; ok {
		c.owner.press(name)
	}
}

func (c *keyCatcher) Keyboard() mobile.KeyboardType {
	return mobile.DefaultKeyboard
}