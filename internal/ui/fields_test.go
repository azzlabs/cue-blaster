package ui

import (
	"math"
	"testing"

	"github.com/azzlabs/cue-blaster/internal/show"
)

func TestParseTime(t *testing.T) {
	ok := map[string]float64{
		"":           0,
		"83.5":       83.5,
		"83,5":       83.5,
		"1:23.5":     83.5,
		"1:23,500":   83.5,
		"0:05":       5,
		"1:02:03.25": 3723.25,
		" 2 ":        2,
	}
	for in, want := range ok {
		got, err := parseTime(in)
		if err != nil || math.Abs(got-want) > 1e-9 {
			t.Errorf("parseTime(%q) = %v, %v; atteso %v", in, got, err, want)
		}
	}
	for _, in := range []string{"abc", "1:75", "1.5:10", "-3", "1:2:3:4", "1:60:00"} {
		if _, err := parseTime(in); err == nil {
			t.Errorf("parseTime(%q) doveva fallire", in)
		}
	}
}

func TestFormatTimeMS(t *testing.T) {
	cases := map[float64]string{0: "0:00.000", 83.5: "1:23.500", 3723.25: "1:02:03.250", 59.9996: "1:00.000"}
	for in, want := range cases {
		if got := formatTimeMS(in); got != want {
			t.Errorf("formatTimeMS(%v) = %q; atteso %q", in, got, want)
		}
		if back, _ := parseTime(formatTimeMS(in)); math.Abs(back-in) > 0.001 {
			t.Errorf("andata e ritorno %v → %v", in, back)
		}
	}
}

func TestParseDBAndNumbers(t *testing.T) {
	for in, want := range map[string]float64{"-6": -6, "−6,5 dB": -6.5, "+3": 3, "-inf": -120, "−∞": -120} {
		if got, err := parseDB(in); err != nil || got != want {
			t.Errorf("parseDB(%q) = %v, %v", in, got, err)
		}
	}
	if formatNumber(1.50, 2) != "1,5" || formatNumber(2, 2) != "2" || formatNumber(0.25, 2) != "0,25" {
		t.Error("formatNumber")
	}
}

func TestEffectiveLUFS(t *testing.T) {
	lufs, gain := -18.4, 2.0
	f := "a.wav"
	q := &show.Cue{AudioFile: &f, VolumeDB: -3, LevelGainDB: &gain,
		Analysis: &show.Analysis{IntegratedLUFS: &lufs, MeasuredRange: &[2]float64{0, 0}}}
	if got := effectiveLUFS(q, false); got != "−19,4" {
		t.Fatalf("effettivo: %q", got)
	}
	if got := effectiveLUFS(q, true); got != "…" {
		t.Fatalf("in analisi: %q", got)
	}

	// With the EQ on, the measurement through the processing applies, as long as
	// the processing does not change.
	q.EQ = &show.EQ{Enabled: true, GainsDB: [10]float64{3}}
	if got := effectiveLUFS(q, false); got != "—" {
		t.Fatalf("EQ senza livellamento con elaborazione: %q", got)
	}
	q.ProcessedLoudness = &show.ProcessedLoudness{Key: q.ProcessingKey(), LUFS: -16}
	if got := effectiveLUFS(q, false); got != "−19" {
		t.Fatalf("elaborato: %q", got)
	}
	q.EQ.GainsDB[0] = 4
	if got := effectiveLUFS(q, false); got != "—" {
		t.Fatalf("elaborazione cambiata: %q", got)
	}
	q.EQ.Enabled = false
	if got := effectiveLUFS(q, false); got != "−19,4" {
		t.Fatalf("EQ spento: %q", got)
	}

	q.Start = 1 // stale measurement
	if got := effectiveLUFS(q, false); got != "—" {
		t.Fatalf("non misurata: %q", got)
	}
}

func TestParsePercent(t *testing.T) {
	for in, want := range map[string]float64{"50": 0.5, "50 %": 0.5, "-12,5": -0.125, "−100%": -1, "250": 2.5} {
		if v, err := parsePercent(in); err != nil || math.Abs(v-want) > 1e-9 {
			t.Fatalf("%q: %v %v", in, v, err)
		}
	}
	if _, err := parsePercent("x"); err == nil {
		t.Fatal("testo non numerico")
	}
	if formatPercent(0.125) != "12,5" || formatPercent(1) != "100" {
		t.Fatal(formatPercent(0.125), formatPercent(1))
	}
}
