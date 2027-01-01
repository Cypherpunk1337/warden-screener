package chartimg

import (
	"bytes"
	_ "embed"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math"
	"sort"
	"strconv"
	"sync"
	"time"

	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
	"golang.org/x/image/vector"
)

//go:embed fonts/manrope-500.ttf
var manropeMedium []byte

//go:embed fonts/manrope-600.ttf
var manropeSemiBold []byte

const (
	scale           = 2
	width           = 640 * scale
	height          = 360 * scale
	headerHeight    = 30 * scale
	timeAxisHeight  = 22 * scale
	volumeHeight    = 54 * scale
	volumeGap       = 6 * scale
	axisPadding     = 7 * scale
	pillHeight      = 16 * scale
	pillGap         = 1 * scale
	pillRadius      = 2 * scale
	badgeHeight     = 18 * scale
	badgePadding    = 6 * scale
	badgeMargin     = 6 * scale
	titleInset      = 10 * scale
	dashLength      = 2 * scale
	lineThickness   = 1 * scale
	wickThickness   = 1 * scale
	markerGap       = 5 * scale
	markerHeadSize  = 7 * scale
	markerStemSize  = 6 * scale
	markerTextGap   = 4 * scale
	tickTargetPx    = 46 * scale
	timeLabelMinPx  = 64 * scale
	rightOffsetBars = 14
	bodyRatio       = 0.76
	rangePadding    = 0.08
	volumeFill      = 0.9
	maxPriceDigits  = 8
	lumaThreshold   = 160
	axisFontSize    = 11 * scale
	badgeFontSize   = 12 * scale
	titleFontSize   = 13 * scale
	millisInMinute  = 60_000
	exactnessMargin = 1e-6
)

var (
	ColorUp    = color.NRGBA{R: 0x2f, G: 0xae, B: 0x6b, A: 255}
	ColorDown  = color.NRGBA{R: 0xd9, G: 0x55, B: 0x55, A: 255}
	ColorAlert = color.NRGBA{R: 0xf5, G: 0x9e, B: 0x0b, A: 255}
	ColorBid   = color.NRGBA{R: 34, G: 197, B: 94, A: 224}
	FillBid    = color.NRGBA{R: 34, G: 197, B: 94, A: 46}
	ColorAsk   = color.NRGBA{R: 239, G: 68, B: 68, A: 230}
	FillAsk    = color.NRGBA{R: 239, G: 68, B: 68, A: 46}

	background    = color.NRGBA{R: 0x16, G: 0x18, B: 0x1c, A: 255}
	axisText      = color.NRGBA{R: 0x9f, G: 0xa3, B: 0xaa, A: 255}
	titleText     = color.NRGBA{R: 241, G: 245, B: 249, A: 245}
	priceLineUp   = color.NRGBA{R: 0x22, G: 0xc5, B: 0x5e, A: 255}
	priceLineDown = color.NRGBA{R: 0xef, G: 0x44, B: 0x44, A: 255}
	volumeUp      = color.NRGBA{R: 34, G: 197, B: 94, A: 115}
	volumeDown    = color.NRGBA{R: 239, G: 68, B: 68, A: 115}

	timeStepsMinutes = []int64{1, 2, 5, 10, 15, 30, 60, 120, 240, 360, 720, 1440, 2880, 4320, 10080}
	niceMultipliers  = []float64{1, 2, 2.5, 5, 10}

	fontsOnce    sync.Once
	mediumFont   *opentype.Font
	semiBoldFont *opentype.Font
	fontsErr     error
)

var ErrNoCandles = errors.New("chartimg: no candles")

type Candle struct {
	OpenTime    int64
	Open        float64
	High        float64
	Low         float64
	Close       float64
	QuoteVolume float64
}

type PriceLine struct {
	Price     float64
	Color     color.NRGBA
	BadgeFill color.NRGBA
	Dashed    bool
	Badge     string
}

type PriceBand struct {
	From float64
	To   float64
	Fill color.NRGBA
}

