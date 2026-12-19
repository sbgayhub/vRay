// icongen 生成 vRay 的应用图标与系统托盘图标。
// 用法：go run ./tools/icongen -out <仓库根目录>
package main

import (
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"sync"
)

const supersample = 4

type linearColor struct {
	red, green, blue float64
}

type vec2 struct {
	px, py float64
}

type palette struct {
	bgTopLeft     linearColor
	bgMid         linearColor
	bgBottomRight linearColor
	tipGlow       linearColor
	shadow        linearColor
	facetStart    linearColor
	facetEnd      linearColor
	crease        linearColor
	wingBase      linearColor
	wingTip       linearColor
	rimTop        linearColor
	rimBottom     linearColor
}

type badgeOptions struct {
	halfExtent float64
	template   bool
}

var (
	brandPal = palette{
		bgTopLeft:     srgbHex(56, 138, 255),
		bgMid:         srgbHex(34, 92, 232),
		bgBottomRight: srgbHex(15, 31, 84),
		tipGlow:       srgbHex(56, 217, 248),
		shadow:        srgbHex(6, 15, 48),
		facetStart:    srgbHex(56, 189, 248),
		facetEnd:      srgbHex(165, 243, 252),
		crease:        srgbHex(14, 116, 190),
		wingBase:      srgbHex(232, 242, 255),
		wingTip:       srgbHex(255, 255, 255),
		rimTop:        srgbHex(255, 255, 255),
		rimBottom:     srgbHex(125, 211, 252),
	}
	idlePal = palette{
		bgTopLeft:     srgbHex(123, 139, 161),
		bgMid:         srgbHex(82, 96, 117),
		bgBottomRight: srgbHex(37, 48, 65),
		tipGlow:       srgbHex(148, 163, 184),
		shadow:        srgbHex(15, 23, 42),
		facetStart:    srgbHex(148, 163, 184),
		facetEnd:      srgbHex(226, 232, 240),
		crease:        srgbHex(51, 65, 85),
		wingBase:      srgbHex(241, 245, 249),
		wingTip:       srgbHex(255, 255, 255),
		rimTop:        srgbHex(255, 255, 255),
		rimBottom:     srgbHex(203, 213, 225),
	}
	activePal = palette{
		bgTopLeft:     srgbHex(52, 211, 153),
		bgMid:         srgbHex(16, 185, 129),
		bgBottomRight: srgbHex(6, 95, 70),
		tipGlow:       srgbHex(110, 231, 183),
		shadow:        srgbHex(2, 44, 34),
		facetStart:    srgbHex(110, 231, 183),
		facetEnd:      srgbHex(209, 250, 229),
		crease:        srgbHex(4, 120, 87),
		wingBase:      srgbHex(236, 253, 245),
		wingTip:       srgbHex(255, 255, 255),
		rimTop:        srgbHex(255, 255, 255),
		rimBottom:     srgbHex(167, 243, 208),
	}
	startingPal = palette{
		bgTopLeft:     srgbHex(251, 191, 36),
		bgMid:         srgbHex(245, 158, 11),
		bgBottomRight: srgbHex(146, 64, 14),
		tipGlow:       srgbHex(253, 230, 138),
		shadow:        srgbHex(69, 26, 3),
		facetStart:    srgbHex(252, 211, 77),
		facetEnd:      srgbHex(254, 243, 199),
		crease:        srgbHex(180, 83, 9),
		wingBase:      srgbHex(255, 251, 235),
		wingTip:       srgbHex(255, 255, 255),
		rimTop:        srgbHex(255, 255, 255),
		rimBottom:     srgbHex(253, 230, 138),
	}
	failedPal = palette{
		bgTopLeft:     srgbHex(248, 113, 113),
		bgMid:         srgbHex(239, 68, 68),
		bgBottomRight: srgbHex(127, 29, 29),
		tipGlow:       srgbHex(252, 165, 165),
		shadow:        srgbHex(69, 10, 10),
		facetStart:    srgbHex(252, 165, 165),
		facetEnd:      srgbHex(254, 226, 226),
		crease:        srgbHex(185, 28, 28),
		wingBase:      srgbHex(254, 242, 242),
		wingTip:       srgbHex(255, 255, 255),
		rimTop:        srgbHex(255, 255, 255),
		rimBottom:     srgbHex(254, 202, 202),
	}

	aeroMainWing = []vec2{
		{0.208, 0.330},
		{0.352, 0.330},
		{0.474, 0.548},
		{0.680, 0.242},
		{0.806, 0.208},
		{0.478, 0.772},
	}
	aeroFacet = []vec2{
		{0.474, 0.548},
		{0.806, 0.208},
		{0.625, 0.618},
		{0.478, 0.772},
	}
)

