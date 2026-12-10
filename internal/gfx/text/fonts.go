package text

import (
	"bytes"
	"errors"
	"os"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/go-text/typesetting/font"
	ot "github.com/go-text/typesetting/font/opentype"
	"github.com/go-text/typesetting/font/opentype/tables"
	"github.com/masterkeysrd/kite/gfx/style"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/gobolditalic"
	"golang.org/x/image/font/gofont/goitalic"
	"golang.org/x/image/font/gofont/gomono"
	"golang.org/x/image/font/gofont/goregular"
)

type FontID uint32

type fontOrigin struct {
	path      string
	faceIndex int
	data      []byte // set only for in-memory/embedded fonts; nil for path-backed system fonts!
}

type fontSource struct {
	font      *font.Font
	loadHints func() *hintedFont
	origin    fontOrigin
	// full lazily parses the face including gvar. It is set only when font
	// was parsed through a [tableFilter] that hid gvar.
	full func() *font.Font
	// numGlyphs is the face's glyph count from maxp. Glyph IDs at or above it
	// are invalid; native rasterizers don't all reject them (DirectWrite
	// draws one anyway), so RasterizeGlyph checks it first.
	numGlyphs int
}

func (source fontSource) hintedFont() *hintedFont {
	if source.loadHints == nil {
		return nil
	}
	return source.loadHints()
}

// rasterFont returns the font to read outlines from at variation
// coordinates: the full font when gvar was hidden from source.font.
func (source fontSource) rasterFont() *font.Font {
	if source.full != nil {
		if full := source.full(); full != nil {
			return full
		}
	}
	return source.font
}

func readFontSource(loader *ot.Loader, origin fontOrigin, hidden bool) (fontSource, error) {
	parsed, err := font.NewFont(loader)
	if err != nil {
		return fontSource{}, err
	}
	source := fontSource{
		font:      parsed,
		loadHints: hintSource(loader, origin),
		origin:    origin,
		numGlyphs: glyphCount(loader),
	}
	if hidden {
		source.full = lazyFullFont(origin)
	}
	return source, nil
}

// glyphCount reads numGlyphs from the face's maxp table, or returns 0 when
// it can't be read, which disables the range check.
func glyphCount(loader *ot.Loader) int {
	raw, err := loader.RawTable(ot.MustNewTag("maxp"))
	if err != nil {
		return 0
	}
	maxp, _, err := tables.ParseMaxp(raw)
	if err != nil {
		return 0
	}
	return int(maxp.NumGlyphs)
}

func readSingleFont(data []byte) (fontSource, error) {
	loader, err := ot.NewLoader(bytes.NewReader(data))
	if err != nil {
		return fontSource{}, err
	}
	return readFontSource(loader, fontOrigin{data: data}, false)
}

type fontRecord struct {
	fontSource
	id          FontID
	weight      style.FontWeight
	italic      bool
	isColor     bool
	weights     map[style.FontWeight]*fontRecord
	rasterMu    sync.Mutex
	rasterFace  *font.Face
	rasterSize  float32
	native      nativeFace
	nativeTried bool
}

func (record *fontRecord) ensureNativeFace() nativeFace {
	if !record.nativeTried {
		record.nativeTried = true
		if nf := openNativeFace(record.origin, record.weight, record.italic, record.isColor); nf != nil {
			record.native = nf
			runtime.AddCleanup(record, func(f nativeFace) {
				f.Close()
			}, nf)
		}
	}
	return record.native
}

type FontRegistry struct {
	version         atomic.Uint64
	mu              sync.RWMutex
	pending         map[string][]string
	pendingFallback []string
	// pendingFaces are the not yet loaded faces of fallback files that
	// have been scanned, in lookup order.
	pendingFaces []*fallbackFace
	fallbacks    []*fontRecord
	families     map[string][]*fontRecord
	builtins     map[string][]*fontRecord
	aliases      map[string]string
	records      []*fontRecord
}

func RegistryVersion(r *FontRegistry) uint64 {
	return r.version.Load()
}

type builtinFont struct {
	family string
	source fontSource
}

var builtinFonts = sync.OnceValue(func() []builtinFont {
	var sources []builtinFont
	for _, builtin := range []struct {
		family string
		data   []byte
	}{
		{"sans-serif", goregular.TTF},
		{"sans-serif", gobold.TTF},
		{"sans-serif", goitalic.TTF},
		{"sans-serif", gobolditalic.TTF},
		{"monospace", gomono.TTF},
	} {
		source, err := readSingleFont(builtin.data)
		if err != nil {
			panic(err)
		}
		sources = append(sources, builtinFont{builtin.family, source})
	}
	return sources
})