type TrendLine struct {
	T1Ms  int64
	P1    float64
	T2Ms  int64
	P2    float64
	Color color.NRGBA
}

type Marker struct {
	OpenTime int64
	Above    bool
	Color    color.NRGBA
	Text     string
}

type Chart struct {
	Title      string
	IntervalMs int64
	Candles    []Candle
	Lines      []PriceLine
	Bands      []PriceBand
	Trends     []TrendLine
	Markers    []Marker
}

type pill struct {
	y    int
	text string
	fill color.NRGBA
}

type renderer struct {
	img       *image.RGBA
	raster    *vector.Rasterizer
	axisFace  font.Face
	badgeFace font.Face
	titleFace font.Face
}

type frame struct {
	plotRight int
	plotTop   int
	plotBot   int
	volTop    int
	volBot    int
	spacing   float64
	low       float64
	high      float64
	decimals  int
	firstOpen int64
	interval  int64
}

func Render(chart Chart) ([]byte, error) {
	if len(chart.Candles) == 0 {
		return nil, ErrNoCandles
	}
	r, err := newRenderer()
	if err != nil {
		return nil, err
	}
	defer r.close()

	f := r.layout(chart)
	r.rect(0, 0, width, height, background)
	r.drawBands(chart, f)
	r.drawVolume(chart, f)
	pills := r.collectPills(chart, f)
	r.drawPriceTicks(f, pills)
	r.drawTimeAxis(chart, f)
	r.drawCandles(chart, f)
	r.drawTrends(chart, f)
	r.drawLastPriceLine(chart, f)
	r.drawLines(chart, f)
	r.drawMarkers(chart, f)
	r.drawPills(f, pills)
	r.text(r.titleFace, chart.Title, titleInset, headerHeight/2, titleText)

	var buf bytes.Buffer
	if err := png.Encode(&buf, r.img); err != nil {
		return nil, fmt.Errorf("encode png: %w", err)
	}
	return buf.Bytes(), nil
}

func loadFonts() error {
	fontsOnce.Do(func() {
		if mediumFont, fontsErr = opentype.Parse(manropeMedium); fontsErr != nil {
			return
		}
		semiBoldFont, fontsErr = opentype.Parse(manropeSemiBold)
	})
	return fontsErr
}

func newFace(parsed *opentype.Font, size float64) (font.Face, error) {
	return opentype.NewFace(parsed, &opentype.FaceOptions{Size: size, DPI: 72, Hinting: font.HintingNone})
}

func newRenderer() (*renderer, error) {
	if err := loadFonts(); err != nil {
		return nil, fmt.Errorf("parse fonts: %w", err)
	}
	axisFace, err := newFace(mediumFont, axisFontSize)
	if err != nil {
		return nil, fmt.Errorf("axis face: %w", err)
	}
	badgeFace, err := newFace(semiBoldFont, badgeFontSize)
	if err != nil {
		return nil, fmt.Errorf("badge face: %w", err)
	}
	titleFace, err := newFace(semiBoldFont, titleFontSize)
	if err != nil {
		return nil, fmt.Errorf("title face: %w", err)
	}
	return &renderer{
		img:       image.NewRGBA(image.Rect(0, 0, width, height)),
		raster:    vector.NewRasterizer(width, height),
		axisFace:  axisFace,
		badgeFace: badgeFace,
		titleFace: titleFace,
	}, nil
}

func (r *renderer) close() {
	r.axisFace.Close()
	r.badgeFace.Close()
	r.titleFace.Close()
}

