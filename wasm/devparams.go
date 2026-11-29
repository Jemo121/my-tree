//go:build js && wasm

package main

import (
	"strings"
	"syscall/js"

	"eguia.me/wasm/internal/domain"
)

// applyWeatherURL reads ?weather=<type>&intensity=<level>&lock=<0|1> from the
// page URL and forces that weather state on w. If lock is omitted it defaults
// to true (the type stays fixed). Pass lock=0 to let the timer cycle normally.
//
// Valid weather values: sunny, cloudy, rainy, windy, snowy, foggy
// Valid intensity values: low, medium (or med), high
// Example: ?weather=foggy&intensity=high
func applyWeatherURL(w *domain.WeatherState) {
	search := js.Global().Get("location").Get("search").String()
	if len(search) <= 1 {
		return
	}
	params := js.Global().Get("URLSearchParams").New(search)

	wval := params.Call("get", "weather")
	if wval.IsNull() {
		return
	}

	weatherTypes := map[string]domain.WeatherType{
		"sunny":  domain.WeatherSunny,
		"cloudy": domain.WeatherCloudy,
		"rainy":  domain.WeatherRainy,
		"windy":  domain.WeatherWindy,
		"snowy":  domain.WeatherSnowy,
		"foggy":  domain.WeatherFoggy,
	}
	wt, ok := weatherTypes[strings.ToLower(wval.String())]
	if !ok {
		return
	}

	intensity := w.Intensity
	if ival := params.Call("get", "intensity"); !ival.IsNull() {
		intensityLevels := map[string]domain.WeatherIntensity{
			"low":    domain.IntensityLow,
			"medium": domain.IntensityMedium,
			"med":    domain.IntensityMedium,
			"high":   domain.IntensityHigh,
		}
		if iv, ok2 := intensityLevels[strings.ToLower(ival.String())]; ok2 {
			intensity = iv
		}
	}

	lock := true
	if lval := params.Call("get", "lock"); !lval.IsNull() && lval.String() == "0" {
		lock = false
	}

	w.ForceWeather(wt, intensity, lock)
}
