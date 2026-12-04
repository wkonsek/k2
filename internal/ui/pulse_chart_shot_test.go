package ui

import (
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/muesli/termenv"
)

func TestPulseChartShots(t *testing.T) {
	lipgloss.SetColorProfile(termenv.TrueColor)
	t.Cleanup(func() { lipgloss.SetColorProfile(termenv.Ascii) })
	end := time.Date(2026, 12, 4, 10, 30, 0, 0, time.Local)
	old := now
	now = func() time.Time { return end }
	t.Cleanup(func() { now = old })

	flatP := shopPulse()
	flatP.CPUUsed, flatP.CPUOf = 10, 2000
	flatP.MemUsed, flatP.MemOf = 2.6*1024*1024*1024, 8*1024*1024*1024
	flatP.Metrics = true
	var flatHist []pulseSample
	for i := 0; i < 24; i++ {
		flatHist = append(flatHist, pulseSample{
			at:      end.Add(-2*time.Hour + time.Duration(i+1)*5*time.Minute),
			cpuUsed: 10, cpuOf: 2000,
			memUsed: 2.6 * 1024 * 1024 * 1024, memOf: 8 * 1024 * 1024 * 1024,
			ok: true, counts: pulseCounts(flatP),
		})
	}
	flat := pulseShotModel(t, flatP, "shop", end)
	flat.pulseLog = nil
	flat.pulseHist = flatHist
	flat.pulse = flatP
	fplain := ansi.Strip(flat.View())
	if !strings.Contains(fplain, "Cpu") || !strings.ContainsAny(fplain, "▁▂▃▄▅▆▇█") {
		t.Fatalf("flat chart missing bars:\n%s", fplain)
	}
	writeKindShot(t, "k2-pulse-chart-flat.ansi", flat)

	sparseP := shopPulse()
	sparseP.CPUUsed, sparseP.CPUOf = 80, 200
	sparseP.MemUsed, sparseP.MemOf = 400*1024*1024, 2*1024*1024*1024
	sparseP.Metrics = true
	sparseHist := []pulseSample{
		{at: end.Add(-15 * time.Minute), cpuUsed: 20, cpuOf: 200, memUsed: 200 * 1024 * 1024, memOf: 2 * 1024 * 1024 * 1024, ok: true, counts: pulseCounts(sparseP)},
		{at: end.Add(-8 * time.Minute), cpuUsed: 50, cpuOf: 200, memUsed: 300 * 1024 * 1024, memOf: 2 * 1024 * 1024 * 1024, ok: true, counts: pulseCounts(sparseP)},
		{at: end, cpuUsed: 80, cpuOf: 200, memUsed: 400 * 1024 * 1024, memOf: 2 * 1024 * 1024 * 1024, ok: true, counts: pulseCounts(sparseP)},
	}
	sparse := pulseShotModel(t, sparseP, "shop", end)
	sparse.pulseLog = nil
	sparse.pulseHist = sparseHist
	sparse.pulse = sparseP
	splain := ansi.Strip(sparse.View())
	if !strings.Contains(splain, "Cpu") || !strings.ContainsAny(splain, "▁▂▃▄▅▆▇█") {
		t.Fatalf("sparse chart missing bars:\n%s", splain)
	}
	writeKindShot(t, "k2-pulse-chart-sparse.ansi", sparse)
}
