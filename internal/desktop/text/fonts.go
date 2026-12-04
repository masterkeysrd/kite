package text

import (
	"bytes"
	"strings"
	"sync"

	"github.com/go-text/typesetting/font"
	"github.com/masterkeysrd/kite/desktop/style"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/gobolditalic"
	"golang.org/x/image/font/gofont/goitalic"
	"golang.org/x/image/font/gofont/gomono"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/sfnt"
)

type FontID uint32
type fontRecord struct {
	id       FontID
	weight   style.FontWeight
	italic   bool
	font     *font.Font
	outlines *sfnt.Font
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
	outlines, err := sfnt.Parse(data)
	if err != nil {
		return 0, err
	}
	name := canonicalFamily(family)
	r.mu.Lock()
	defer r.mu.Unlock()
	id := FontID(len(r.records) + 1)
	record := &fontRecord{
		id:       id,
		weight:   weight,
		italic:   italic,
		font:     face.Font,
		outlines: outlines,
	}
	r.records = append(r.records, record)
	r.families[name] = append(r.families[name], record)
	return id, nil
}

func (r *FontRegistry) resolve(family string, weight style.FontWeight, italic bool) *fontRecord {
	r.mu.RLock()
	defer r.mu.RUnlock()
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
		if italic != face.italic {
			distance += 1 << 16
		}
		if distance <= bestScore {
			best, bestScore = face, distance
		}
	}
	return best
}

func (r *FontRegistry) ResolveFace(
	family string,
	weight style.FontWeight,
	italic bool,
) (FontID, *font.Face) {
	record := r.resolve(family, weight, italic)
	return record.id, font.NewFace(record.font)
}

func (r *FontRegistry) lookup(id FontID) *fontRecord {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if id == 0 || uint64(id) > uint64(len(r.records)) {
		return nil
	}
	return r.records[id-1]
}
