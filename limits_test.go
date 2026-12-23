package djvu

import (
	"errors"
	"sync"
	"testing"
)

func TestCheckRasterSize(t *testing.T) {
	tests := []struct {
		name   string
		width  int
		height int
		want   error
	}{
		{name: "within budget", width: 4096, height: 4096},
		{name: "over budget", width: 4097, height: 4096, want: ErrRasterTooLarge},
		{name: "zero width", width: 0, height: 1, want: ErrINFOZeroSize},
		{name: "zero height", width: 1, height: 0, want: ErrINFOZeroSize},
		{name: "negative", width: -1, height: 1, want: ErrINFOZeroSize},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := checkRasterSize(tt.width, tt.height)
			if !errors.Is(err, tt.want) {
				t.Fatalf("checkRasterSize(%d, %d) error = %v, want %v", tt.width, tt.height, err, tt.want)
			}
		})
	}
}

func TestParseRejectsNilReader(t *testing.T) {
	if _, err := Parse(nil); !errors.Is(err, ErrParameterRequired) {
		t.Fatalf("Parse(nil) error = %v, want %v", err, ErrParameterRequired)
	}
}

func TestParseBundledComponentsRejectsCountMismatch(t *testing.T) {
	f := &File{shared: make(map[string]*Chunk)}
	err := f.parseBundledComponents(
		[]DirmComponent{{Kind: DirmThumbnail}},
		nil,
	)
	if !errors.Is(err, ErrDIRMComponentCount) {
		t.Fatalf("parseBundledComponents error = %v, want %v", err, ErrDIRMComponentCount)
	}
}

func TestSharedDictConcurrentInitialization(t *testing.T) {
	p := &Page{}
	const callers = 32
	var wg sync.WaitGroup
	wg.Add(callers)
	for i := 0; i < callers; i++ {
		go func() {
			defer wg.Done()
			if dict, err := p.sharedDict(); dict != nil || err != nil {
				t.Errorf("sharedDict() = (%v, %v), want (nil, nil)", dict, err)
			}
		}()
	}
	wg.Wait()
}

func TestParseTextLayerRejectsExcessiveChildren(t *testing.T) {
	// Empty UTF-8 text, version byte, then a root zone declaring
	// MaxTextZones children. The parser must reject the declaration before
	// attempting to allocate or parse the children.
	data := []byte{0, 0, 0, 0, ZonePage}
	for i := 0; i < 5; i++ {
		data = append(data, 0x80, 0x00) // zero biased coordinate / text start
	}
	data = append(data, 0, 0, 0) // zero text length
	n := MaxTextZones
	data = append(data, byte(n>>16), byte(n>>8), byte(n))
	_, err := ParseTextLayer(data, 1000)
	if !errors.Is(err, ErrTextTooManyZones) {
		t.Fatalf("ParseTextLayer() error = %v, want %v", err, ErrTextTooManyZones)
	}
}