func main() {
	out := flag.String("out", ".", "仓库根目录，图标写入其 resources 与 internal/shell/icons")
	flag.Parse()
	root := *out

	if err := writeIcon(filepath.Join(root, "resources", "icon.png"), 1024, brandPal, badgeOptions{
		halfExtent: 0.472,
	}); err != nil {
		exit(err)
	}
	if err := writeIcon(filepath.Join(root, "resources", "tray.png"), 32, brandPal, badgeOptions{
		halfExtent: 0.488,
	}); err != nil {
		exit(err)
	}
	if err := writeIcon(filepath.Join(root, "resources", "tray-template.png"), 32, palette{}, badgeOptions{
		halfExtent: 0.488,
		template:   true,
	}); err != nil {
		exit(err)
	}
	states := []struct {
		name string
		pal  palette
	}{
		{"tray-idle", idlePal},
		{"tray-active", activePal},
		{"tray-starting", startingPal},
		{"tray-failed", failedPal},
	}
	for _, state := range states {
		path := filepath.Join(root, "internal", "shell", "icons", state.name+".png")
		if err := writeIcon(path, 32, state.pal, badgeOptions{
			halfExtent: 0.488,
		}); err != nil {
			exit(err)
		}
	}
	fmt.Println("图标已生成：resources/icon.png、tray.png、tray-template.png、internal/shell/icons/*.png")
}

func exit(err error) {
	fmt.Fprintln(os.Stderr, "生成图标失败：", err)
	os.Exit(1)
}

func writeIcon(path string, size int, pal palette, opts badgeOptions) error {
	img := renderBadge(size, pal, opts)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	file, err := os.Create(path)
	if err != nil {
		return err
	}
	defer file.Close()
	encoder := png.Encoder{CompressionLevel: png.BestCompression}
	return encoder.Encode(file, img)
}

func renderBadge(size int, pal palette, opts badgeOptions) *image.NRGBA {
	out := image.NewNRGBA(image.Rect(0, 0, size, size))
	fsize := float64(size)
	workers := runtime.NumCPU()
	rowsPerWorker := (size + workers - 1) / workers
	var waitGroup sync.WaitGroup

	for worker := 0; worker < workers; worker++ {
		rowStart := worker * rowsPerWorker
		rowEnd := min(size, rowStart+rowsPerWorker)
		if rowStart >= rowEnd {
			continue
		}
		waitGroup.Add(1)
		go func(startY, endY int) {
			defer waitGroup.Done()
			invSample := 1.0 / float64(supersample)
			sampleCount := float64(supersample * supersample)
			for row := startY; row < endY; row++ {
				for colIdx := 0; colIdx < size; colIdx++ {
					var accR, accG, accB, accA float64
					for subY := 0; subY < supersample; subY++ {
						for subX := 0; subX < supersample; subX++ {
							coordU := (float64(colIdx) + (float64(subX)+0.5)*invSample) / fsize
							coordV := (float64(row) + (float64(subY)+0.5)*invSample) / fsize
							sampleCol, sampleAlpha := shadeSample(coordU, coordV, fsize, pal, opts)
							accR += sampleCol.red * sampleAlpha
							accG += sampleCol.green * sampleAlpha
							accB += sampleCol.blue * sampleAlpha
							accA += sampleAlpha
						}
					}
					alpha := clamp01(accA / sampleCount)
					if alpha <= 1e-5 {
						continue
					}
					out.SetNRGBA(colIdx, row, color.NRGBA{
						R: uint8(math.Round(linearToSRGB(accR/accA) * 255)),
						G: uint8(math.Round(linearToSRGB(accG/accA) * 255)),
						B: uint8(math.Round(linearToSRGB(accB/accA) * 255)),
						A: uint8(math.Round(alpha * 255)),
					})
				}
			}
		}(rowStart, rowEnd)
	}
	waitGroup.Wait()
	return out
}