func (r *renderer) layout(chart Chart) frame {
	low, high := priceBounds(chart)
	decimals := priceDecimals(chart.Candles)
	axisWidth := 0
	for _, v := range []float64{low, high} {
		if w := r.measure(r.axisFace, formatPrice(v, decimals)); w > axisWidth {
			axisWidth = w
		}
	}
	axisWidth += axisPadding * 2
	plotRight := width - axisWidth
	volBot := height - timeAxisHeight
	volTop := volBot - volumeHeight
	return frame{
		plotRight: plotRight,
		plotTop:   headerHeight,
		plotBot:   volTop - volumeGap,
		volTop:    volTop,
		volBot:    volBot,
		spacing:   float64(plotRight) / float64(len(chart.Candles)+rightOffsetBars),
		low:       low,
		high:      high,
		decimals:  decimals,
		firstOpen: chart.Candles[0].OpenTime,
		interval:  chart.IntervalMs,
	}
}

func priceBounds(chart Chart) (float64, float64) {
	low, high := chart.Candles[0].Low, chart.Candles[0].High
	include := func(v float64) {
		low = math.Min(low, v)
		high = math.Max(high, v)
	}
	for _, c := range chart.Candles {
		include(c.Low)
		include(c.High)
	}
	for _, l := range chart.Lines {
		include(l.Price)
	}
	for _, b := range chart.Bands {
		include(b.From)
		include(b.To)
	}
	for _, t := range chart.Trends {
		include(t.valueAt(float64(chart.Candles[len(chart.Candles)-1].OpenTime)))
	}
	pad := (high - low) * rangePadding
	if pad == 0 {
		pad = math.Max(math.Abs(high)*rangePadding, exactnessMargin)
	}
	return low - pad, high + pad
}

func priceDecimals(candles []Candle) int {
	for d := 0; d < maxPriceDigits; d++ {
		pow := math.Pow10(d)
		exact := true
		for _, c := range candles {
			for _, v := range []float64{c.Open, c.High, c.Low, c.Close} {
				if math.Abs(v*pow-math.Round(v*pow)) > exactnessMargin {
					exact = false
				}
			}
		}
		if exact {
			return d
		}
	}
	return maxPriceDigits
}

func formatPrice(v float64, decimals int) string {
	return strconv.FormatFloat(v, 'f', decimals, 64)
}

func (t TrendLine) valueAt(ms float64) float64 {
	if t.T1Ms == t.T2Ms {
		return t.P1
	}
	return t.P1 + (t.P2-t.P1)*(ms-float64(t.T1Ms))/float64(t.T2Ms-t.T1Ms)
}

func (f frame) priceYExact(price float64) float64 {
	ratio := (f.high - price) / (f.high - f.low)
	return float64(f.plotTop) + ratio*float64(f.plotBot-f.plotTop)
}

func (f frame) priceY(price float64) int {
	return int(math.Round(f.priceYExact(price)))
}

func (f frame) timeX(ms float64) float64 {
	return ((ms-float64(f.firstOpen))/float64(f.interval) + 0.5) * f.spacing
}

func (f frame) xTime(x float64) float64 {
	return float64(f.firstOpen) + (x/f.spacing-0.5)*float64(f.interval)
}

func (f frame) barX(index int) int {
	return int(math.Round((float64(index) + 0.5) * f.spacing))
}

func (f frame) bodyWidth() int {
	body := int(f.spacing * bodyRatio)
	if body < wickThickness {
		return wickThickness
	}
	if (body-wickThickness)%2 != 0 {
		body--
	}
	return body
}

func (r *renderer) rect(x0, y0, x1, y1 int, c color.NRGBA) {
	draw.Draw(r.img, image.Rect(x0, y0, x1, y1), image.NewUniform(c), image.Point{}, draw.Over)
}

func (r *renderer) polygon(points [][2]float32, c color.NRGBA) {
	r.raster.Reset(width, height)
	r.raster.MoveTo(points[0][0], points[0][1])
	for _, p := range points[1:] {
		r.raster.LineTo(p[0], p[1])
	}
	r.raster.ClosePath()
	r.raster.Draw(r.img, r.img.Bounds(), image.NewUniform(c), image.Point{})
}

