package main

// Custom GPU-drawn charts for FishLine's Bettbox-identical Toolbox pages:
//   - Semicircular Speed Test Arc Gauge (0..1G+ non-linear Bettbox scale)
//   - Traffic Stats Donut Ring Chart (Upload vs Download split)
//   - Local Ping RTT Sparkline Bar Chart

import (
	"fmt"
	"math"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FFreshFish/FishLine/internal/i18n"
	"github.com/FFreshFish/FishLine/internal/toolbox"
)

// appendArcPolyline appends a smooth circular arc from startDeg to endDeg
// (screen coordinates, 0° = right, 90° = down, 150° = bottom-left, 270° = top, 390° = bottom-right).
func appendArcPath(path *ui.Path, cx, cy, r, startDeg, endDeg float32, steps int) {
	if steps < 4 {
		steps = 4
	}
	for i := 0; i <= steps; i++ {
		t := float64(i) / float64(steps)
		rad := (float64(startDeg) + float64(endDeg-startDeg)*t) * math.Pi / 180.0
		x := cx + r*float32(math.Cos(rad))
		y := cy + r*float32(math.Sin(rad))
		if i == 0 {
			path.MoveTo(x, y)
		} else {
			path.LineTo(x, y)
		}
	}
}

// speedTestGauge paints Bettbox's exact 240° semicircular speed gauge:
// non-linear tick labels (0, 5, 10, 50, 100, 250, 500, 750, 1G+), animated
// active arc driven by gaugeSweepAnim, center status & live Mbps readout.
func speedTestGauge(p *pal, size float32, liveMbps func() float64, phase func() string, accent s.Color) ui.Element {
	frac := ui.AnimateTo(func() float32 {
		return float32(toolbox.SpeedGaugeFraction(liveMbps()))
	}, gaugeSweepAnim)

	box := ui.Box().Key("speed-gauge").Style(s.Width(size), s.Height(size*.88), s.NoShrink(true))
	ui.Effect(func() {
		_ = frac.Get()
		_ = phase()
		_ = liveMbps()
		box.Repaint()
	})

	box.Draw(func(pt *ui.Painter, r ui.Rect) {
		f := ui.Untrack(frac.Get)
		ph := ui.Untrack(phase)
		mbps := ui.Untrack(liveMbps)

		cx := r.X + r.W/2
		cy := r.Y + r.W*0.49
		strokeW := max(float32(12), r.W*0.072)
		radius := r.W*0.44 - strokeW/2

		const startDeg = float32(150)
		const sweepDeg = float32(240)

		// 1. Background track arc
		var track ui.Path
		appendArcPath(&track, cx, cy, radius, startDeg, startDeg+sweepDeg, 72)
		track.Cap(ui.RoundCap)
		pt.StrokePath(&track, strokeW, p.hair2)

		// 2. Animated active speed arc + glowing indicator tip
		if f > 0.004 {
			endDeg := startDeg + sweepDeg*min(1, f)
			var active ui.Path
			appendArcPath(&active, cx, cy, radius, startDeg, endDeg, max(12, int(72*f)))
			active.Cap(ui.RoundCap)
			arcCol := accent
			if ph == "upload" {
				arcCol = s.Hex("#8E5BD0")
			}
			pt.StrokePath(&active, strokeW, arcCol)

			// Indicator dot at tip
			tipRad := float64(endDeg) * math.Pi / 180.0
			tx := cx + radius*float32(math.Cos(tipRad))
			ty := cy + radius*float32(math.Sin(tipRad))
			dotR := strokeW * 0.36
			pt.Fill(ui.Rect{X: tx - dotR, Y: ty - dotR, W: dotR * 2, H: dotR * 2}, p.paper, dotR)
		}

		// 3. Bettbox's exact 9 non-linear dial tick labels inside the arc
		labelR := radius - strokeW*1.28
		n := len(toolbox.SpeedGaugeLabels) - 1
		for i, lbl := range toolbox.SpeedGaugeLabels {
			t := float32(i) / float32(n)
			deg := startDeg + sweepDeg*t
			rad := float64(deg) * math.Pi / 180.0
			lx := cx + labelR*float32(math.Cos(rad))
			ly := cy + labelR*float32(math.Sin(rad))
			col := p.mute
			weight := 500
			if i == 0 || (f > 0.01 && t <= f+0.02) {
				col = p.ink
				weight = 600
			}
			span := ui.Span{Text: lbl, Style: s.Of(s.FontSize(textLabel), s.FontWeight(weight), s.TextColor(col))}
			met := pt.ShapeText(lbl, span.Style, 0)
			pt.RichText(lx-met.Width/2, ly-met.Height/2, 0, span)
		}

		// 4. Center status text + big speed readout + Mbps label
		status := i18n.T("准备就绪", "Ready")
		switch ph {
		case "latency":
			status = i18n.T("正在测试延迟", "Testing ping")
		case "download":
			status = i18n.T("下载测速中", "Downloading")
		case "upload":
			status = i18n.T("上传测速中", "Uploading")
		case "done":
			status = i18n.T("测速完成", "Completed")
		}
		stSpan := ui.Span{Text: status, Style: s.Of(s.FontSize(textMeta), s.FontWeight(500), s.TextColor(p.ink2))}
		stMet := pt.ShapeText(status, stSpan.Style, 0)
		pt.RichText(cx-stMet.Width/2, cy-stMet.Height/2+6, 0, stSpan)

		valText := "——"
		valCol := p.mute
		if mbps > 0.01 {
			if mbps >= 100 {
				valText = fmt.Sprintf("%.1f", mbps)
			} else {
				valText = fmt.Sprintf("%.2f", mbps)
			}
			valCol = p.ink
		}
		valSpan := ui.Span{Text: valText, Style: s.Of(s.FontSize(textPage), s.FontWeight(700), s.FontFeatures("tnum"), s.TextColor(valCol))}
		valMet := pt.ShapeText(valText, valSpan.Style, 0)
		pt.RichText(cx-valMet.Width/2, cy+22, 0, valSpan)

		unitText := "⇄ Mbps"
		uSpan := ui.Span{Text: unitText, Style: s.Of(s.FontSize(textMeta), s.FontWeight(600), s.TextColor(accent))}
		uMet := pt.ShapeText(unitText, uSpan.Style, 0)
		pt.RichText(cx-uMet.Width/2, cy+54, 0, uSpan)
	})
	return box
}