func shadeSample(coordU, coordV, size float64, pal palette, opts badgeOptions) (linearColor, float64) {
	centered := vec2{coordU - 0.5, coordV - 0.5}
	scale := opts.halfExtent / 0.472
	scaledCentered := vec2{centered.px / scale, centered.py / scale}
	distSquircle := sdSquircle(scaledCentered, 0.472, 4.8) * scale
	tileAlpha := coverageAA(distSquircle, size)
	if tileAlpha <= 0 {
		return linearColor{}, 0
	}

	localUV := vec2{0.5 + scaledCentered.px, 0.5 + scaledCentered.py}
	cornerRadius := 0.017
	distMain := (sdPolygon(localUV, aeroMainWing) - cornerRadius) * scale
	distFacet := (sdPolygon(localUV, aeroFacet) - cornerRadius*0.85) * scale

	if opts.template {
		borderWidth := 0.062
		outerAlpha := tileAlpha
		innerMask := coverageAA(distSquircle+borderWidth, size)
		ringAlpha := clamp01(outerAlpha - innerMask)
		mainAlpha := coverageAA(distMain, size)
		facetAlpha := coverageAA(distFacet, size) * (1.0 - mainAlpha) * 0.46
		markAlpha := clamp01(mainAlpha + facetAlpha)
		return linearColor{}, clamp01(math.Max(ringAlpha, markAlpha*outerAlpha))
	}

	diag := clamp01((localUV.px*0.58 + localUV.py*0.72) / 1.30)
	bg := mixLinear(pal.bgTopLeft, pal.bgMid, smoothstep(0.0, 0.52, diag))
	bg = mixLinear(bg, pal.bgBottomRight, smoothstep(0.42, 1.0, diag))

	tipDist := hypotVec(vec2{localUV.px - 0.76, localUV.py - 0.22})
	bg = addLinear(bg, pal.tipGlow, 0.26*math.Exp(-tipDist*tipDist/(2*0.28*0.28)))

	shadowPos := vec2{localUV.px - 0.004, localUV.py - 0.026}
	distShadow := smoothMin(
		sdPolygon(shadowPos, aeroMainWing)-cornerRadius,
		sdPolygon(shadowPos, aeroFacet)-cornerRadius*0.85,
		0.015,
	)
	shadowFactor := math.Exp(-math.Pow(math.Max(distShadow, 0)/0.050, 1.6))
	bg = mixLinear(bg, pal.shadow, 0.44*shadowFactor)

	alphaFacet := coverageAA(distFacet, size)
	if alphaFacet > 0 {
		facetT := clamp01((0.78 - localUV.py) / 0.56)
		facetCol := mixLinear(pal.facetStart, pal.facetEnd, facetT)
		seam := math.Exp(-math.Pow(math.Max(distMain/scale, 0)/0.028, 1.4))
		facetCol = mixLinear(facetCol, pal.crease, 0.48*seam)
		bg = blendOver(bg, facetCol, alphaFacet*0.78)
	}

	alphaMain := coverageAA(distMain, size)
	if alphaMain > 0 {
		wingT := clamp01((0.76 - localUV.py) / 0.55)
		wingCol := mixLinear(pal.wingBase, pal.wingTip, smoothstep(0.0, 0.65, wingT))
		inwardMain := -distMain
		rimWidth := math.Max(1.3/1024.0, 0.9/size)
		if inwardMain > 0 && inwardMain < rimWidth*2.4 {
			profile := math.Exp(-math.Pow((inwardMain-rimWidth*0.5)/(rimWidth*0.55), 2))
			wingCol = blendOver(wingCol, pal.wingTip, profile*0.60)
		}
		bg = blendOver(bg, wingCol, alphaMain)
	}

	bg = applyGlassRim(bg, scaledCentered, distSquircle, size, pal.rimTop, pal.rimBottom, 0.36, 0.20)
	return bg, tileAlpha
}

func applyGlassRim(base linearColor, pos vec2, distSquircle, size float64, topCol, bottomCol linearColor, topStrength, bottomStrength float64) linearColor {
	rimWidth := math.Max(1.8/1024.0, 1.0/size)
	inward := -distSquircle
	if inward > 0 && inward < rimWidth*3.0 {
		profile := math.Exp(-math.Pow((inward-rimWidth*0.55)/(rimWidth*0.55), 2.0))
		dirTop := clamp01((-pos.px*0.45 - pos.py*0.85 + 0.35) / 0.85)
		dirBottom := clamp01((pos.px*0.35 + pos.py*0.85 - 0.15) / 0.85)
		base = blendOver(base, topCol, profile*dirTop*topStrength)
		base = blendOver(base, bottomCol, profile*dirBottom*bottomStrength)
	}
	return base
}