func (r *renderer) roundRect(x0, y0, x1, y1, radius int, c color.NRGBA) {
	left, top, right, bottom, rad := float32(x0), float32(y0), float32(x1), float32(y1), float32(radius)
	r.raster.Reset(width, height)
	r.raster.MoveTo(left+rad, top)
	r.raster.LineTo(right-rad, top)
	r.raster.QuadTo(right, top, right, top+rad)
	r.raster.LineTo(right, bottom-rad)
	r.raster.QuadTo(right, bottom, right-rad, bottom)
	r.raster.LineTo(left+rad, bottom)
	r.raster.QuadTo(left, bottom, left, bottom-rad)
	r.raster.LineTo(left, top+rad)
	r.raster.QuadTo(left, top, left+rad, top)
	r.raster.ClosePath()
	r.raster.Draw(r.img, r.img.Bounds(), image.NewUniform(c), image.Point{})
}

func (r *renderer) horizontal(x0, x1, y int, c color.NRGBA, dashed bool) {
	top := y - lineThickness/2
	if !dashed {
		r.rect(x0, top, x1, top+lineThickness, c)
		return
	}
	for x := x0; x < x1; x += dashLength * 2 {
		r.rect(x, top, min(x+dashLength, x1), top+lineThickness, c)
	}
}

func (r *renderer) measure(face font.Face, text string) int {
	return font.MeasureString(face, text).Ceil()
}

func (r *renderer) text(face font.Face, text string, x, centerY int, c color.NRGBA) {
	metrics := face.Metrics()
	baseline := centerY + (metrics.Ascent-metrics.Descent).Ceil()/2
	d := font.Drawer{Dst: r.img, Src: image.NewUniform(c), Face: face, Dot: fixed.P(x, baseline)}
	d.DrawString(text)
}

func (r *renderer) drawBands(chart Chart, f frame) {
	for _, b := range chart.Bands {
		y0, y1 := f.priceY(b.From), f.priceY(b.To)
		if y0 > y1 {
			y0, y1 = y1, y0
		}
		r.rect(0, y0, f.plotRight, max(y1, y0+lineThickness), b.Fill)
	}
}

func (r *renderer) drawVolume(chart Chart, f frame) {
	maxVolume := 0.0
	for _, c := range chart.Candles {
		maxVolume = math.Max(maxVolume, c.QuoteVolume)
	}
	if maxVolume <= 0 {
		return
	}
	body := f.bodyWidth()
	usable := float64(f.volBot-f.volTop) * volumeFill
	for i, c := range chart.Candles {
		barHeight := max(int(c.QuoteVolume/maxVolume*usable), 1)
		fill := volumeUp
		if c.Close < c.Open {
			fill = volumeDown
		}
		x := f.barX(i)
		r.rect(x-body/2, f.volBot-barHeight, x-body/2+body, f.volBot, fill)
	}
}

func (r *renderer) collectPills(chart Chart, f frame) []pill {
	last := chart.Candles[len(chart.Candles)-1]
	lastFill := priceLineUp
	if last.Close < last.Open {
		lastFill = priceLineDown
	}
	pills := []pill{{y: f.priceY(last.Close), text: formatPrice(last.Close, f.decimals), fill: lastFill}}
	for _, l := range chart.Lines {
		fill := l.Color
		fill.A = 255
		pills = append(pills, pill{y: f.priceY(l.Price), text: formatPrice(l.Price, f.decimals), fill: fill})
	}
	sort.Slice(pills, func(i, j int) bool { return pills[i].y < pills[j].y })
	for i := 1; i < len(pills); i++ {
		if minY := pills[i-1].y + pillHeight + pillGap; pills[i].y < minY {
			pills[i].y = minY
		}
	}
	return pills
}

func (r *renderer) drawPriceTicks(f frame, pills []pill) {
	step := niceStep((f.high-f.low)/float64(max((f.plotBot-f.plotTop)/tickTargetPx, 1)), math.Pow10(-f.decimals))
	for k := math.Ceil(f.low / step); k*step <= f.high; k++ {
		v := k * step
		y := f.priceY(v)
		covered := false
		for _, p := range pills {
			if y > p.y-pillHeight && y < p.y+pillHeight {
				covered = true
			}
		}
		if covered {
			continue
		}
		r.text(r.axisFace, formatPrice(v, f.decimals), f.plotRight+axisPadding, y, axisText)
	}
}

