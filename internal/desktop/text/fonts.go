package text

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"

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
}
type FontRegistry struct {
	mu       sync.RWMutex
	families map[string][]*fontRecord
	records  []*fontRecord
}

func NewFontRegistry() *FontRegistry {
	builtins := []struct {
		family string
		weight style.FontWeight
		italic bool
		ttf    []byte
	}{
		{"sans-serif", style.FontWeightNormal, false, goregular.TTF},
		{"sans-serif", style.FontWeightBold, false, gobold.TTF},
		{"sans-serif", style.FontWeightNormal, true, goitalic.TTF},
		{"sans-serif", style.FontWeightBold, true, gobolditalic.TTF},
		{"monospace", style.FontWeightNormal, false, gomono.TTF},
	}

	r := &FontRegistry{families: make(map[string][]*fontRecord)}
	for _, f := range builtins {
		if _, err := r.RegisterTTF(f.family, f.weight, f.italic, f.ttf); err != nil {
			panic(err)
		}
	}
	return r
}

func NewSystemFontRegistry() *FontRegistry {
	registry := NewFontRegistry()
	load := func(directory, family string, groups ...[]string) {
		for _, files := range groups {
			for index, filename := range files {
				data, err := os.ReadFile(filepath.Join(directory, filename))
				if err == nil {
					_, err = registry.RegisterTTC(family, data)
				}
				if index == 0 && err != nil {
					break
				}
				if index == len(files)-1 {
					return
				}
			}
		}
	}
	switch runtime.GOOS {
	case "darwin":
		const directory = "/System/Library/Fonts"
		load(directory, "sans-serif", []string{"SFNS.ttf", "SFNSItalic.ttf"}, []string{"HelveticaNeue.ttc"})
		load(directory, "monospace", []string{"SFNSMono.ttf", "SFNSMonoItalic.ttf"}, []string{"Menlo.ttc"})
	case "linux":
		const directory = "/usr/share/fonts/truetype"
		load(directory, "sans-serif",
			[]string{"dejavu/DejaVuSans.ttf", "dejavu/DejaVuSans-Bold.ttf", "dejavu/DejaVuSans-Oblique.ttf", "dejavu/DejaVuSans-BoldOblique.ttf"},
			[]string{"ubuntu/Ubuntu-R.ttf", "ubuntu/Ubuntu-B.ttf"},
			[]string{"noto/NotoSans-Regular.ttf", "noto/NotoSans-Bold.ttf"})
		load(directory, "monospace", []string{"dejavu/DejaVuSansMono.ttf", "dejavu/DejaVuSansMono-Bold.ttf"})
	case "windows":
		directory := os.Getenv("WINDIR")
		if directory == "" {
			directory = `C:\Windows`
		}
		directory = filepath.Join(directory, "Fonts")
		load(directory, "sans-serif", []string{"segoeui.ttf", "segoeuib.ttf", "segoeuii.ttf", "segoeuiz.ttf"})
		load(directory, "monospace", []string{"consola.ttf", "consolab.ttf", "consolai.ttf", "consolaz.ttf"})
	}
	return registry
}

func canonicalFamily(name string) string {
	name = strings.ToLower(strings.TrimSpace(name))
	switch name {
	case "go", "go regular", "":
		return "sans-serif"
	case "go mono":
		return "monospace"
	}
	return name
}

func (r *FontRegistry) RegisterTTF(
	family string,
	weight style.FontWeight,
	italic bool,
	ttf []byte,
) (FontID, error) {
	data := bytes.Clone(ttf)
	face, err := font.ParseTTF(bytes.NewReader(data))
	if err != nil {
		return 0, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.addFace(family, face, weight, italic), nil
}

func (r *FontRegistry) RegisterTTC(family string, data []byte) ([]FontID, error) {
	faces, err := font.ParseTTC(bytes.NewReader(bytes.Clone(data)))
	if err != nil {
		return nil, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	ids := make([]FontID, 0, len(faces))
	for _, face := range faces {
		aspect := face.Describe().Aspect
		ids = append(ids, r.addFace(family, face, style.FontWeight(aspect.Weight), aspect.Style == font.StyleItalic))
	}
	return ids, nil
}

var weightTag = ot.MustNewTag("wght")

func (record *fontRecord) newFace() *font.Face {
	face := font.NewFace(record.font)
	face.SetVariations([]font.Variation{{Tag: weightTag, Value: float32(record.weight)}})
	return face
}

func (r *FontRegistry) addFace(family string, face *font.Face, weight style.FontWeight, italic bool) FontID {
	name := canonicalFamily(family)
	id := FontID(len(r.records) + 1)
	record := &fontRecord{
		id:     id,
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
	r.families[name] = append(r.families[name], record)
	return id
}

func (r *FontRegistry) resolve(family string, weight style.FontWeight, italic bool) *fontRecord {
	r.mu.Lock()
	defer r.mu.Unlock()
	choices := r.families[canonicalFamily(family)]
	if len(choices) == 0 {
		choices = r.families["sans-serif"]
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

func (r *FontRegistry) ResolveFace(
	family string,
	weight style.FontWeight,
	italic bool,
) (FontID, *font.Face) {
	record := r.resolve(family, weight, italic)
	return record.id, record.newFace()
}

func (r *FontRegistry) lookup(id FontID) *fontRecord {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if id == 0 || uint64(id) > uint64(len(r.records)) {
		return nil
	}
	return r.records[id-1]
}
