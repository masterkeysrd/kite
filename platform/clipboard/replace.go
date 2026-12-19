package clipboard

import (
	"context"

	coreclip "github.com/masterkeysrd/kite/core/clipboard"
)

// replacement prepares supported formats before opening a destructive write.
type replacement struct {
	prepare func(string, []byte) (func() error, error)
	open    func(func() error) error
	empty   func() error
}

func (r replacement) write(ctx context.Context, item coreclip.Item) ([]string, error) {
	type format struct {
		mime string
		set  func() error
	}

	var ready []format
	failure := ErrUnsupported
	for _, mime := range item.Formats() {
		set, err := r.prepare(mime, item[mime])
		if err != nil {
			failure = err

			continue
		}
		ready = append(ready, format{mime: mime, set: set})
	}
	if len(ready) == 0 {
		return nil, failure
	}

	var kept []string
	err := r.open(func() error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := r.empty(); err != nil {
			return err
		}

		for _, f := range ready {
			if err := f.set(); err != nil {
				failure = err
			} else {
				kept = append(kept, f.mime)
			}
		}

		return nil
	})
	if len(kept) != 0 {
		return kept, nil
	}
	if err != nil {
		return nil, err
	}

	return nil, failure
}

// writeOne selects the representation before starting a single-format tool.
func writeOne(item coreclip.Item, set func(string, []byte) error) ([]string, error) {
	mime := "text/plain"
	if _, ok := item[mime]; !ok {
		formats := item.Formats()
		if len(formats) == 0 {
			return nil, ErrUnsupported
		}
		mime = formats[0]
	}
	if err := set(mime, item[mime]); err != nil {
		return nil, err
	}

	return []string{mime}, nil
}