func niceStep(raw, minimum float64) float64 {
	magnitude := math.Pow10(int(math.Floor(math.Log10(raw))))
	normalized := raw / magnitude
	step := magnitude * niceMultipliers[len(niceMultipliers)-1]
	for _, m := range niceMultipliers {
		if m >= normalized {
			step = m * magnitude
			break
		}
	}
	return math.Max(step, minimum)
}

func (r *renderer) drawTimeAxis(chart Chart, f frame) {
	pxPerMinute := f.spacing * millisInMinute / float64(chart.IntervalMs)
	stepMinutes := timeStepsMinutes[len(timeStepsMinutes)-1]
	for _, candidate := range timeStepsMinutes {
		if float64(candidate)*pxPerMinute >= timeLabelMinPx {
			stepMinutes = candidate
			break
		}
	}
	stepMs := stepMinutes * millisInMinute
	centerY := f.volBot + timeAxisHeight/2
	for i, c := range chart.Candles {
		if c.OpenTime%stepMs != 0 {
			continue
		}
		label := formatTime(c.OpenTime)
		w := r.measure(r.axisFace, label)
		x := f.barX(i) - w/2
		if x < 0 || x+w > f.plotRight {
			continue
		}
		r.text(r.axisFace, label, x, centerY, axisText)
	}
	r.text(r.axisFace, "UTC", f.plotRight+axisPadding, centerY, axisText)
}

func formatTime(openTimeMs int64) string {
	t := time.UnixMilli(openTimeMs).UTC()
	if t.Hour() == 0 && t.Minute() == 0 {
		return t.Format("02.01")
	}
	return t.Format("15:04")
}

func (r *renderer) drawCandles(chart Chart, f frame) {
	body := f.bodyWidth()
	for i, c := range chart.Candles {
		fill := ColorUp
		if c.Close < c.Open {
			fill = ColorDown
		}
		x := f.barX(i)
		r.rect(x-wickThickness/2, f.priceY(c.High), x-wickThickness/2+wickThickness, f.priceY(c.Low)+1, fill)
		top, bottom := f.priceY(math.Max(c.Open, c.Close)), f.priceY(math.Min(c.Open, c.Close))
		r.rect(x-body/2, top, x-body/2+body, max(bottom, top+lineThickness), fill)
	}
}

func (r *renderer) drawTrends(chart Chart, f frame) {
	for _, t := range chart.Trends {
		x0 := math.Max(f.timeX(float64(t.T1Ms)), 0)
		x1 := float64(f.plotRight)
		y0, y1 := f.priceYExact(t.valueAt(f.xTime(x0))), f.priceYExact(t.valueAt(f.xTime(x1)))
		x0, y0, x1, y1, visible := clipVertical(x0, y0, x1, y1, float64(f.plotTop), float64(f.plotBot))
		if !visible {
			continue
		}
		dx, dy := x1-x0, y1-y0
		length := math.Hypot(dx, dy)
		if length == 0 {
			continue
		}
		nx, ny := -dy/length*lineThickness/2, dx/length*lineThickness/2
		r.polygon([][2]float32{
			{float32(x0 + nx), float32(y0 + ny)},
			{float32(x1 + nx), float32(y1 + ny)},
			{float32(x1 - nx), float32(y1 - ny)},
			{float32(x0 - nx), float32(y0 - ny)},
		}, t.Color)
	}
}

