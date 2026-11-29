//go:build js && wasm

package render

import (
	"fmt"
	"math"
	"syscall/js"

	"eguia.me/wasm/assets"
	"eguia.me/wasm/internal/domain"
)

// SignSwinger tracks a simple rotation oscillation on sign click (~600 ms decay).
type SignSwinger struct {
	Angle float64 // current rotation in radians
	vel   float64 // angular velocity
}

const signSwingDecay = 0.88

// Trigger starts a swing with an initial kick.
func (s *SignSwinger) Trigger() { s.vel = 0.18 }

// Reset stops the swing and returns the sign to upright.
func (s *SignSwinger) Reset() { s.vel = 0; s.Angle = 0 }

// Tick advances the swing physics (call each frame).
func (s *SignSwinger) Tick() {
	s.vel *= signSwingDecay
	s.Angle += s.vel
	s.Angle *= signSwingDecay
}

// DrawSign renders the wooden sign with a weathered plank style.
// The whole sign (post + board) rotates around the post base at ground level.
func DrawSign(ctx *Ctx, layout *domain.TreeLayout) {
	sb := layout.SignBounds
	w := sb.Max.X - sb.Min.X
	h := sb.Max.Y - sb.Min.Y
	cx := (sb.Min.X + sb.Max.X) / 2
	groundY := layout.GroundY
	postW := math.Max(w*0.075, 10)

	// Rotate entire sign around its post base at ground level.
	ctx.Save()
	ctx.Translate(cx, groundY)
	ctx.Rotate(layout.SignTilt)
	ctx.Translate(-cx, -groundY)

	// Post — single centre, tapered trapezoid.
	postTop := sb.Max.Y
	postBot := groundY
	ctx.SetFill("#4a2d10")
	ctx.BeginPath()
	ctx.MoveTo(cx-postW*0.6, postTop)
	ctx.LineTo(cx+postW*0.6, postTop)
	ctx.LineTo(cx+postW*0.5, postBot)
	ctx.LineTo(cx-postW*0.5, postBot)
	ctx.ClosePath()
	ctx.Fill()
	// grain line down the post
	ctx.SetStroke("#3a2008")
	ctx.SetAlpha(0.4)
	ctx.SetLineWidth(1)
	ctx.BeginPath()
	ctx.MoveTo(cx, postTop)
	ctx.LineTo(cx, postBot)
	ctx.Stroke()
	ctx.SetAlpha(1)

	// Board — 3 horizontal planks with grain detail.
	plankH := h / 3
	for i := 0; i < 3; i++ {
		py := sb.Min.Y + float64(i)*plankH
		ctx.SetAlpha(1) // reset before each opaque fill
		ctx.SetFill("#6b4218")
		ctx.FillRect(sb.Min.X, py, w, plankH)

		// Horizontal grain lines per plank.
		ctx.SetStroke("#5a3615")
		ctx.SetLineWidth(0.8)
		for g := 1; g < 4; g++ {
			gy := py + float64(g)*plankH*0.25
			ctx.SetAlpha(0.18 + pseudoRand(i*9+g)*0.14)
			ctx.BeginPath()
			ctx.MoveTo(sb.Min.X+2, gy+pseudoRand(i*9+g+4)*3-1.5)
			ctx.LineTo(sb.Max.X-2, gy+pseudoRand(i*9+g+5)*3-1.5)
			ctx.Stroke()
		}
		// Lighter highlight near top of each plank.
		ctx.SetStroke("#a07040")
		ctx.SetAlpha(0.12)
		ctx.BeginPath()
		ctx.MoveTo(sb.Min.X+3, py+2)
		ctx.LineTo(sb.Max.X-3, py+2)
		ctx.Stroke()
		ctx.SetAlpha(1)
	}

	// Plank gap lines.
	ctx.SetStroke("#2e1808")
	ctx.SetLineWidth(1.5)
	for i := 1; i < 3; i++ {
		gy := sb.Min.Y + float64(i)*plankH
		ctx.SetAlpha(0.6)
		ctx.BeginPath()
		ctx.MoveTo(sb.Min.X, gy)
		ctx.LineTo(sb.Max.X, gy)
		ctx.Stroke()
	}
	ctx.SetAlpha(1)

	// Board outline.
	ctx.SetStroke("#2e1808")
	ctx.SetLineWidth(2)
	ctx.SetAlpha(0.85)
	ctx.StrokeRect(sb.Min.X, sb.Min.Y, w, h)
	ctx.SetAlpha(1)

	// Unreadable worn text — 3 lines of weathered strokes.
	drawWornText(ctx, cx, (sb.Min.Y+sb.Max.Y)/2, w, h)

	ctx.Restore()
}