func sdSquircle(pos vec2, halfExtent, exponent float64) float64 {
	absX := math.Abs(pos.px)
	absY := math.Abs(pos.py)
	if absX < 1e-7 && absY < 1e-7 {
		return -halfExtent
	}
	powX := math.Pow(absX, exponent)
	powY := math.Pow(absY, exponent)
	sumPow := powX + powY
	radius := math.Pow(sumPow, 1.0/exponent)
	gradX := math.Pow(absX, exponent-1)
	gradY := math.Pow(absY, exponent-1)
	grad := math.Hypot(gradX, gradY) / math.Pow(sumPow, 1.0-1.0/exponent)
	if grad < 1e-7 {
		return radius - halfExtent
	}
	return (radius - halfExtent) / grad
}

func sdPolygon(pos vec2, vertices []vec2) float64 {
	count := len(vertices)
	firstDelta := subVec(pos, vertices[0])
	minDistSq := dotVec(firstDelta, firstDelta)
	sign := 1.0
	prevIdx := count - 1
	for idx := 0; idx < count; idx++ {
		edge := subVec(vertices[prevIdx], vertices[idx])
		rel := subVec(pos, vertices[idx])
		edgeLenSq := dotVec(edge, edge)
		var proj float64
		if edgeLenSq > 0 {
			proj = clamp01(dotVec(rel, edge) / edgeLenSq)
		}
		closest := subVec(rel, mulVec(edge, proj))
		distSq := dotVec(closest, closest)
		if distSq < minDistSq {
			minDistSq = distSq
		}
		cond1 := pos.py >= vertices[idx].py
		cond2 := pos.py < vertices[prevIdx].py
		cond3 := edge.px*rel.py > edge.py*rel.px
		if (cond1 && cond2 && cond3) || (!cond1 && !cond2 && !cond3) {
			sign = -sign
		}
		prevIdx = idx
	}
	return sign * math.Sqrt(minDistSq)
}

func coverageAA(dist, size float64) float64 {
	return smoothstep(0.65, -0.65, dist*size)
}

func smoothMin(valA, valB, radius float64) float64 {
	if radius <= 0 {
		return math.Min(valA, valB)
	}
	factor := math.Max(radius-math.Abs(valA-valB), 0.0) / radius
	return math.Min(valA, valB) - factor*factor*radius*0.25
}

func smoothstep(edge0, edge1, val float64) float64 {
	if edge0 == edge1 {
		if val < edge0 {
			return 0
		}
		return 1
	}
	factor := clamp01((val - edge0) / (edge1 - edge0))
	return factor * factor * (3 - 2*factor)
}

func srgbToLinear(channel float64) float64 {
	if channel <= 0.04045 {
		return channel / 12.92
	}
	return math.Pow((channel+0.055)/1.055, 2.4)
}

func linearToSRGB(channel float64) float64 {
	channel = clamp01(channel)
	if channel <= 0.0031308 {
		return channel * 12.92
	}
	return 1.055*math.Pow(channel, 1.0/2.4) - 0.055
}

func srgbHex(red, green, blue uint8) linearColor {
	return linearColor{
		red:   srgbToLinear(float64(red) / 255.0),
		green: srgbToLinear(float64(green) / 255.0),
		blue:  srgbToLinear(float64(blue) / 255.0),
	}
}

func mixLinear(colorA, colorB linearColor, factor float64) linearColor {
	factor = clamp01(factor)
	return linearColor{
		red:   colorA.red + (colorB.red-colorA.red)*factor,
		green: colorA.green + (colorB.green-colorA.green)*factor,
		blue:  colorA.blue + (colorB.blue-colorA.blue)*factor,
	}
}

func addLinear(base, glow linearColor, scale float64) linearColor {
	return linearColor{
		red:   base.red + glow.red*scale,
		green: base.green + glow.green*scale,
		blue:  base.blue + glow.blue*scale,
	}
}

func blendOver(dst, src linearColor, alpha float64) linearColor {
	alpha = clamp01(alpha)
	return linearColor{
		red:   dst.red*(1-alpha) + src.red*alpha,
		green: dst.green*(1-alpha) + src.green*alpha,
		blue:  dst.blue*(1-alpha) + src.blue*alpha,
	}
}

func subVec(vecA, vecB vec2) vec2          { return vec2{vecA.px - vecB.px, vecA.py - vecB.py} }
func mulVec(vecA vec2, scale float64) vec2 { return vec2{vecA.px * scale, vecA.py * scale} }
func dotVec(vecA, vecB vec2) float64       { return vecA.px*vecB.px + vecA.py*vecB.py }
func hypotVec(vecA vec2) float64           { return math.Hypot(vecA.px, vecA.py) }

func clamp01(val float64) float64 {
	return math.Max(0, math.Min(1, val))
}
