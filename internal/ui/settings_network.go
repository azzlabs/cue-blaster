package ui

import (
	"bytes"
	"image/png"
	"strconv"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
	qrcode "github.com/skip2/go-qrcode"

	"github.com/azzlabs/cue-blaster/internal/i18n"
	"github.com/azzlabs/cue-blaster/internal/web"
)

// "Network" tab of the settings (see specs/09-network.md#network-tab).
func (s *settingsWindow) network() fyne.CanvasObject {
	w := s.m.web
	enable := s.check(i18n.T("web.enabled"), prefWebEnabled, false, nil)
	httpOn := s.check(i18n.T("web.http"), prefWebHTTP, false, nil)
	volume := s.check(i18n.T("web.volume"), prefWebVolume, true, func(bool) { w.apply() })

	port := widget.NewEntry()
	showPort := func() { port.SetText(strconv.Itoa(s.m.webPort())) }
	showPort()

	// PIN: it can be typed by hand (it stays saved) or regenerated at random.
	pin := widget.NewEntry()
	pin.TextStyle = fyne.TextStyle{Monospace: true}
	pin.SetPlaceHolder(i18n.T("web.pin_placeholder", web.MinPINLength, web.MaxPINLength))
	pin.SetText(s.p.String(prefWebPIN))
	resetPIN := func() { pin.SetText(s.p.String(prefWebPIN)) }
	pin.OnSubmitted = func(text string) {
		text = strings.TrimSpace(text)
		if text == s.p.String(prefWebPIN) {
			resetPIN()
			return
		}
		if !web.ValidPIN(text) {
			resetPIN()
			dialog.ShowInformation(i18n.T("web.pin"), i18n.T("web.pin_invalid", web.MinPINLength, web.MaxPINLength), s.win)
			return
		}
		dialog.ShowConfirm(i18n.T("web.pin_set"), i18n.T("web.pin_regenerate_body"), func(ok bool) {
			if ok {
				w.setPIN(text)
			}
			resetPIN()
		}, s.win)
	}
	regen := widget.NewButtonWithIcon(i18n.T("web.pin_regenerate"), theme.ViewRefreshIcon(), func() {
		dialog.ShowConfirm(i18n.T("web.pin_regenerate"), i18n.T("web.pin_regenerate_body"), func(ok bool) {
			if ok {
				w.regeneratePIN()
				resetPIN()
			}
		}, s.win)
	})

	status := widget.NewLabel("")
	status.Wrapping = fyne.TextWrapWord
	httpWarn := widget.NewLabel(i18n.T("web.http_warning"))
	httpWarn.Wrapping = fyne.TextWrapWord
	httpWarn.Importance = widget.WarningImportance
	urls := widget.NewLabel("")
	urls.Selectable = true
	qr := canvas.NewImageFromResource(nil)
	qr.FillMode = canvas.ImageFillContain
	qr.ScaleMode = canvas.ImageScalePixels
	qr.SetMinSize(fyne.NewSize(180, 180))
	qrBox := container.NewHBox(qr)
	fingerprint := widget.NewLabel("")
	fingerprint.Selectable = true
	fingerprint.Wrapping = fyne.TextWrapBreak
	fingerprint.TextStyle = fyne.TextStyle{Monospace: true}
	fpForm := formItems(fi(i18n.T("web.fingerprint"), fingerprint))
	clients := widget.NewLabel("")
	details := container.NewVBox(
		formItems(fi(i18n.T("web.urls"), urls)),
		qrBox,
		fpForm,
		formItems(fi(i18n.T("web.clients"), clients)),
	)

	lastQR := ""
	show := func() {
		on := s.p.BoolWithFallback(prefWebEnabled, false)
		showIf(httpWarn, s.p.BoolWithFallback(prefWebHTTP, false))
		switch err := w.s.Err(); {
		case err != nil:
			status.Importance = widget.DangerImportance
			status.SetText(i18n.T("web.error", err))
		case !on || !w.s.Running():
			status.Importance = widget.MediumImportance
			status.SetText(i18n.T("web.off"))
		default:
			status.Importance = widget.SuccessImportance
			status.SetText(i18n.T("web.running"))
		}
		running := on && w.s.Running()
		showIf(details, running)
		if !running {
			return
		}
		list := w.s.URLs()
		if len(list) == 0 {
			urls.SetText(i18n.T("web.no_network"))
		} else if t := strings.Join(list, "\n"); urls.Text != t {
			urls.SetText(t)
		}
		first := ""
		if len(list) > 0 {
			first = list[0]
		}
		if first != lastQR {
			lastQR = first
			qr.Resource = nil
			qr.Image = nil
			if first != "" {
				if img, err := qrcode.New(first, qrcode.Medium); err == nil {
					img.DisableBorder = false
					var buf bytes.Buffer
					if png.Encode(&buf, img.Image(360)) == nil {
						qr.Resource = fyne.NewStaticResource("web-qr.png", buf.Bytes())
					}
				}
			}
			showIf(qrBox, qr.Resource != nil)
			qr.Refresh()
		}
		if fp := w.s.Fingerprint(); fp != "" {
			fpForm.Show()
			if fingerprint.Text != fp {
				fingerprint.SetText(fp)
			}
		} else {
			fpForm.Hide()
		}
		if t := strconv.Itoa(w.s.Clients()); clients.Text != t {
			clients.SetText(t)
		}
	}
	apply := func() {
		w.apply()
		show()
	}
	enable.OnChanged = func(on bool) { s.p.SetBool(prefWebEnabled, on); apply() }
	httpOn.OnChanged = func(on bool) {
		s.p.SetBool(prefWebHTTP, on)
		showPort()
		apply()
	}
	port.OnSubmitted = func(text string) {
		n, err := strconv.Atoi(strings.TrimSpace(text))
		if err != nil || n < 1024 || n > 65535 {
			showPort()
			s.m.showWarning(i18n.T("web.bad_port"))
			return
		}
		key := prefWebPort
		if s.p.BoolWithFallback(prefWebHTTP, false) {
			key = prefWebHTTPPort
		}
		s.p.SetInt(key, n)
		apply()
	}
	show()
	s.poll = append(s.poll, show)
	// Start and stop from the Tools menu too: the checkbox follows them.
	s.refresh = append(s.refresh, func() {
		if on := s.p.BoolWithFallback(prefWebEnabled, false); enable.Checked != on {
			enable.SetChecked(on)
			show()
		}
	})

	return container.NewVBox(
		newSectionHeader(i18n.T("web.title")).obj,
		hint(i18n.T("web.hint")),
		enable,
		formItems(
			fi(i18n.T("web.port"), fixedWidth(120, port)),
			fi(i18n.T("web.pin"), container.NewBorder(nil, nil, nil, regen, pin)),
			fi("", hint(i18n.T("web.pin_hint"))),
			fi("", httpOn),
			fi("", volume),
		),
		httpWarn,
		status,
		details,
		hint(i18n.T("web.cert_hint", web.DefaultPort, web.DefaultHTTPPort)),
	)
}
