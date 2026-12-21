package qr

import (
	"errors"
	"strings"
	"testing"
)

func assertFinderPattern(t *testing.T, matrix [][]bool, top, left int) {
	t.Helper()
	for dy := 0; dy < 7; dy++ {
		for dx := 0; dx < 7; dx++ {
			want := dy == 0 || dy == 6 || dx == 0 || dx == 6 || (dy >= 2 && dy <= 4 && dx >= 2 && dx <= 4)
			got := matrix[top+dy][left+dx]
			if got != want {
				t.Errorf("finder pattern mismatch at (%d,%d) [offset %d,%d]: got %v, want %v", top+dy, left+dx, dy, dx, got, want)
			}
		}
	}
}

func assertQuietZone(t *testing.T, matrix [][]bool) {
	t.Helper()
	n := len(matrix)
	for r := 0; r < n; r++ {
		for c := 0; c < n; c++ {
			if r < quietZone || r >= n-quietZone || c < quietZone || c >= n-quietZone {
				if matrix[r][c] {
					t.Errorf("quiet zone module at (%d,%d) should be light (false)", r, c)
				}
			}
		}
	}
}

func TestEncodeAndRenderSVG(t *testing.T) {
	longVLESS := "vless://550e8400-e29b-41d4-a716-446655440000@edge-node-01.example.com:443" +
		"?encryption=none&flow=xtls-rprx-vision&security=reality&sni=www.microsoft.com" +
		"&fp=chrome&pbk=9a8b7c6d5e4f3a2b1c0d9e8f7a6b5c4d3e2f1a0b9c8d7e6f5a4b3c2d1e0f" +
		"&sid=a1b2c3d4e5f60708&spx=%2Fcdn-cgi%2Ftrace&type=xhttp&mode=packet-up" +
		"&path=%2Fapi%2Fv3%2Fstream&host=cdn.example.com#Tokyo-Reality-XHTTP-v3-Primary"

	if len(longVLESS) <= 300 {
		t.Fatalf("expected longVLESS > 300 bytes, got %d", len(longVLESS))
	}

	cases := []struct {
		name        string
		content     string
		wantVersion int
	}{
		{
			name:        "short_link",
			content:     "https://vray.dev",
			wantVersion: 1,
		},
		{
			name:        "medium_link",
			content:     "vless://550e8400-e29b-41d4-a716-446655440000@1.2.3.4:443?security=tls&sni=example.com&type=ws&path=%2Fws#Node-SG",
			wantVersion: 6,
		},
		{
			name:        "long_vless_reality",
			content:     longVLESS,
			wantVersion: 13,
		},
		{
			name:        "max_capacity_v14",
			content:     strings.Repeat("A", 458),
			wantVersion: 14,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			matrix, err := Encode(tc.content)
			if err != nil {
				t.Fatalf("Encode(%q) unexpected error: %v", tc.name, err)
			}

			wantCore := 17 + 4*tc.wantVersion
			wantTotal := wantCore + 2*quietZone
			if len(matrix) != wantTotal {
				t.Fatalf("matrix height = %d, want %d (version %d)", len(matrix), wantTotal, tc.wantVersion)
			}
			for r, row := range matrix {
				if len(row) != wantTotal {
					t.Fatalf("row %d width = %d, want %d", r, len(row), wantTotal)
				}
			}

			assertQuietZone(t, matrix)

			// Verify 3 finder patterns (offset by quietZone)
			assertFinderPattern(t, matrix, quietZone, quietZone)
			assertFinderPattern(t, matrix, quietZone, quietZone+wantCore-7)
			assertFinderPattern(t, matrix, quietZone+wantCore-7, quietZone)

			// Verify dark module at (4*version+9, 8) inside core
			if !matrix[quietZone+4*tc.wantVersion+9][quietZone+8] {
				t.Errorf("dark module at core (%d,8) is not dark", 4*tc.wantVersion+9)
			}

			// Verify SVG rendering
			svg, err := RenderSVG(tc.content, 6)
			if err != nil {
				t.Fatalf("RenderSVG(%q) unexpected error: %v", tc.name, err)
			}
			if !strings.HasPrefix(svg, "<svg ") || !strings.HasSuffix(svg, "</svg>") {
				t.Errorf("SVG missing <svg> wrapper")
			}
			if !strings.Contains(svg, `viewBox="0 0 `) || !strings.Contains(svg, `<path `) {
				t.Errorf("SVG missing viewBox or path element")
			}
		})
	}
}

func TestEncodeAndRenderSVGErrors(t *testing.T) {
	if _, err := Encode(""); !errors.Is(err, ErrEmptyContent) {
		t.Errorf("Encode(\"\") error = %v, want ErrEmptyContent", err)
	}
	if _, err := RenderSVG("", 4); !errors.Is(err, ErrEmptyContent) {
		t.Errorf("RenderSVG(\"\") error = %v, want ErrEmptyContent", err)
	}

	tooLong := strings.Repeat("x", 459)
	if _, err := Encode(tooLong); !errors.Is(err, ErrContentTooLong) {
		t.Errorf("Encode(459 bytes) error = %v, want ErrContentTooLong", err)
	}
	if _, err := RenderSVG(tooLong, 4); !errors.Is(err, ErrContentTooLong) {
		t.Errorf("RenderSVG(459 bytes) error = %v, want ErrContentTooLong", err)
	}

	// Non-positive moduleSize should fall back to default rather than fail
	svg, err := RenderSVG("https://example.com", 0)
	if err != nil {
		t.Fatalf("RenderSVG with moduleSize=0 unexpected error: %v", err)
	}
	if !strings.Contains(svg, `width="`) {
		t.Errorf("SVG missing width attribute")
	}
}

func TestReedSolomonKnownVector(t *testing.T) {
	// ISO/IEC 18004 Annex I / standard V1-M/L RS check:
	// Generator polynomial of degree 7 for V1-L: x^7 + 127x^6 + 122x^5 + 154x^4 + 164x^3 + 11x^2 + 68x + 117
	gen := rsGeneratorPoly(7)
	want := []byte{1, 127, 122, 154, 164, 11, 68, 117}
	if len(gen) != len(want) {
		t.Fatalf("gen len = %d, want %d", len(gen), len(want))
	}
	for i := range want {
		if gen[i] != want[i] {
			t.Errorf("gen[%d] = %d, want %d", i, gen[i], want[i])
		}
	}
}
