//go:build js && wasm

package render

import (
	"fmt"
	"math"
	"math/rand/v2"

	"eguia.me/wasm/internal/config"
	"eguia.me/wasm/internal/domain"
)

// SpawnRainDrops adds new rain particles relative to canvas dimensions.
// Called each frame when weather is rainy.
func SpawnRainDrops(w *domain.WeatherState, cw, ch float64) {
	spawnRate := 50 + int(w.Intensity)*100
	for i := 0; i < spawnRate/60; i++ {
		if len(w.RainDrops) >= config.MaxRainDrops {
			break
		}
		x := rand.Float64() * cw
		angle := math.Pi*0.1 + w.WindAngle*0.3
		speed := config.RainDropSpeed * (0.8 + rand.Float64()*0.4)
		groundY := ch * config.GroundFrac
		velY := math.Cos(angle) * speed
		w.RainDrops = append(w.RainDrops, domain.RainDrop{
			Pos:     domain.Vec2{X: x, Y: -10},
			Vel:     domain.Vec2{X: math.Sin(angle) * speed * 0.3, Y: velY},
			MaxLife: (groundY + 10) / velY,
		})
	}
}

// DrawWeather renders active weather effects over the scene.
func DrawWeather(ctx *Ctx, weather *domain.WeatherState, cs config.ColorSet) {
	switch weather.Type {
	case domain.WeatherRainy:
		drawRain(ctx, weather, cs)
	case domain.WeatherWindy:
		drawWind(ctx, weather)
	case domain.WeatherSnowy:
		drawSnow(ctx, weather)
	case domain.WeatherFoggy:
		drawFog(ctx, weather)
	}
}

func drawSnow(ctx *Ctx, w *domain.WeatherState) {
	count := 30 + int(w.Intensity)*35 // Low=30, Med=65, High=100
	groundY := ctx.H * config.GroundFrac
	windFactor := math.Sin(w.WindAngle) * 20

	ctx.SetFill("#ffffff")
	ctx.SetAlpha(0.70 + float64(w.Intensity)*0.08)
	for i := 0; i < count; i++ {
		seed := i * 7
		baseX := pseudoRand(seed) * ctx.W
		baseY := pseudoRand(seed+1) * groundY
		fallSpeed := 15.0 + pseudoRand(seed+2)*30.0
		r := 2.0 + pseudoRand(seed+3)*2.0
		y := math.Mod(baseY+w.Elapsed*fallSpeed, groundY)
		x := baseX + windFactor*math.Sin(w.Elapsed*0.4+float64(i)*0.5)
		ctx.BeginPath()
		ctx.Arc(x, y, r, 0, math.Pi*2)
		ctx.Fill()
	}
	ctx.SetAlpha(1)
}

func drawFog(ctx *Ctx, w *domain.WeatherState) {
	cw, ch := ctx.W, ctx.H
	groundY := ch * config.GroundFrac

	layerCount := 1 + int(w.Intensity) // Low=1, Med=2, High=3
	fogFrac := 0.18 + float64(w.Intensity)*0.15

	for i := 0; i < layerCount; i++ {
		fi := float64(i)
		alpha := 0.11 + float64(w.Intensity)*0.04 + fi*0.02
		// Each layer rises progressively higher into the sky
		layerFogFrac := fogFrac * (1.0 - fi*0.25)
		layerTop := groundY - ch*layerFogFrac
		waveAmp := ch * (0.028 - fi*0.007)
		// Layers animate at different speeds/phases for depth
		t := w.Elapsed*(0.25-fi*0.07) + fi*math.Pi*0.7

		const waveSegs = 7
		ctx.BeginPath()
		ctx.MoveTo(-10, groundY)
		ctx.LineTo(-10, layerTop+math.Sin(t)*waveAmp)
		segW := (cw + 20) / float64(waveSegs)
		for j := 0; j < waveSegs; j++ {
			fj := float64(j)
			cpX := -10 + (fj+0.5)*segW
			cpY := layerTop + math.Sin(t+fj*0.9+math.Pi)*waveAmp*1.4
			endX := -10 + (fj+1)*segW
			endY := layerTop + math.Sin(t+(fj+1)*0.9)*waveAmp
			ctx.QuadraticCurveTo(cpX, cpY, endX, endY)
		}
		ctx.LineTo(cw+10, groundY)
		ctx.ClosePath()

		grad := ctx.LinearGradient(0, layerTop-waveAmp*2, 0, groundY)
		AddColorStop(grad, 0.0, "rgba(230,235,240,0)")
		AddColorStop(grad, 0.30, fmt.Sprintf("rgba(230,235,240,%.3f)", alpha*0.3))
		AddColorStop(grad, 0.65, fmt.Sprintf("rgba(230,235,240,%.3f)", alpha))
		AddColorStop(grad, 1.0, fmt.Sprintf("rgba(230,235,240,%.3f)", alpha*0.65))
		ctx.SetFillGradient(grad)
		ctx.Fill()
	}
	ctx.SetAlpha(1)
}

