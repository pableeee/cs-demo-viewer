package maps

import (
	"bytes"
	"image/png"
	"testing"
)

// Every map with coordinates must have its radar embedded, at the 1024×1024
// size the coordinates refer to.
func TestEveryMapHasRadar(t *testing.T) {
	check := func(name string, b []byte, err error) {
		t.Helper()
		if err != nil {
			t.Errorf("%s: %v", name, err)
			return
		}
		cfg, err := png.DecodeConfig(bytes.NewReader(b))
		if err != nil {
			t.Errorf("%s: %v", name, err)
			return
		}
		if cfg.Width != 1024 || cfg.Height != 1024 {
			t.Errorf("%s: radar is %d×%d, want 1024×1024", name, cfg.Width, cfg.Height)
		}
	}
	for name := range metas {
		b, err := RadarPNG(name)
		check(name, b, err)
	}
	for name := range lowers {
		b, err := RadarPNGLower(name)
		check(name+" lower", b, err)
	}
}

func TestCacheSupported(t *testing.T) {
	m, ok := GetMeta("de_cache")
	if !ok {
		t.Fatal("de_cache is not supported")
	}
	if want := (Meta{PosX: -2000, PosY: 3250, Scale: 5.5}); m != want {
		t.Errorf("de_cache meta = %+v, want %+v", m, want)
	}
	if _, ok := GetLower("de_cache"); ok {
		t.Error("de_cache has a single level")
	}
}
