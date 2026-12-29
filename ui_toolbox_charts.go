package main

// Custom GPU-drawn charts for FishLine's Bettbox-identical Toolbox pages:
//   - 270° Bettbox Speed Test Arc Gauge (0..1G+ non-linear scale, connecting
//     orbiting scanner arc, tapered speedometer needle, clean centered readout)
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

// appendArcPath appends a smooth circular arc from startDeg to endDeg
// (screen coordinates, 0° = right, 90° = down, 135° = bottom-left, 270° = top, 405° = bottom-right).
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

// speedTestGauge paints Bettbox's exact 270° speedometer gauge (matching
// lib/pages/speed_test/gauge.dart):
//   - non-linear ticks (0, 5, 10, 50, 100, 250, 500, 750, 1G+)
//   - orbiting scanner arc while connecting / testing latency
//   - animated tapered needle + progress arc during download / upload / done
//   - clean single-dash "—" idle placeholder centered well clear of 0 and 1G+
func speedTestGauge(p *pal, size float32, liveMbps func() float64, phase func() string, spin func() float32, accent s.Color) ui.Element {
	frac := ui.AnimateTo(func() float32 {
		return float32(toolbox.SpeedGaugeFraction(liveMbps()))
	}, gaugeSweepAnim)

	box := ui.Box().Key("speed-gauge").Style(s.Width(size), s.Height(size*.92), s.NoShrink(true))
	ui.Effect(func() {
		_ = frac.Get()
		_ = phase()
		_ = liveMbps()
		_ = spin()
		box.Repaint()
	})

	box.Draw(func(pt *ui.Painter, r ui.Rect) {
		f := ui.Untrack(frac.Get)
		ph := ui.Untrack(phase)
		mbps := ui.Untrack(liveMbps)
		sp := ui.Untrack(spin)

		cx := r.X + r.W/2
		cy := r.Y + r.W*0.49
		strokeW := max(float32(12), r.W/13.0)
		radius := r.W*0.48 - strokeW/2

		// Bettbox exact geometry: _start = 135° (0.75π), _sweep = 270° (1.5π)
		const startDeg = float32(135)
		const sweepDeg = float32(270)

		isUpload := ph == "upload"
		activeCol := accent
		if isUpload {
			activeCol = s.Hex("#8E5BD0")
		}

		// 1. Background track arc
		var track ui.Path
		appendArcPath(&track, cx, cy, radius, startDeg, startDeg+sweepDeg, 80)
		track.Cap(ui.RoundCap)
		pt.StrokePath(&track, strokeW, p.hair2)

		// 2. Active speed arc (during download / upload / done)
		hasValue := ph == "download" || ph == "upload" || ph == "done"
		if hasValue && f > 0.004 {
			endDeg := startDeg + sweepDeg*min(1, f)
			var active ui.Path
			appendArcPath(&active, cx, cy, radius, startDeg, endDeg, max(12, int(80*f)))
			active.Cap(ui.RoundCap)
			pt.StrokePath(&active, strokeW, activeCol)
		}

		// 3. Bettbox orbiting scanner arc while connecting or testing latency
		isSpinning := ph == "connecting" || ph == "latency"
		if isSpinning {
			const segDeg = float32(38)
			segStart := startDeg + (sweepDeg-segDeg)*max(0, min(1, sp))
			var scanner ui.Path
			appendArcPath(&scanner, cx, cy, radius, segStart, segStart+segDeg, 20)
			scanner.Cap(ui.RoundCap)
			pt.StrokePath(&scanner, strokeW, activeCol.Alpha(.78))
		}

		// 4. Bettbox's exact 9 non-linear dial tick labels inside the arc
		labelR := radius - strokeW/2 - r.W*0.085
		n := len(toolbox.SpeedGaugeLabels) - 1
		for i, lbl := range toolbox.SpeedGaugeLabels {
			t := float32(i) / float32(n)
			deg := startDeg + sweepDeg*t
			rad := float64(deg) * math.Pi / 180.0
			lx := cx + labelR*float32(math.Cos(rad))
			ly := cy + labelR*float32(math.Sin(rad))
			col := p.mute
			weight := 600
			if hasValue && t <= f+0.015 {
				col = p.ink
				weight = 700
			} else if i == 0 && !isSpinning {
				col = p.ink2
			}
			span := ui.Span{Text: lbl, Style: s.Of(s.FontSize(textLabel), s.FontWeight(weight), s.TextColor(col))}
			met := pt.ShapeText(lbl, span.Style, 0)
			pt.RichText(lx-met.Width/2, ly-met.Height/2, 0, span)
		}

		// 5. Bettbox tapered speedometer needle (drawn during download/upload/done)
		if hasValue && f > 0.002 {
			deg := startDeg + sweepDeg*min(1, f)
			rad := float64(deg) * math.Pi / 180.0
			dx, dy := float32(math.Cos(rad)), float32(math.Sin(rad))
			nx, ny := -dy, dx
			outer := r.W * 0.48
			bx, by := cx-dx*outer*0.08, cy-dy*outer*0.08
			tx, ty := cx+dx*outer*0.50, cy+dy*outer*0.50
			baseHalf := outer * 0.055
			tipHalf := outer * 0.022
			var needle ui.Path
			needle.MoveTo(bx+nx*baseHalf, by+ny*baseHalf)
			needle.LineTo(tx+nx*tipHalf, ty+ny*tipHalf)
			needle.LineTo(tx-nx*tipHalf, ty-ny*tipHalf)
			needle.LineTo(bx-nx*baseHalf, by-ny*baseHalf)
			needle.Close()
			pt.FillPath(&needle, p.ink.Alpha(.78))
			hubR := outer * 0.055
			pt.Fill(ui.Rect{X: cx - hubR, Y: cy - hubR, W: hubR * 2, H: hubR * 2}, activeCol, hubR)
		}

		// 6. Clean centered readout inside the lower well (strictly clear of 0 and 1G+)
		status := i18n.T("准备就绪", "Ready")
		switch ph {
		case "connecting":
			status = i18n.T("正在连接测速节点", "Connecting")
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
		pt.RichText(cx-stMet.Width/2, cy+radius*0.12, 0, stSpan)

		unitText := "⇄ Mbps"
		if hasValue && mbps > 0.01 {
			var valText string
			if mbps >= 1000 {
				valText = fmt.Sprintf("%.2f", mbps/1000)
				unitText = "⇄ Gbps"
			} else if mbps >= 10 {
				valText = fmt.Sprintf("%.1f", mbps)
			} else {
				valText = fmt.Sprintf("%.2f", mbps)
			}
			valSize := float32(textPage)
			if r.W < 220 {
				valSize = float32(textTitle)
			}
			valSpan := ui.Span{Text: valText, Style: s.Of(s.FontSize(valSize), s.FontWeight(700), s.FontFeatures("tnum"), s.TextColor(p.ink))}
			valMet := pt.ShapeText(valText, valSpan.Style, 0)
			pt.RichText(cx-valMet.Width/2, cy+radius*0.34, 0, valSpan)
		} else {
			// Draw a crisp vector centered dash when idle so Android CJK font
			// fallbacks for U+2014 can never drift off-center or touch 1G+.
			dashW := min(float32(28), r.W*0.14)
			dashH := float32(2.6)
			pt.Fill(ui.Rect{X: cx - dashW/2, Y: cy + radius*0.50 - dashH/2, W: dashW, H: dashH}, p.mute.Alpha(.85), dashH/2)
		}

		uSpan := ui.Span{Text: unitText, Style: s.Of(s.FontSize(textMeta), s.FontWeight(600), s.TextColor(activeCol))}
		uMet := pt.ShapeText(unitText, uSpan.Style, 0)
		pt.RichText(cx-uMet.Width/2, cy+radius*0.74, 0, uSpan)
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

// ipRiskScoreBar draws Bettbox's smooth green → amber → red fraud score bar
// (0..100) with a circular indicator dot pinned at score%.
func ipRiskScoreBar(p *pal, score int) ui.Element {
	clamped := score
	if clamped < 0 {
		clamped = 0
	}
	if clamped > 100 {
		clamped = 100
	}
	frac := float32(clamped) / 100.0

	cLow := s.Hex("#2E9E5B")
	cMid := s.Hex("#C57F0A")
	cHigh := s.Hex("#DC3838")
	sampleCol := func(t float32) s.Color {
		if t <= 0.5 {
			return cLow.Mix(cMid, t*2)
		}
		return cMid.Mix(cHigh, (t-0.5)*2)
	}

	return ui.Box().Key("ip-risk-bar").Style(s.Width(s.Fill), s.Height(18), s.NoShrink(true)).Draw(func(pt *ui.Painter, r ui.Rect) {
		const barH = float32(8)
		const padX = float32(7)
		barW := r.W - 2*padX
		if barW <= 12 {
			return
		}
		barX := r.X + padX
		barY := r.Y + (r.H-barH)/2
		barR := barH / 2

		// Smooth 3-stop horizontal gradient using rounded endcaps + tight slices.
		pt.Fill(ui.Rect{X: barX, Y: barY, W: barH, H: barH}, cLow, barR)
		pt.Fill(ui.Rect{X: barX + barW - barH, Y: barY, W: barH, H: barH}, cHigh, barR)
		innerX := barX + barR
		innerW := barW - barH
		const segs = 48
		if innerW > 0 {
			sliceW := innerW / segs
			for i := 0; i < segs; i++ {
				t := (float32(i) + 0.5) / segs
				x := innerX + float32(i)*sliceW
				w := sliceW + 0.75
				if x+w > innerX+innerW {
					w = innerX + innerW - x
				}
				if w > 0 {
					pt.Fill(ui.Rect{X: x, Y: barY, W: w, H: barH}, sampleCol(t), 0)
				}
			}
		}

		// Circular indicator thumb at score%
		thumbCol := sampleCol(frac)
		const thumbD = float32(14)
		cx := barX + barR + frac*(barW-barH)
		cy := r.Y + r.H/2
		tr := ui.Rect{X: cx - thumbD/2, Y: cy - thumbD/2, W: thumbD, H: thumbD}
		pt.Fill(tr, p.card, thumbD/2)
		pt.Border(tr, thumbCol, 2.5, thumbD/2)
		const dotD = float32(5)
		pt.Fill(ui.Rect{X: cx - dotD/2, Y: cy - dotD/2, W: dotD, H: dotD}, thumbCol, dotD/2)
	})
}