func NewFontRegistry() *FontRegistry {
	registry := &FontRegistry{
		families: make(map[string][]*fontRecord),
		builtins: make(map[string][]*fontRecord),
		aliases:  make(map[string]string),
	}
	for _, builtin := range builtinFonts() {
		description := builtin.source.font.Describe()
		name := strings.ToLower(description.Family)
		registry.aliases[name] = builtin.family
		registry.aliases[name+" regular"] = builtin.family
		record := registry.addFace(builtin.source,
			style.FontWeight(description.Aspect.Weight), description.Aspect.Style == font.StyleItalic)
		registry.builtins[builtin.family] = append(registry.builtins[builtin.family], record)
	}
	return registry
}

func NewSystemFontRegistry() *FontRegistry {
	registry := NewFontRegistry()
	sans, mono := systemFontPaths()
	registry.pending = map[string][]string{"sans-serif": sans, "monospace": mono}
	registry.pendingFallback = systemFallbackFontPaths()
	return registry
}

func (r *FontRegistry) canonicalFamily(name string) string {
	name = strings.ToLower(strings.TrimSpace(name))
	if name == "" {
		return "sans-serif"
	}
	if family := r.aliases[name]; family != "" {
		return family
	}
	return name
}

func (r *FontRegistry) RegisterTTF(family string, weight style.FontWeight, italic bool, ttf []byte) (FontID, error) {
	source, err := readSingleFont(bytes.Clone(ttf))
	if err != nil {
		return 0, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	name := r.canonicalFamily(family)
	record := r.addFace(source, weight, italic)
	r.families[name] = append(r.families[name], record)
	r.version.Add(1)
	return record.id, nil
}

func isColorFont(face *font.Face) bool {
	if face.COLR != nil && len(face.CPAL) > 0 {
		return true
	}
	if len(face.BitmapSizes()) == 0 {
		return false
	}
	for chars := face.Cmap.Iter(); chars.Next(); {
		_, glyph := chars.Char()
		bmp, ok := face.GlyphDataBitmap(glyph)
		if !ok {
			continue
		}
		switch bmp.Format {
		case font.PNG, font.JPG, font.TIFF:
			return true
		default:
			return false
		}
	}
	return false
}

func hasRasterizableGlyphs(face *font.Face) bool {
	if face.COLR != nil && len(face.CPAL) > 0 {
		return true
	}
	if len(face.BitmapSizes()) > 0 {
		return true
	}
	for chars := face.Cmap.Iter(); chars.Next(); {
		_, glyph := chars.Char()
		switch data := face.GlyphData(glyph).(type) {
		case font.GlyphOutline:
			if len(data.Segments) > 0 {
				return true
			}
		case font.GlyphBitmap:
			if len(data.Data) > 0 && data.Width > 0 && data.Height > 0 {
				return true
			}
		case font.GlyphColor:
			return true
		}
	}
	return false
}

func readCollection(data []byte, path string) ([]fontSource, error) {
	if path == "" {
		return readCollectionFrom(bytes.NewReader(data), data, "", nil)
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = file.Close() }()
	info, err := file.Stat()
	if err != nil {
		return nil, err
	}
	filter := newTableFilter(file, info.Size())
	return readCollectionFrom(filter, nil, path, filter.hidden)
}

// readCollectionFrom parses every face of res. data is the in-memory font
// for path-less fonts; faces in hidden were parsed with gvar hidden.
func readCollectionFrom(
	res ot.Resource,
	data []byte,
	path string,
	hidden map[int]bool,
) ([]fontSource, error) {
	loaders, err := ot.NewLoaders(res)
	if err != nil {
		return nil, err
	}
	var sources []fontSource
	for i, loader := range loaders {
		origin := fontOrigin{faceIndex: i, path: path, data: data}
		source, err := readFontSource(loader, origin, hidden[i])
		if err != nil {
			return nil, err
		}
		if hasHiddenOutlines(loader) || hasRasterizableGlyphs(font.NewFace(source.font)) {
			sources = append(sources, source)
		}
	}
	if len(sources) == 0 {
		return nil, errors.New("font has no rasterizable glyphs")
	}

	return sources, nil
}

func orderFallbackSources(sources []fontSource) {
	if len(sources) <= 1 {
		return
	}
	score := func(source fontSource) int {
		aspect := source.font.Describe().Aspect
		return fallbackRank(int(aspect.Weight), aspect.Style == font.StyleItalic)
	}
	slices.SortStableFunc(sources, func(a, b fontSource) int {
		return score(a) - score(b)
	})
}

func (r *FontRegistry) RegisterFallbackTTF(ttf []byte) (FontID, error) {
	source, err := readSingleFont(bytes.Clone(ttf))
	if err != nil {
		return 0, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	record := r.addSource(source)
	r.fallbacks = append(r.fallbacks, record)
	r.version.Add(1)
	return record.id, nil
}

func (r *FontRegistry) RegisterFallbackTTC(data []byte) ([]FontID, error) {
	sources, err := readCollection(bytes.Clone(data), "")
	if err != nil {
		return nil, err
	}
	orderFallbackSources(sources)
	r.mu.Lock()
	defer r.mu.Unlock()
	ids := make([]FontID, 0, len(sources))
	for _, source := range sources {
		record := r.addSource(source)
		r.fallbacks = append(r.fallbacks, record)
		ids = append(ids, record.id)
	}
	r.version.Add(1)
	return ids, nil
}

func (r *FontRegistry) AddFallbackPaths(paths ...string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	added := false
	for _, path := range paths {
		if path == "" || slices.Contains(r.pendingFallback, path) {
			continue
		}
		r.pendingFallback = append(r.pendingFallback, path)
		added = true
	}
	if added {
		r.version.Add(1)
	}
}

func (r *FontRegistry) addSource(source fontSource) *fontRecord {
	aspect := source.font.Describe().Aspect
	return r.addFace(source, style.FontWeight(aspect.Weight), aspect.Style == font.StyleItalic)
}

func (r *FontRegistry) RegisterTTC(family string, data []byte) ([]FontID, error) {
	sources, err := readCollection(bytes.Clone(data), "")
	if err != nil {
		return nil, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	name := r.canonicalFamily(family)
	ids := make([]FontID, 0, len(sources))
	for _, source := range sources {
		record := r.addSource(source)
		r.families[name] = append(r.families[name], record)
		ids = append(ids, record.id)
	}
	r.version.Add(1)
	return ids, nil
}

var weightTag = ot.MustNewTag("wght")
var opticalSizeTag = ot.MustNewTag("opsz")

func (record *fontRecord) newFace(opticalSize float32) *font.Face {
	face := font.NewFace(record.font)
	face.SetVariations([]font.Variation{
		{Tag: weightTag, Value: float32(record.weight)},
		{Tag: opticalSizeTag, Value: opticalSize},
	})
	return face
}

// newRasterFace is like newFace but over [fontSource.rasterFont], so
// outlines at non-default coordinates include glyph variations.
func (record *fontRecord) newRasterFace(opticalSize float32) *font.Face {
	face := font.NewFace(record.rasterFont())
	face.SetVariations([]font.Variation{
		{Tag: weightTag, Value: float32(record.weight)},
		{Tag: opticalSizeTag, Value: opticalSize},
	})
	return face
}

func (r *FontRegistry) addFace(source fontSource, weight style.FontWeight, italic bool) *fontRecord {
	face := font.NewFace(source.font)
	record := &fontRecord{
		id:         FontID(len(r.records) + 1),
		weight:     weight,
		italic:     italic,
		isColor:    isColorFont(face),
		fontSource: source,
	}
	face.SetVariations([]font.Variation{{Tag: weightTag, Value: 1}})
	light := slices.Clone(face.Coords())
	face.SetVariations([]font.Variation{{Tag: weightTag, Value: 1000}})
	if !slices.Equal(light, face.Coords()) {
		record.weights = map[style.FontWeight]*fontRecord{weight: record}
	}
	r.records = append(r.records, record)
	return record
}

// weightDistance ranks how far a face of weight have is from the desired
// weight, in the order CSS font matching tries faces: a desired weight from 400
// to 500 prefers the next heavier face up to 500, then lighter faces, then
// heavier ones; lighter weights prefer lighter faces first; heavier weights
// prefer heavier faces first. A weight of 500 therefore resolves to Regular
// instead of tying with a 600-weight Bold.
func weightDistance(desired, have int) int {
	if desired == have {
		return 0
	}
	const wrong = 1000
	switch {
	case desired >= 400 && desired <= 500:
		switch {
		case have > desired && have <= 500:
			return have - desired
		case have < desired:
			return wrong + desired - have
		default:
			return 2*wrong + have - 500
		}
	case desired < 400:
		if have < desired {
			return desired - have
		}
		return wrong + have - desired
	default:
		if have > desired {
			return have - desired
		}
		return wrong + desired - have
	}
}

func matchFont(choices []*fontRecord, weight style.FontWeight, italic bool) (*fontRecord, int) {
	var best *fontRecord
	bestScore := int(^uint(0) >> 1)
	for _, face := range choices {
		distance := weightDistance(int(weight), int(face.weight))
		if face.weights != nil {
			distance = 0
		}
		if italic != face.italic {
			distance += 1 << 16
		}
		if distance <= bestScore {
			best, bestScore = face, distance
		}
	}
	return best, bestScore
}

func (r *FontRegistry) resolve(family string, weight style.FontWeight, italic bool) *fontRecord {
	r.mu.Lock()
	defer r.mu.Unlock()
	name := r.canonicalFamily(family)
	if weight == 0 {
		weight = style.FontWeightNormal
	}
	choices := r.families[name]
	best, score := matchFont(choices, weight, italic)
	for paths := r.pending[name]; len(paths) > 0 && score != 0; {
		path := paths[0]
		paths = paths[1:]
		if len(paths) == 0 {
			delete(r.pending, name)
		} else {
			r.pending[name] = paths
		}
		sources, err := readCollection(nil, path)
		if err != nil {
			continue
		}
		batch := make([]*fontRecord, 0, len(sources)+len(choices))
		for _, source := range sources {
			batch = append(batch, r.addSource(source))
		}
		if candidate, distance := matchFont(batch, weight, italic); best == nil || distance < score {
			best, score = candidate, distance
		}
		choices = append(batch, choices...)
		r.families[name] = choices
	}
	if best == nil {
		fallback := r.builtins[name]
		if len(fallback) == 0 {
			fallback = r.builtins["sans-serif"]
		}
		best, _ = matchFont(fallback, weight, italic)
	}
	if best.weights == nil {
		return best
	}
	if instance := best.weights[weight]; instance != nil {
		return instance
	}
	instance := &fontRecord{
		id:         FontID(len(r.records) + 1),
		fontSource: best.fontSource,
		weight:     weight,
		italic:     best.italic,
		isColor:    best.isColor,
	}
	best.weights[weight] = instance
	r.records = append(r.records, instance)
	return instance
}

func matchFallbackRecord(records []*fontRecord, ch rune, colorOnly bool) *fontRecord {
	for _, rec := range records {
		if colorOnly && !rec.isColor {
			continue
		}
		if _, ok := rec.font.NominalGlyph(ch); ok {
			return rec
		}
	}
	return nil
}

// loadPendingFace loads the first pending face that has ch (and is a color
// font if colorOnly) and returns its record. Faces that fail to load are
// dropped; faces that were loaded but turn out not to qualify stay in
// r.fallbacks. The caller holds r.mu for writing.
func (r *FontRegistry) loadPendingFace(ch rune, colorOnly bool) *fontRecord {
	for i := 0; i < len(r.pendingFaces); {
		face := r.pendingFaces[i]
		if (colorOnly && !face.color) || !face.has(ch) {
			i++
			continue
		}
		r.pendingFaces = slices.Delete(r.pendingFaces, i, i+1)
		source, err := face.load()
		if err != nil {
			continue
		}
		rec := r.addSource(source)
		r.fallbacks = append(r.fallbacks, rec)
		if matchFallbackRecord([]*fontRecord{rec}, ch, colorOnly) != nil {
			return rec
		}
	}
	return nil
}

func (r *FontRegistry) resolveFallback(ch rune, primary *fontRecord, preferColor bool) *fontRecord {
	r.mu.RLock()
	if rec := matchFallbackRecord(r.fallbacks, ch, preferColor); rec != nil {
		r.mu.RUnlock()
		return rec
	}
	if len(r.pendingFallback) == 0 && len(r.pendingFaces) == 0 {
		if preferColor {
			if _, ok := primary.font.NominalGlyph(ch); ok {
				r.mu.RUnlock()
				return primary
			}
			rec := matchFallbackRecord(r.fallbacks, ch, false)
			r.mu.RUnlock()
			return rec
		}
		r.mu.RUnlock()
		return nil
	}
	r.mu.RUnlock()

	r.mu.Lock()
	defer r.mu.Unlock()
	if rec := matchFallbackRecord(r.fallbacks, ch, preferColor); rec != nil {
		return rec
	}
	if rec := r.loadPendingFace(ch, preferColor); rec != nil {
		return rec
	}
	for len(r.pendingFallback) > 0 {
		path := r.pendingFallback[0]
		r.pendingFallback = r.pendingFallback[1:]
		faces, err := scanFallbackFile(path)
		if err != nil {
			continue
		}
		r.pendingFaces = append(r.pendingFaces, faces...)
		if rec := r.loadPendingFace(ch, preferColor); rec != nil {
			return rec
		}
	}
	if preferColor {
		if _, ok := primary.font.NominalGlyph(ch); ok {
			return primary
		}
		return matchFallbackRecord(r.fallbacks, ch, false)
	}
	return nil
}

func (r *FontRegistry) ResolveFace(family string, weight style.FontWeight, italic bool) (FontID, *font.Face) {
	record := r.resolve(family, weight, italic)
	return record.id, record.newFace(style.DefaultStyle().FontSize)
}

func (r *FontRegistry) lookup(id FontID) *fontRecord {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if id == 0 || uint64(id) > uint64(len(r.records)) {
		return nil
	}
	return r.records[id-1]
}
