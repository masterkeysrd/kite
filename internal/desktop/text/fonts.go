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
	"github.com/masterkeysrd/kite/desktop/style"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/gobolditalic"
	"golang.org/x/image/font/gofont/goitalic"
	"golang.org/x/image/font/gofont/gomono"
	"golang.org/x/image/font/gofont/goregular"
)

type FontID uint32

type fontRecord struct {
	id         FontID
	weight     style.FontWeight
	italic     bool
	font       *font.Font
	weights    map[style.FontWeight]*fontRecord
	rasterMu   sync.Mutex
	rasterFace *font.Face
	rasterSize float32
}

type FontRegistry struct {
	version  atomic.Uint64
	mu       sync.RWMutex
	families map[string][]*fontRecord
	builtins map[string][]*fontRecord
	aliases  map[string]string
	records  []*fontRecord
}

func RegistryVersion(r *FontRegistry) uint64 {
	return r.version.Load()
}

func NewFontRegistry() *FontRegistry {
	registry := &FontRegistry{
		families: make(map[string][]*fontRecord),
		builtins: make(map[string][]*fontRecord),
		aliases:  make(map[string]string),
	}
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
		face, err := font.ParseTTF(bytes.NewReader(builtin.data))
		if err != nil {
			panic(err)
		}
		description := face.Describe()
		name := strings.ToLower(description.Family)
		registry.aliases[name] = builtin.family
		registry.aliases[name+" regular"] = builtin.family
		record := registry.addFace(face, style.FontWeight(description.Aspect.Weight), description.Aspect.Style == font.StyleItalic)
		registry.builtins[builtin.family] = append(registry.builtins[builtin.family], record)
	}
	return registry
}

func NewSystemFontRegistry() *FontRegistry {
	registry := NewFontRegistry()
	load := func(family string, paths []string) {
		for _, path := range slices.Backward(paths) {
			data, err := os.ReadFile(path)
			if err == nil {
				_, _ = registry.RegisterTTC(family, data)
			}
		}
	}
	sans, mono := systemFontPaths()
	load("sans-serif", sans)
	load("monospace", mono)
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
	face, err := font.ParseTTF(bytes.NewReader(bytes.Clone(ttf)))
	if err != nil {
		return 0, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	name := r.canonicalFamily(family)
	record := r.addFace(face, weight, italic)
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

func (r *FontRegistry) RegisterTTC(family string, data []byte) ([]FontID, error) {
	faces, err := font.ParseTTC(bytes.NewReader(bytes.Clone(data)))
	if err != nil {
		return nil, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	name := r.canonicalFamily(family)
	var ids []FontID
	for _, face := range faces {
		if !hasOutline(face) {
			continue
		}
		aspect := face.Describe().Aspect
		record := r.addFace(face, style.FontWeight(aspect.Weight), aspect.Style == font.StyleItalic)
		r.families[name] = append(r.families[name], record)
		ids = append(ids, record.id)
	}
	if len(ids) == 0 {
		return nil, errors.New("font has no rasterizable outlines")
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

func (r *FontRegistry) addFace(face *font.Face, weight style.FontWeight, italic bool) *fontRecord {
	record := &fontRecord{
		id:     FontID(len(r.records) + 1),
		weight: weight,
		italic: italic,
		font:   face.Font,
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

func (r *FontRegistry) resolve(family string, weight style.FontWeight, italic bool) *fontRecord {
	r.mu.Lock()
	defer r.mu.Unlock()
	name := r.canonicalFamily(family)
	choices := r.families[name]
	if len(choices) == 0 {
		choices = r.builtins[name]
	}
	if len(choices) == 0 {
		choices = r.builtins["sans-serif"]
	}
	if weight == 0 {
		weight = style.FontWeightNormal
	}
	var best *fontRecord
	bestScore := int(^uint(0) >> 1)
	for _, face := range choices {
		distance := int(weight) - int(face.weight)
		if distance < 0 {
			distance = -distance
		}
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
	if best.weights == nil {
		return best
	}
	if instance := best.weights[weight]; instance != nil {
		return instance
	}
	instance := &fontRecord{
		id:     FontID(len(r.records) + 1),
		font:   best.font,
		weight: weight,
		italic: best.italic,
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
