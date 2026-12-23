package regions

import "testing"

func TestCountryFlagsComeFromFlagiconsAssets(t *testing.T) {
	for _, code := range []string{"jp", "hk", "sg", "us", "kr", "tw", "gb", "de", "fr", "nl", "ca", "au", "xx"} {
		flag := countryFlagSVG(code)
		if flag == nil {
			t.Fatalf("country flag %q is nil", code)
		}
		width, height := flag.Size()
		if width != 640 || height != 480 {
			t.Errorf("country flag %q size = %gx%g, want the flagicons 4:3 asset 640x480", code, width, height)
		}
	}
}