func clipVertical(x0, y0, x1, y1, top, bottom float64) (float64, float64, float64, float64, bool) {
	if (y0 < top && y1 < top) || (y0 > bottom && y1 > bottom) {
		return 0, 0, 0, 0, false
	}
	xAt := func(y float64) float64 { return x0 + (y-y0)*(x1-x0)/(y1-y0) }
	cx0, cy0, cx1, cy1 := x0, y0, x1, y1
	if y0 < top {
		cx0, cy0 = xAt(top), top
	} else if y0 > bottom {
		cx0, cy0 = xAt(bottom), bottom
	}
	if y1 < top {
		cx1, cy1 = xAt(top), top
	} else if y1 > bottom {
		cx1, cy1 = xAt(bottom), bottom
	}
	return cx0, cy0, cx1, cy1, true
}

func (r *renderer) drawLastPriceLine(chart Chart, f frame) {
	last := chart.Candles[len(chart.Candles)-1]
	line := priceLineUp
	if last.Close < last.Open {
		line = priceLineDown
	}
	r.horizontal(0, f.plotRight, f.priceY(last.Close), line, true)
}

func (r *renderer) drawLines(chart Chart, f frame) {
	for _, l := range chart.Lines {
		y := f.priceY(l.Price)
		end := f.plotRight
		if l.Badge != "" {
			badgeWidth := r.measure(r.badgeFace, l.Badge) + badgePadding*2
			right := f.plotRight - badgeMargin
			left := right - badgeWidth
			top := max(y-badgeHeight/2, f.plotTop)
			r.rect(left, top, right, top+badgeHeight, l.BadgeFill)
			r.rect(left, top, right, top+lineThickness, l.Color)
			r.rect(left, top+badgeHeight-lineThickness, right, top+badgeHeight, l.Color)
			r.rect(left, top, left+lineThickness, top+badgeHeight, l.Color)
			r.rect(right-lineThickness, top, right, top+badgeHeight, l.Color)
			r.text(r.badgeFace, l.Badge, left+badgePadding, top+badgeHeight/2, titleText)
			end = left
		}
		r.horizontal(0, end, y, l.Color, l.Dashed)
	}
}

func (r *renderer) drawMarkers(chart Chart, f frame) {
	for _, m := range chart.Markers {
		index := sort.Search(len(chart.Candles), func(i int) bool { return chart.Candles[i].OpenTime >= m.OpenTime })
		if index == len(chart.Candles) || chart.Candles[index].OpenTime != m.OpenTime {
			continue
		}
		c := chart.Candles[index]
		x := float32(f.barX(index))
		head, stem := float32(markerHeadSize), float32(markerStemSize)
		var tip, base, end float32
		var textY int
		if m.Above {
			tip = float32(f.priceY(c.High) - markerGap)
			base, end = tip-head, tip-head-stem
			textY = int(end) - markerTextGap - pillHeight/2
		} else {
			tip = float32(f.priceY(c.Low) + markerGap)
			base, end = tip+head, tip+head+stem
			textY = int(end) + markerTextGap + pillHeight/2
		}
		r.polygon([][2]float32{{x, tip}, {x + head*0.75, base}, {x - head*0.75, base}}, m.Color)
		r.polygon([][2]float32{{x - head*0.22, base}, {x + head*0.22, base}, {x + head*0.22, end}, {x - head*0.22, end}}, m.Color)
		if m.Text == "" {
			continue
		}
		w := r.measure(r.badgeFace, m.Text)
		textX := max(min(int(x)-w/2, f.plotRight-w), 0)
		r.text(r.badgeFace, m.Text, textX, textY, m.Color)
	}
}

func (r *renderer) drawPills(f frame, pills []pill) {
	for _, p := range pills {
		top := p.y - pillHeight/2
		r.roundRect(f.plotRight, top, width, top+pillHeight, pillRadius, p.fill)
		r.text(r.axisFace, p.text, f.plotRight+axisPadding, p.y, contrastText(p.fill))
	}
}

func contrastText(fill color.NRGBA) color.NRGBA {
	luma := 0.299*float64(fill.R) + 0.587*float64(fill.G) + 0.114*float64(fill.B)
	if luma > lumaThreshold {
		return color.NRGBA{A: 255}
	}
	return color.NRGBA{R: 255, G: 255, B: 255, A: 255}
}