// drawWornText renders 3 centered worn-handwriting strokes on each of the 3 planks.
// Plank 0 (top): full length. Plank 1 (center): 50%. Plank 2 (bottom): 25%.
// 60% of strokes are wavy, all strokes 30% bolder.
func drawWornText(ctx *Ctx, cx, cy, w, h float64) {
	ctx.SetStroke("#f0d090")
	ctx.SetLineCap("round")

	// Length scale per plank (top=100%, center=50%, bottom=25%).
	lengthScale := [3]float64{1.0, 0.5, 0.25}

	for li := 0; li < 3; li++ {
		py := cy + (float64(li)-1)*h/3
		strokeW := w * 0.18 * lengthScale[li]
		gap := strokeW * 0.4
		startX := cx - (3*strokeW+2*gap)/2

		for wi := 0; wi < 3; wi++ {
			x := startX + float64(wi)*(strokeW+gap)
			// 60% of strokes are wavier.
			var waveAmp float64
			if pseudoRand(li*7+wi+8) < 0.6 {
				waveAmp = pseudoRand(li*7+wi+4)*14 - 7
			} else {
				waveAmp = pseudoRand(li*7+wi+4)*4 - 2
			}
			ctx.SetAlpha(0.72 + pseudoRand(li*7+wi)*0.18)
			// 30% bolder.
			ctx.SetLineWidth((2.2 + pseudoRand(li*7+wi+3)*1.0) * 1.3)
			ctx.BeginPath()
			y0 := py + pseudoRand(li*7+wi+1)*2 - 1
			y1 := py + pseudoRand(li*7+wi+2)*2 - 1
			ctx.MoveTo(x, y0)
			ctx.QuadraticCurveTo(x+strokeW*0.5, py+waveAmp, x+strokeW, y1)
			ctx.Stroke()
		}
	}
	ctx.SetAlpha(1)
	ctx.SetLineCap("butt")
}

// ZoomToSign scales the canvas so the sign is centred in the viewport.
// signCXpx/signCYpx are the sign centre in CSS pixels.
// signWpx/signHpx are the sign board CSS pixel dimensions.
// scale is the zoom multiplier.
func ZoomToSign(canvasID string, signCXpx, signCYpx, signWpx, signHpx, scale float64) {
	win := js.Global()
	el := win.Get("document").Call("getElementById", canvasID)
	if el.IsNull() {
		return
	}
	vw := win.Get("innerWidth").Float()
	vh := win.Get("innerHeight").Float()

	// translate so the sign centre lands on the viewport centre.
	tx := vw/2 - scale*signCXpx
	ty := vh/2 - scale*signCYpx

	style := el.Get("style")
	style.Set("transformOrigin", "0 0")
	style.Set("transform", fmt.Sprintf("translate(%.2fpx,%.2fpx) scale(%.2f)", tx, ty, scale))

	// expose panel target dimensions to CSS
	SetCSSVar("--panel-w", fmt.Sprintf("%.0fpx", signWpx*scale))
	SetCSSVar("--panel-h", fmt.Sprintf("%.0fpx", signHpx*scale))
}

// ZoomReset removes the canvas zoom.
func ZoomReset(canvasID string) {
	el := js.Global().Get("document").Call("getElementById", canvasID)
	if el.IsNull() {
		return
	}
	style := el.Get("style")
	style.Set("transformOrigin", "0 0")
	style.Set("transform", "translate(0px,0px) scale(1)")
}

// UpdateSignPanel pushes the current member counts and i18n labels into the DOM panel.
// cfg holds localised strings sourced from Hugo data attributes.
func UpdateSignPanel(layout *domain.TreeLayout, cfg assets.SignConfig) {
	doc := js.Global().Get("document")
	el := doc.Call("getElementById", "sign-active")
	if !el.IsNull() {
		el.Set("textContent", js.ValueOf(layout.ActiveCount))
	}
	el = doc.Call("getElementById", "sign-roots")
	if !el.IsNull() {
		el.Set("textContent", js.ValueOf(layout.InactCount))
	}
	// Push localised labels into the panel so the DOM template can reference them.
	el = doc.Call("getElementById", "sign-label-active")
	if !el.IsNull() {
		el.Set("textContent", cfg.LabelActive)
	}
	el = doc.Call("getElementById", "sign-label-roots")
	if !el.IsNull() {
		el.Set("textContent", cfg.LabelRoots)
	}
}

// ShowSignPanel removes the hidden attribute from the sign panel element.
func ShowSignPanel() {
	doc := js.Global().Get("document")
	panel := doc.Call("getElementById", "sign-panel")
	if !panel.IsNull() {
		panel.Call("removeAttribute", "hidden")
	}
}

// HideSignPanel adds the hidden attribute to the sign panel element.
func HideSignPanel() {
	doc := js.Global().Get("document")
	panel := doc.Call("getElementById", "sign-panel")
	if !panel.IsNull() {
		panel.Call("setAttribute", "hidden", "")
	}
}

// SetCSSVar sets a CSS custom property on :root.
func SetCSSVar(name, value string) {
	js.Global().Get("document").Get("documentElement").
		Get("style").Call("setProperty", name, value)
}

// RemoveLoadingOverlay removes the #tree-loading DOM element.
func RemoveLoadingOverlay() {
	doc := js.Global().Get("document")
	el := doc.Call("getElementById", "tree-loading")
	if !el.IsNull() {
		el.Call("remove")
	}
}

func fontSize(h float64) string {
	if h < 10 {
		return "10"
	}
	if h > 32 {
		h = 32
	}
	return js.ValueOf(int(h)).String()
}