// trafficDonutChart paints Bettbox Screenshot-1's circular Donut Ring chart
// showing Upload vs Download proportion with clean rounded ends and center total.
func trafficDonutChart(p *pal, size float32, upBytes, downBytes func() int64, upCol, downCol s.Color) ui.Element {
	box := ui.Box().Key("traffic-donut").Style(s.Width(size), s.Height(size), s.NoShrink(true))
	ui.Effect(func() {
		_ = upBytes()
		_ = downBytes()
		box.Repaint()
	})
	box.Draw(func(pt *ui.Painter, r ui.Rect) {
		up := max(int64(0), ui.Untrack(upBytes))
		down := max(int64(0), ui.Untrack(downBytes))
		total := up + down

		cx := r.X + r.W/2
		cy := r.Y + r.H/2
		strokeW := max(float32(10), r.W*0.13)
		radius := r.W*0.44 - strokeW/2

		// Base subtle ring
		var ring ui.Path
		ring.Circle(cx, cy, radius)
		pt.StrokePath(&ring, strokeW, p.hair2)

		if total > 0 {
			upFrac := float32(up) / float32(total)
			downFrac := float32(down) / float32(total)
			gap := float32(0)
			if up > 0 && down > 0 {
				gap = 5
			}
			// Start at top (-90°)
			start := float32(-90)
			if up > 0 {
				sweep := max(6, 360*upFrac-gap)
				var upPath ui.Path
				appendArcPath(&upPath, cx, cy, radius, start, start+sweep, max(12, int(64*upFrac)))
				upPath.Cap(ui.RoundCap)
				pt.StrokePath(&upPath, strokeW, upCol)
				start += 360 * upFrac
			}
			if down > 0 {
				sweep := max(6, 360*downFrac-gap)
				var downPath ui.Path
				appendArcPath(&downPath, cx, cy, radius, start, start+sweep, max(12, int(64*downFrac)))
				downPath.Cap(ui.RoundCap)
				pt.StrokePath(&downPath, strokeW, downCol)
			}
		}

		// Center total volume text
		totText := toolbox.HumanBytes(total)
		tSpan := ui.Span{Text: totText, Style: s.Of(s.FontSize(textMeta), s.FontWeight(600), s.FontFeatures("tnum"), s.TextColor(p.ink))}
		tMet := pt.ShapeText(totText, tSpan.Style, 0)
		pt.RichText(cx-tMet.Width/2, cy-tMet.Height/2, 0, tSpan)
	})
	return box
}

// pingBarChart paints per-probe RTT vertical rounded bars with an average line.
func pingBarChart(p *pal, samples []time.Duration, avg time.Duration) ui.Element {
	return ui.Box().Key("ping-bars").Style(s.Width(s.Fill), s.Height(86), s.Radius(p.r(radiusBox)), s.Background(p.paper), s.BorderWidth(1), s.BorderColor(p.hair2)).
		Draw(func(pt *ui.Painter, r ui.Rect) {
			if len(samples) == 0 {
				return
			}
			padX, padY := float32(12), float32(12)
			innerW := r.W - 2*padX
			innerH := r.H - 2*padY
			maxMs := 1.0
			for _, d := range samples {
				if ms := float64(d) / float64(time.Millisecond); ms > maxMs {
					maxMs = ms
				}
			}
			maxMs *= 1.15

			// Average dashed line
			if avg > 0 {
				avgMs := float64(avg) / float64(time.Millisecond)
				ay := r.Y + padY + innerH*float32(1-avgMs/maxMs)
				var line ui.Path
				line.MoveTo(r.X+padX, ay).LineTo(r.X+r.W-padX, ay).Dash(0, 4, 4)
				pt.StrokePath(&line, 1, p.mute.Alpha(.55))
			}

			gap := float32(6)
			barW := min(float32(28), max(float32(8), (innerW-gap*float32(len(samples)-1))/float32(len(samples))))
			totalW := barW*float32(len(samples)) + gap*float32(len(samples)-1)
			startX := r.X + (r.W-totalW)/2
			for i, d := range samples {
				ms := float64(d) / float64(time.Millisecond)
				bh := max(float32(6), innerH*float32(ms/maxMs))
				bx := startX + float32(i)*(barW+gap)
				by := r.Y + padY + innerH - bh
				col := p.good
				if ms >= 180 {
					col = p.signal
				} else if ms >= 80 {
					col = p.warn
				}
				pt.Fill(ui.Rect{X: bx, Y: by, W: barW, H: bh}, col, p.r(radiusTag))
			}
		})
}
