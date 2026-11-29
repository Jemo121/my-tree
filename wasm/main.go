//go:build js && wasm

// Package main is the entry point for the eguia.me family tree Go WASM module.
package main

import (
	"math"
	"math/rand/v2"
	"syscall/js"
	"time"

	"eguia.me/wasm/assets"
	"eguia.me/wasm/internal/config"
	"eguia.me/wasm/internal/domain"
	"eguia.me/wasm/internal/input"
	"eguia.me/wasm/internal/layout"
	"eguia.me/wasm/internal/render"
)

func main() {
	members, err := loadMembers()
	if err != nil {
		js.Global().Get("console").Call("error", "Failed to load members: "+err.Error())
		return
	}

	ctx := render.NewCtx("family-tree")
	ctx.Resize()

	// Randomise sign side and tilt once per session.
	signLeft := rand.IntN(2) == 0
	tiltDeg := 1.0 + rand.Float64()*2.0
	if rand.IntN(2) == 0 {
		tiltDeg = -tiltDeg
	}

	treeLayout := layout.Build(members, ctx.W, ctx.H, signLeft)
	treeLayout.SignTilt = tiltDeg * math.Pi / 180

	weather := domain.NewWeatherState()
	applyWeatherURL(weather)
	shakes := &render.ShakeSystem{}
	signSwing := &render.SignSwinger{}
	particles := &render.ParticleSystem{}
	events := input.Register("family-tree")
	overlays := input.NewOverlayManager("family-tree")

	signCfg := assets.LoadSignConfig()

	render.UpdateCloudPuffs(weather, ctx.W, ctx.H)
	render.UpdateSignPanel(treeLayout, signCfg)
	bindCloseButton()
	overlays.Sync(input.BuildSpecs(treeLayout))
	render.RemoveLoadingOverlay()

	var last float64
	var frameCount int

	var tick js.Func
	tick = js.FuncOf(func(_ js.Value, args []js.Value) any {
		now := args[0].Float()
		dt := 0.016
		if last > 0 {
			dt = (now - last) / 1000.0
			if dt > 0.1 {
				dt = 0.1
			}
		}
		last = now
		frameCount++

		if events.Resized {
			ctx.Resize()
			treeLayout = layout.Build(members, ctx.W, ctx.H, signLeft)
			treeLayout.SignTilt = tiltDeg * math.Pi / 180
			render.UpdateCloudPuffs(weather, ctx.W, ctx.H)
		}

		weather.Tick(dt)
		shakes.Tick()
		signSwing.Tick()
		particles.Tick(dt)
		render.SpawnRainDrops(weather, ctx.W, ctx.H)
		if len(weather.CloudPuffs) == 0 && weather.Type != domain.WeatherFoggy {
			render.UpdateCloudPuffs(weather, ctx.W, ctx.H)
		}

		now2 := time.Now()
		season := domain.SeasonFromTime(now2)
		tod := domain.TimeOfDayFromTime(now2)
		cs := config.Get(season, tod)
		// Scale fog with weather intensity — the palette bakes a base FogAlpha
		// for time-of-day haze; rainy/cloudy weather amplifies it.
		switch weather.Type {
		case domain.WeatherRainy:
			cs.FogAlpha = cs.FogAlpha + 0.08 + float64(weather.Intensity)*0.06
		case domain.WeatherCloudy:
			cs.FogAlpha = cs.FogAlpha + float64(weather.Intensity)*0.04
		case domain.WeatherSnowy:
			cs.FogAlpha = cs.FogAlpha + 0.06 + float64(weather.Intensity)*0.04
		case domain.WeatherFoggy:
			cs.FogAlpha = cs.FogAlpha + 0.15 + float64(weather.Intensity)*0.12
		}

		render.SetCSSVar("--sky-top", cs.SkyTop)
		render.SetCSSVar("--sky-bottom", cs.SkyBottom)

		// Seasonal particle emission — rate-limited to every 3 frames (~20 Hz)
		crown := treeLayout.CrownBounds
		crownCX := (crown.Min.X + crown.Max.X) / 2
		crownCY := (crown.Min.Y + crown.Max.Y) / 2
		crownRadius := (crown.Max.X - crown.Min.X) / 2
		if frameCount%3 == 0 {
			switch season {
			case domain.SeasonAutumn:
				particles.EmitLeaves(crownCX, crownCY, crownRadius, weather.WindStrength, weather.WindAngle)
			case domain.SeasonWinter:
				doubleSnow := weather.Type == domain.WeatherSnowy
				particles.EmitSnow(ctx.W, weather.WindStrength, doubleSnow)
			case domain.SeasonSpring:
				if weather.Type == domain.WeatherSnowy {
					particles.EmitSnow(ctx.W, weather.WindStrength, false)
				}
				particles.TriggerBudPop(season, nil)
			default:
				if weather.Type == domain.WeatherSnowy {
					particles.EmitSnow(ctx.W, weather.WindStrength, false)
				}
				particles.TriggerBudPop(season, nil) // arms re-trigger for next spring
			}
		}

		grid := input.Build(treeLayout, weather)
		for _, click := range events.Clicks {
			handleClick(click, grid, treeLayout, weather, shakes, signSwing, signCfg, ctx)
		}

		dx, dy := shakes.Offset()
		shakeOff := domain.Vec2{X: dx, Y: dy}

		ctx.ClearRect(0, 0, ctx.W, ctx.H)
		render.DrawBackground(ctx, treeLayout, cs, weather, tod)
		render.DrawTree(ctx, treeLayout, cs, shakeOff)
		particles.Draw(ctx)
		render.DrawMembers(ctx, treeLayout, cs)
		render.DrawWeather(ctx, weather, cs)
		render.DrawSign(ctx, treeLayout)
		render.DrawFlash(ctx, weather)

		if frameCount%3 == 0 {
			overlays.Sync(input.BuildSpecs(treeLayout))
		}

		events.Drain()
		js.Global().Call("requestAnimationFrame", tick)
		return nil
	})

	js.Global().Call("requestAnimationFrame", tick)
	select {}
}

