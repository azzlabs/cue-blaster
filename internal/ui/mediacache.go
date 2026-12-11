package ui

import (
	"fmt"
	"log/slog"
	"slices"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/azzlabs/cue-blaster/internal/mediacache"
	"github.com/azzlabs/cue-blaster/internal/ui/i18n"
)

// Cache dei media: l'audio estratto dai video (vedi
// specs/08-video.md#audio-dei-video). Il limite è una preferenza dell'app.

const prefCacheLimitGB = "media.cache_limit_gb"

// cacheLimits sono i limiti proposti (GB).
var cacheLimits = []int{1, 2, 5, 10, 20, 50}

// openMediaCache apre la cache nella cartella di cache dell'utente.
func (m *MainWindow) openMediaCache() {
	dir, err := mediacache.DefaultDir()
	if err != nil {
		slog.Warn("cache dei media", "err", err)
		return
	}
	gb := m.app.Preferences().IntWithFallback(prefCacheLimitGB, int(mediacache.DefaultLimit>>30))
	mc, err := mediacache.Open(dir, int64(gb)<<30)
	if err != nil {
		slog.Warn("cache dei media", "dir", dir, "err", err)
		return
	}
	m.core.SetMediaCache(mc)
}

// mediaCacheDialog mostra spazio occupato e limite della cache, e la svuota.
func (m *MainWindow) mediaCacheDialog() {
	mc := m.core.MediaCache()
	if mc == nil {
		m.showWarning(i18n.T("cache.unavailable"))
		return
	}
	used := widget.NewLabel("")
	refreshUsed := func() { used.SetText(formatBytes(mc.Size())) }
	refreshUsed()
	labels := make([]string, len(cacheLimits))
	for i, gb := range cacheLimits {
		labels[i] = fmt.Sprintf("%d GB", gb)
	}
	limit := widget.NewSelect(labels, func(s string) {
		i := slices.Index(labels, s)
		if i < 0 {
			return
		}
		m.app.Preferences().SetInt(prefCacheLimitGB, cacheLimits[i])
		go func() {
			mc.SetLimit(int64(cacheLimits[i]) << 30)
			fyne.Do(refreshUsed)
		}()
	})
	cur := int(mc.Limit() >> 30)
	if i := slices.Index(cacheLimits, cur); i >= 0 {
		limit.SetSelectedIndex(i)
	}
	clearBtn := widget.NewButton(i18n.T("cache.clear"), func() {
		go func() {
			err := m.core.ClearMediaCache()
			fyne.Do(func() {
				refreshUsed()
				if err != nil {
					m.showWarning(err.Error())
				}
			})
		}()
	})
	dir := widget.NewLabel(mc.Dir())
	dir.Wrapping = fyne.TextWrapBreak
	dir.SizeName = theme.SizeNameCaptionText
	form := widget.NewForm(
		widget.NewFormItem(i18n.T("cache.used"), container.NewBorder(nil, nil, nil, clearBtn, used)),
		widget.NewFormItem(i18n.T("cache.limit"), limit),
	)
	d := dialog.NewCustom(i18n.T("cache.title"), i18n.T("dialog.ok"),
		container.NewVBox(hint(i18n.T("cache.hint")), form, dir), m.win)
	d.Resize(fyne.NewSize(480, 0))
	d.Show()
}

// formatBytes scrive una dimensione in MB o GB.
func formatBytes(n int64) string {
	if n >= 1<<30 {
		return fmt.Sprintf("%.1f GB", float64(n)/(1<<30))
	}
	return fmt.Sprintf("%.0f MB", float64(n)/(1<<20))
}
