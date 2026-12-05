package text

import (
	"bytes"
	"errors"
	"os"
	"slices"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/go-text/typesetting/font"
	ot "github.com/go-text/typesetting/font/opentype"
	"github.com/masterkeysrd/kite/gfx/style"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/gobolditalic"
	"golang.org/x/image/font/gofont/goitalic"
	"golang.org/x/image/font/gofont/gomono"
	"golang.org/x/image/font/gofont/goregular"
)

type FontID uint32

type fontSource struct {
	font      *font.Font
	loadHints func() *hintedFont
}

func (source fontSource) hintedFont() *hintedFont {
	if source.loadHints == nil {
		return nil
	}
	return source.loadHints()
}

func readFontSource(loader *ot.Loader, data []byte) (fontSource, error) {
	parsed, err := font.NewFont(loader)
	if err != nil {
		return fontSource{}, err
	}
	return fontSource{font: parsed, loadHints: hintSource(loader, data)}, nil
}

func readSingleFont(data []byte) (fontSource, error) {
	loader, err := ot.NewLoader(bytes.NewReader(data))
	if err != nil {
		return fontSource{}, err
	}
	return readFontSource(loader, data)
}

type fontRecord struct {
	fontSource
	id         FontID
	weight     style.FontWeight
	italic     bool
	weights    map[style.FontWeight]*fontRecord
	rasterMu   sync.Mutex
	rasterFace *font.Face
	rasterSize float32
}

type FontRegistry struct {
	version  atomic.Uint64
	mu       sync.RWMutex
	pending  map[string][]string
	families map[string][]*fontRecord
	builtins map[string][]*fontRecord
	aliases  map[string]string
	records  []*fontRecord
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

func hasOutline(face *font.Face) bool {
	for chars := face.Cmap.Iter(); chars.Next(); {
		_, glyph := chars.Char()
		outline, ok := face.GlyphData(glyph).(font.GlyphOutline)
		if ok && len(outline.Segments) > 0 {
			return true
		}
	}
	return false
}

func readCollection(data []byte) ([]fontSource, error) {
	loaders, err := ot.NewLoaders(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	var sources []fontSource
	for _, loader := range loaders {
		source, err := readFontSource(loader, data)
		if err != nil {
			return nil, err
		}
		if hasOutline(font.NewFace(source.font)) {
			sources = append(sources, source)
		}
	}
	if len(sources) == 0 {
		return nil, errors.New("font has no rasterizable outlines")
	}

	return sources, nil
}

func (r *FontRegistry) addSource(source fontSource) *fontRecord {
	aspect := source.font.Describe().Aspect
	return r.addFace(source, style.FontWeight(aspect.Weight), aspect.Style == font.StyleItalic)
}

func (r *FontRegistry) RegisterTTC(family string, data []byte) ([]FontID, error) {
	sources, err := readCollection(bytes.Clone(data))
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

func (r *FontRegistry) addFace(source fontSource, weight style.FontWeight, italic bool) *fontRecord {
	face := font.NewFace(source.font)
	record := &fontRecord{
		id:         FontID(len(r.records) + 1),
		weight:     weight,
		italic:     italic,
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
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		sources, err := readCollection(data)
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
	}
	best.weights[weight] = instance
	r.records = append(r.records, instance)
	return instance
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