func loadMembers() ([]*domain.Member, error) {
	raw, err := assets.LoadMembers()
	if err != nil {
		return nil, err
	}
	out := make([]*domain.Member, 0, len(raw))
	for i, r := range raw {
		m := &domain.Member{
			Name:       r.Name,
			Subdomain:  r.Subdomain,
			Template:   r.Template,
			Generation: r.Generation,
			Parent:     r.Parent,
			Status:     domain.MemberStatus(r.Status),
			Icon:       domain.MemberIcon(r.Icon),
			NodeID:     i,
		}
		out = append(out, m)
	}
	return out, nil
}

func handleClick(
	click domain.Vec2,
	grid *input.SpatialGrid,
	treeLayout *domain.TreeLayout,
	weather *domain.WeatherState,
	shakes *render.ShakeSystem,
	signSwing *render.SignSwinger,
	signCfg assets.SignConfig,
	ctx *render.Ctx,
) {
	target := grid.Query(click)
	action, url := target.Resolve(weather)

	switch action {
	case domain.ActionNavigateMember, domain.ActionNavigateHidden:
		js.Global().Get("location").Set("href", url)
	case domain.ActionShakeTrunk:
		shakes.Add(render.ShakeTrunk, treeLayout.TrunkBase, 8)
	case domain.ActionShakeLeaves:
		shakes.Add(render.ShakeLocal, click, 4)
	case domain.ActionShakeRoots:
		shakes.Add(render.ShakeEarth, click, 5)
	case domain.ActionSplashCloud, domain.ActionVanishCloud:
		// Clouds are atmosphere — clicking does nothing.
	case domain.ActionShowSign:
		signSwing.Reset()
		render.UpdateSignPanel(treeLayout, signCfg)
		// Compute sign centre in CSS pixels and zoom canvas toward it.
		innerW := js.Global().Get("innerWidth").Float()
		dpr := ctx.W / innerW
		signCXpx := (treeLayout.SignBounds.Min.X + treeLayout.SignBounds.Max.X) / 2 / dpr
		signCYpx := (treeLayout.SignBounds.Min.Y + treeLayout.SignBounds.Max.Y) / 2 / dpr
		signWpx := (treeLayout.SignBounds.Max.X - treeLayout.SignBounds.Min.X) / dpr
		signHpx := (treeLayout.SignBounds.Max.Y - treeLayout.SignBounds.Min.Y) / dpr
		scale := innerW * 0.55 / signWpx
		if scale < 2.5 {
			scale = 2.5
		}
		if scale > 7 {
			scale = 7
		}
		render.ZoomToSign("family-tree", signCXpx, signCYpx, signWpx, signHpx, scale)
		var zoomDone js.Func
		zoomDone = js.FuncOf(func(_ js.Value, _ []js.Value) any {
			render.ShowSignPanel()
			zoomDone.Release()
			return nil
		})
		js.Global().Call("setTimeout", zoomDone, 400)
	}
}

func bindCloseButton() {
	panel := js.Global().Get("document").Call("getElementById", "sign-panel")
	if panel.IsNull() {
		return
	}
	// Close when the backdrop is clicked — target must be the panel itself,
	// not a child element (inner box clicks bubble but have a different target).
	panel.Call("addEventListener", "click", js.FuncOf(func(_ js.Value, args []js.Value) any {
		if args[0].Get("target").Get("id").String() == "sign-panel" {
			render.HideSignPanel()
			render.ZoomReset("family-tree")
		}
		return nil
	}))
}