func drawRain(ctx *Ctx, w *domain.WeatherState, _ config.ColorSet) {
	intensity := 0.4 + float64(w.Intensity)*0.2
	ctx.SetAlpha(intensity)
	ctx.SetStroke("rgba(174, 214, 241, 0.75)")
	dropLen := 8.0 + float64(w.Intensity)*6
	ctx.SetLineWidth(1.0 + float64(w.Intensity)*0.5)

	for _, d := range w.RainDrops {
		ctx.BeginPath()
		ctx.MoveTo(d.Pos.X, d.Pos.Y)
		ctx.LineTo(d.Pos.X+d.Vel.X*0.05, d.Pos.Y-dropLen)
		ctx.Stroke()
	}
	ctx.SetAlpha(1)
}

func drawWind(ctx *Ctx, w *domain.WeatherState) {
	groundY := ctx.H * config.GroundFrac
	windDX := math.Cos(w.WindAngle)
	windDY := math.Sin(w.WindAngle)
	perpX := -windDY
	perpY := windDX

	// 2-4 independent gusts; each is a tight cluster of parallel swooshes.
	gustCount := 2 + int(w.Intensity)

	ctx.SetLineCap("round")

	for g := 0; g < gustCount; g++ {
		gseed := g * 13

		// Slow drift across the canvas — 25–65 px/s.
		speed := 25.0 + pseudoRand(gseed)*40.0
		wrap := ctx.W * 1.5
		phase := pseudoRand(gseed+1) * wrap
		gX := math.Mod(phase+w.Elapsed*speed, wrap) - ctx.W*0.25
		gY := groundY * (0.18 + pseudoRand(gseed+2)*0.62)

		// 3–5 strokes per gust, spread ~25px apart vertically.
		lines := 3 + int(pseudoRand(gseed+3)*2.5)
		for s := 0; s < lines; s++ {
			sseed := gseed*10 + s*7
			spread := 20.0 + pseudoRand(sseed)*15.0
			y := gY + (float64(s)-float64(lines-1)*0.5)*spread
			if y < 5 || y > groundY-5 {
				continue
			}

			// Long gentle curve: 30–48% of canvas width.
			strokeLen := ctx.W * (0.30 + pseudoRand(sseed+1)*0.18)
			xStart := gX - windDX*strokeLen*0.5
			xEnd := gX + windDX*strokeLen*0.5
			yEnd := y + windDY*strokeLen*0.12

			// Single-arc curvature (QuadraticCurveTo).
			curl := (pseudoRand(sseed+2) - 0.5) * 28.0
			cpX := gX + perpX*curl
			cpY := y + perpY*curl

			alpha := (0.30 + float64(w.Intensity)*0.08) * (0.65 + pseudoRand(sseed+4)*0.35)
			ctx.SetAlpha(alpha)
			ctx.SetLineWidth(1.2 + pseudoRand(sseed+5)*1.6)
			ctx.SetStroke("#dce8ff")
			ctx.BeginPath()
			ctx.MoveTo(xStart, y)
			ctx.QuadraticCurveTo(cpX, cpY, xEnd, yEnd)
			ctx.Stroke()
		}
	}

	ctx.SetAlpha(1)
	ctx.SetLineCap("butt")
}

// UpdateCloudPuffs initialises or repopulates cloud puffs on the weather state.
// Count and opacity scale with weather intensity. No clouds during WeatherFoggy.
func UpdateCloudPuffs(w *domain.WeatherState, cw, ch float64) {
	if w.Type == domain.WeatherFoggy {
		w.CloudPuffs = w.CloudPuffs[:0]
		return
	}

	live := w.CloudPuffs[:0]
	for _, p := range w.CloudPuffs {
		if !p.Vanishing {
			live = append(live, p)
		}
	}
	w.CloudPuffs = live
	if len(w.CloudPuffs) > 0 {
		return
	}

	// Scale puff count with intensity and weather type.
	var count int
	switch w.Type {
	case domain.WeatherRainy:
		count = 3 + int(w.Intensity)*3 // Low=3, Med=6, High=9
	case domain.WeatherSnowy:
		count = 3 + int(w.Intensity)*2 // Low=3, Med=5, High=7
	default:
		count = 2 + int(w.Intensity)*2 // Low=2, Med=4, High=6
	}
	baseAlpha := 0.55 + float64(w.Intensity)*0.15 // Low=0.55, Med=0.70, High=0.85

	// Drift speed: 8–22 px/s, direction from wind angle.
	driftSpeed := 8.0 + float64(w.Intensity)*7.0
	for i := 0; i < count; i++ {
		x := cw * (0.08 + rand.Float64()*0.84)
		y := ch * (0.04 + rand.Float64()*0.18)
		r := cw*0.045 + rand.Float64()*cw*0.055
		speed := driftSpeed * (0.7 + rand.Float64()*0.6)
		puff := domain.CloudPuff{
			Center: domain.Vec2{X: x, Y: y},
			Vel:    domain.Vec2{X: math.Cos(w.WindAngle) * speed, Y: math.Sin(w.WindAngle) * speed * 0.1},
			Radius: r,
			Alpha:  baseAlpha + rand.Float64()*0.1,
		}
		puff.Bounds = domain.RectFromCenter(puff.Center, r*1.5, r*1.2)
		w.CloudPuffs = append(w.CloudPuffs, puff)
	}
}

// VanishCloud marks a cloud for removal or splashes it.
func VanishCloud(w *domain.WeatherState, idx int) {
	if idx < 0 || idx >= len(w.CloudPuffs) {
		return
	}
	w.CloudPuffs[idx].Clicks++
	if w.CloudPuffs[idx].Clicks >= 3 {
		w.CloudPuffs[idx].Vanishing = true
	}
}
