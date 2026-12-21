// Package qr implements a pure-Go, zero-dependency ISO/IEC 18004 QR Code encoder
// supporting Byte mode, Error Correction Level L, and Versions 1–14.
package qr

import (
	"errors"
	"fmt"
	"strings"
)

const (
	quietZone      = 4
	defaultModSize = 4
	maxVersion     = 14
)

var (
	// ErrEmptyContent is returned when the input string is empty.
	ErrEmptyContent = errors.New("qr: content must not be empty")
	// ErrContentTooLong is returned when the input exceeds Version 14 Level L capacity.
	ErrContentTooLong = errors.New("qr: content exceeds maximum supported capacity")
)

type versionSpec struct {
	version    int
	dataCW     int
	ecPerBlock int
	g1Blocks   int
	g1DataCW   int
	g2Blocks   int
	g2DataCW   int
	align      []int
}

// ISO/IEC 18004 Table 9 (ECC Level L) & Annex E alignment pattern centers for Versions 1–14.
var versionSpecs = []versionSpec{
	{version: 1, dataCW: 19, ecPerBlock: 7, g1Blocks: 1, g1DataCW: 19, align: nil},
	{version: 2, dataCW: 34, ecPerBlock: 10, g1Blocks: 1, g1DataCW: 34, align: []int{6, 18}},
	{version: 3, dataCW: 55, ecPerBlock: 15, g1Blocks: 1, g1DataCW: 55, align: []int{6, 22}},
	{version: 4, dataCW: 80, ecPerBlock: 20, g1Blocks: 1, g1DataCW: 80, align: []int{6, 26}},
	{version: 5, dataCW: 108, ecPerBlock: 26, g1Blocks: 1, g1DataCW: 108, align: []int{6, 30}},
	{version: 6, dataCW: 136, ecPerBlock: 18, g1Blocks: 2, g1DataCW: 68, align: []int{6, 34}},
	{version: 7, dataCW: 156, ecPerBlock: 20, g1Blocks: 2, g1DataCW: 78, align: []int{6, 22, 38}},
	{version: 8, dataCW: 194, ecPerBlock: 24, g1Blocks: 2, g1DataCW: 97, align: []int{6, 24, 42}},
	{version: 9, dataCW: 232, ecPerBlock: 30, g1Blocks: 2, g1DataCW: 116, align: []int{6, 26, 46}},
	{version: 10, dataCW: 274, ecPerBlock: 18, g1Blocks: 2, g1DataCW: 68, g2Blocks: 2, g2DataCW: 69, align: []int{6, 28, 50}},
	{version: 11, dataCW: 324, ecPerBlock: 20, g1Blocks: 4, g1DataCW: 81, align: []int{6, 30, 54}},
	{version: 12, dataCW: 370, ecPerBlock: 24, g1Blocks: 2, g1DataCW: 92, g2Blocks: 2, g2DataCW: 93, align: []int{6, 32, 58}},
	{version: 13, dataCW: 428, ecPerBlock: 26, g1Blocks: 4, g1DataCW: 107, align: []int{6, 34, 62}},
	{version: 14, dataCW: 461, ecPerBlock: 30, g1Blocks: 3, g1DataCW: 115, g2Blocks: 1, g2DataCW: 116, align: []int{6, 26, 46, 66}},
}

func (s versionSpec) maxBytes() int {
	// Byte mode header: 4-bit mode indicator + 8-bit (V1–9) or 16-bit (V10–14) char count.
	headerBits := 4 + 8
	if s.version >= 10 {
		headerBits = 4 + 16
	}
	return (s.dataCW*8 - headerBits) / 8
}

func selectVersion(byteLen int) (versionSpec, error) {
	for _, spec := range versionSpecs {
		if byteLen <= spec.maxBytes() {
			return spec, nil
		}
	}
	return versionSpec{}, fmt.Errorf("%w: %d bytes (max %d)", ErrContentTooLong, byteLen, versionSpecs[len(versionSpecs)-1].maxBytes())
}

// Encode encodes content into a QR Code boolean matrix (true = dark module)
// including a 4-module light quiet zone on all four sides.
func Encode(content string) ([][]bool, error) {
	if len(content) == 0 {
		return nil, ErrEmptyContent
	}
	data := []byte(content)
	spec, err := selectVersion(len(data))
	if err != nil {
		return nil, err
	}

	codewords := buildCodewords(data, spec)
	size := 17 + 4*spec.version

	base := makeMatrix(size)
	isFunc := makeMatrix(size)

	placeFunctionPatterns(base, isFunc, spec)
	placeDataBits(base, isFunc, codewords)

	bestMask := 0
	bestPenalty := -1
	var bestGrid [][]bool

	for mask := 0; mask < 8; mask++ {
		candidate := cloneMatrix(base)
		applyMask(candidate, isFunc, mask)
		placeFormatInfo(candidate, mask)
		if spec.version >= 7 {
			placeVersionInfo(candidate, spec.version)
		}
		p := evaluatePenalty(candidate)
		if bestPenalty < 0 || p < bestPenalty {
			bestPenalty = p
			bestMask = mask
			bestGrid = candidate
		}
	}
	_ = bestMask

	return addQuietZone(bestGrid, quietZone), nil
}

// RenderSVG encodes content and renders the resulting QR Code as a compact SVG string.
// If moduleSize <= 0, it defaults to 4.
func RenderSVG(content string, moduleSize int) (string, error) {
	matrix, err := Encode(content)
	if err != nil {
		return "", err
	}
	if moduleSize <= 0 {
		moduleSize = defaultModSize
	}

	n := len(matrix)
	px := n * moduleSize

	var b strings.Builder
	b.Grow(n * n * 4)
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %d %d" width="%d" height="%d" shape-rendering="crispEdges">`, n, n, px, px)
	b.WriteString(`<rect width="100%" height="100%" fill="#ffffff"/>`)
	b.WriteString(`<path fill="#000000" d="`)
	for y := 0; y < n; y++ {
		row := matrix[y]
		x := 0
		for x < n {
			if !row[x] {
				x++
				continue
			}
			start := x
			for x < n && row[x] {
				x++
			}
			w := x - start
			fmt.Fprintf(&b, "M%d %dh%dv1h-%dz", start, y, w, w)
		}
	}
	b.WriteString(`"/></svg>`)
	return b.String(), nil
}

// --- Bit stream & Reed-Solomon encoding ---

type bitBuffer struct {
	bits []byte
}

func (bb *bitBuffer) appendBits(val uint32, length int) {
	for i := length - 1; i >= 0; i-- {
		bb.bits = append(bb.bits, byte((val>>uint(i))&1))
	}
}

func buildCodewords(data []byte, spec versionSpec) []byte {
	var bb bitBuffer
	// Byte mode indicator: 0100
	bb.appendBits(0b0100, 4)
	if spec.version >= 10 {
		bb.appendBits(uint32(len(data)), 16)
	} else {
		bb.appendBits(uint32(len(data)), 8)
	}
	for _, b := range data {
		bb.appendBits(uint32(b), 8)
	}

	totalBits := spec.dataCW * 8
	// Terminator (up to 4 zero bits)
	termLen := totalBits - len(bb.bits)
	if termLen > 4 {
		termLen = 4
	}
	bb.appendBits(0, termLen)

	// Pad to byte boundary
	if rem := len(bb.bits) % 8; rem != 0 {
		bb.appendBits(0, 8-rem)
	}

	// Convert bits to data codewords
	dataCW := make([]byte, 0, spec.dataCW)
	for i := 0; i < len(bb.bits); i += 8 {
		var v byte
		for j := 0; j < 8; j++ {
			v = (v << 1) | bb.bits[i+j]
		}
		dataCW = append(dataCW, v)
	}

	// Pad codewords alternating 0xEC and 0x11
	padBytes := [2]byte{0xEC, 0x11}
	for i := 0; len(dataCW) < spec.dataCW; i++ {
		dataCW = append(dataCW, padBytes[i&1])
	}

	// Split into blocks and compute Reed-Solomon EC codewords
	numBlocks := spec.g1Blocks + spec.g2Blocks
	dataBlocks := make([][]byte, numBlocks)
	ecBlocks := make([][]byte, numBlocks)
	gen := rsGeneratorPoly(spec.ecPerBlock)

	offset := 0
	blockIdx := 0
	for i := 0; i < spec.g1Blocks; i++ {
		blk := dataCW[offset : offset+spec.g1DataCW]
		offset += spec.g1DataCW
		dataBlocks[blockIdx] = blk
		ecBlocks[blockIdx] = rsComputeRemainder(blk, gen)
		blockIdx++
	}
	for i := 0; i < spec.g2Blocks; i++ {
		blk := dataCW[offset : offset+spec.g2DataCW]
		offset += spec.g2DataCW
		dataBlocks[blockIdx] = blk
		ecBlocks[blockIdx] = rsComputeRemainder(blk, gen)
		blockIdx++
	}

	// Interleave data codewords, then EC codewords
	maxDataLen := spec.g1DataCW
	if spec.g2DataCW > maxDataLen {
		maxDataLen = spec.g2DataCW
	}

	result := make([]byte, 0, spec.dataCW+numBlocks*spec.ecPerBlock)
	for i := 0; i < maxDataLen; i++ {
		for b := 0; b < numBlocks; b++ {
			if i < len(dataBlocks[b]) {
				result = append(result, dataBlocks[b][i])
			}
		}
	}
	for i := 0; i < spec.ecPerBlock; i++ {
		for b := 0; b < numBlocks; b++ {
			result = append(result, ecBlocks[b][i])
		}
	}
	return result
}

// --- GF(256) arithmetic (primitive polynomial 0x11D) ---

var (
	gfExp [512]byte
	gfLog [256]byte
)

func init() {
	x := 1
	for i := 0; i < 255; i++ {
		gfExp[i] = byte(x)
		gfLog[x] = byte(i)
		x <<= 1
		if x&0x100 != 0 {
			x ^= 0x11D
		}
	}
	for i := 255; i < 512; i++ {
		gfExp[i] = gfExp[i-255]
	}
}

func gfMul(a, b byte) byte {
	if a == 0 || b == 0 {
		return 0
	}
	return gfExp[int(gfLog[a])+int(gfLog[b])]
}

func rsGeneratorPoly(degree int) []byte {
	poly := []byte{1}
	for i := 0; i < degree; i++ {
		next := make([]byte, len(poly)+1)
		root := gfExp[i]
		for j, coef := range poly {
			next[j] ^= coef
			next[j+1] ^= gfMul(coef, root)
		}
		poly = next
	}
	return poly
}

func rsComputeRemainder(data, gen []byte) []byte {
	ecLen := len(gen) - 1
	rem := make([]byte, ecLen)
	for _, b := range data {
		factor := b ^ rem[0]
		copy(rem, rem[1:])
		rem[ecLen-1] = 0
		if factor != 0 {
			for j := 0; j < ecLen; j++ {
				rem[j] ^= gfMul(gen[j+1], factor)
			}
		}
	}
	return rem
}

// --- Matrix construction & function patterns ---

func makeMatrix(size int) [][]bool {
	m := make([][]bool, size)
	for i := range m {
		m[i] = make([]bool, size)
	}
	return m
}

func cloneMatrix(src [][]bool) [][]bool {
	dst := make([][]bool, len(src))
	for i := range src {
		dst[i] = make([]bool, len(src[i]))
		copy(dst[i], src[i])
	}
	return dst
}

func addQuietZone(grid [][]bool, border int) [][]bool {
	n := len(grid)
	outSize := n + 2*border
	out := makeMatrix(outSize)
	for y := 0; y < n; y++ {
		copy(out[y+border][border:], grid[y])
	}
	return out
}

func setModule(grid, isFunc [][]bool, row, col int, dark bool) {
	grid[row][col] = dark
	isFunc[row][col] = true
}

func placeFunctionPatterns(grid, isFunc [][]bool, spec versionSpec) {
	size := len(grid)

	// Finder patterns + 1-module separators
	placeFinder(grid, isFunc, 0, 0)
	placeFinder(grid, isFunc, 0, size-7)
	placeFinder(grid, isFunc, size-7, 0)

	// Alignment patterns
	for _, r := range spec.align {
		for _, c := range spec.align {
			if isFunc[r][c] {
				continue
			}
			placeAlignment(grid, isFunc, r, c)
		}
	}

	// Timing patterns
	for i := 8; i < size-8; i++ {
		dark := i%2 == 0
		if !isFunc[6][i] {
			setModule(grid, isFunc, 6, i, dark)
		}
		if !isFunc[i][6] {
			setModule(grid, isFunc, i, 6, dark)
		}
	}

	// Dark module
	setModule(grid, isFunc, 4*spec.version+9, 8, true)

	// Reserve format information areas
	reserveFormatInfo(grid, isFunc)

	// Reserve version information areas (V7+)
	if spec.version >= 7 {
		reserveVersionInfo(grid, isFunc)
	}
}

func placeFinder(grid, isFunc [][]bool, top, left int) {
	size := len(grid)
	for dy := -1; dy <= 7; dy++ {
		r := top + dy
		if r < 0 || r >= size {
			continue
		}
		for dx := -1; dx <= 7; dx++ {
			c := left + dx
			if c < 0 || c >= size {
				continue
			}
			dark := false
			if dy >= 0 && dy <= 6 && dx >= 0 && dx <= 6 {
				if dy == 0 || dy == 6 || dx == 0 || dx == 6 || (dy >= 2 && dy <= 4 && dx >= 2 && dx <= 4) {
					dark = true
				}
			}
			setModule(grid, isFunc, r, c, dark)
		}
	}
}

func placeAlignment(grid, isFunc [][]bool, centerR, centerC int) {
	for dy := -2; dy <= 2; dy++ {
		for dx := -2; dx <= 2; dx++ {
			dist := dy
			if dist < 0 {
				dist = -dist
			}
			adx := dx
			if adx < 0 {
				adx = -adx
			}
			if adx > dist {
				dist = adx
			}
			setModule(grid, isFunc, centerR+dy, centerC+dx, dist != 1)
		}
	}
}

func reserveFormatInfo(grid, isFunc [][]bool) {
	size := len(grid)
	for i := 0; i <= 8; i++ {
		if i != 6 {
			isFunc[8][i] = true
			isFunc[i][8] = true
		}
	}
	for i := 0; i < 8; i++ {
		isFunc[8][size-1-i] = true
		if i < 7 {
			isFunc[size-1-i][8] = true
		}
	}
}

func reserveVersionInfo(grid, isFunc [][]bool) {
	size := len(grid)
	for i := 0; i < 6; i++ {
		for j := 0; j < 3; j++ {
			isFunc[i][size-11+j] = true
			isFunc[size-11+j][i] = true
		}
	}
}

func placeDataBits(grid, isFunc [][]bool, codewords []byte) {
	size := len(grid)
	bitIdx := 0
	totalBits := len(codewords) * 8

	upward := true
	for right := size - 1; right >= 1; right -= 2 {
		if right == 6 {
			right = 5
		}
		for step := 0; step < size; step++ {
			r := step
			if upward {
				r = size - 1 - step
			}
			for dx := 0; dx < 2; dx++ {
				c := right - dx
				if isFunc[r][c] {
					continue
				}
				dark := false
				if bitIdx < totalBits {
					dark = (codewords[bitIdx>>3]>>uint(7-(bitIdx&7)))&1 != 0
					bitIdx++
				}
				grid[r][c] = dark
			}
		}
		upward = !upward
	}
}

// --- Masking, format info, version info & penalty evaluation ---

func applyMask(grid, isFunc [][]bool, mask int) {
	size := len(grid)
	for r := 0; r < size; r++ {
		for c := 0; c < size; c++ {
			if isFunc[r][c] {
				continue
			}
			var invert bool
			switch mask {
			case 0:
				invert = (r+c)%2 == 0
			case 1:
				invert = r%2 == 0
			case 2:
				invert = c%3 == 0
			case 3:
				invert = (r+c)%3 == 0
			case 4:
				invert = (r/2+c/3)%2 == 0
			case 5:
				invert = (r*c)%2+(r*c)%3 == 0
			case 6:
				invert = ((r*c)%2+(r*c)%3)%2 == 0
			case 7:
				invert = ((r+c)%2+(r*c)%3)%2 == 0
			}
			if invert {
				grid[r][c] = !grid[r][c]
			}
		}
	}
}

func placeFormatInfo(grid [][]bool, mask int) {
	size := len(grid)
	// ECC Level L indicator = 01
	data := (0b01 << 3) | mask
	rem := data
	for i := 0; i < 10; i++ {
		rem = (rem << 1) ^ ((rem >> 9) * 0x537)
	}
	bits := ((data << 10) | rem) ^ 0x5412

	bit := func(i int) bool {
		return (bits>>uint(i))&1 != 0
	}

	// Copy 1: around top-left finder
	for i := 0; i <= 5; i++ {
		grid[8][i] = bit(14 - i)
	}
	grid[8][7] = bit(8)
	grid[8][8] = bit(7)
	grid[7][8] = bit(6)
	for i := 0; i <= 5; i++ {
		grid[5-i][8] = bit(5 - i)
	}

	// Copy 2: bottom-left and top-right
	for i := 0; i < 7; i++ {
		grid[size-1-i][8] = bit(14 - i)
	}
	for i := 0; i < 8; i++ {
		grid[8][size-8+i] = bit(7 - i)
	}
}

func placeVersionInfo(grid [][]bool, version int) {
	size := len(grid)
	rem := version
	for i := 0; i < 12; i++ {
		rem = (rem << 1) ^ ((rem >> 11) * 0x1F25)
	}
	bits := (version << 12) | rem

	for i := 0; i < 18; i++ {
		dark := (bits>>uint(i))&1 != 0
		a := size - 11 + (i % 3)
		b := i / 3
		grid[b][a] = dark
		grid[a][b] = dark
	}
}

func evaluatePenalty(grid [][]bool) int {
	size := len(grid)
	penalty := 0

	// Rule 1: adjacent modules in row/column with same color (>= 5)
	for r := 0; r < size; r++ {
		runColor := grid[r][0]
		runLen := 1
		for c := 1; c < size; c++ {
			if grid[r][c] == runColor {
				runLen++
			} else {
				if runLen >= 5 {
					penalty += 3 + (runLen - 5)
				}
				runColor = grid[r][c]
				runLen = 1
			}
		}
		if runLen >= 5 {
			penalty += 3 + (runLen - 5)
		}
	}
	for c := 0; c < size; c++ {
		runColor := grid[0][c]
		runLen := 1
		for r := 1; r < size; r++ {
			if grid[r][c] == runColor {
				runLen++
			} else {
				if runLen >= 5 {
					penalty += 3 + (runLen - 5)
				}
				runColor = grid[r][c]
				runLen = 1
			}
		}
		if runLen >= 5 {
			penalty += 3 + (runLen - 5)
		}
	}

	// Rule 2: 2x2 blocks of same color
	for r := 0; r < size-1; r++ {
		for c := 0; c < size-1; c++ {
			v := grid[r][c]
			if v == grid[r][c+1] && v == grid[r+1][c] && v == grid[r+1][c+1] {
				penalty += 3
			}
		}
	}

	// Rule 3: finder-like 1:1:3:1:1 patterns with 4 light modules on either side
	for r := 0; r < size; r++ {
		for c := 0; c <= size-11; c++ {
			if matchFinderLikeRow(grid, r, c) {
				penalty += 40
			}
		}
	}
	for c := 0; c < size; c++ {
		for r := 0; r <= size-11; r++ {
			if matchFinderLikeCol(grid, r, c) {
				penalty += 40
			}
		}
	}

	// Rule 4: dark module ratio balance
	darkCount := 0
	for r := 0; r < size; r++ {
		for c := 0; c < size; c++ {
			if grid[r][c] {
				darkCount++
			}
		}
	}
	total := size * size
	k := (absInt(darkCount*20-total*10) + total - 1) / total
	if k > 0 {
		penalty += (k - 1) * 10
	}

	return penalty
}

func matchFinderLikeRow(grid [][]bool, r, c int) bool {
	// 10111010000 or 00001011101
	p1 := grid[r][c] && !grid[r][c+1] && grid[r][c+2] && grid[r][c+3] && grid[r][c+4] && !grid[r][c+5] && grid[r][c+6] &&
		!grid[r][c+7] && !grid[r][c+8] && !grid[r][c+9] && !grid[r][c+10]
	if p1 {
		return true
	}
	return !grid[r][c] && !grid[r][c+1] && !grid[r][c+2] && !grid[r][c+3] &&
		grid[r][c+4] && !grid[r][c+5] && grid[r][c+6] && grid[r][c+7] && grid[r][c+8] && !grid[r][c+9] && grid[r][c+10]
}

func matchFinderLikeCol(grid [][]bool, r, c int) bool {
	p1 := grid[r][c] && !grid[r+1][c] && grid[r+2][c] && grid[r+3][c] && grid[r+4][c] && !grid[r+5][c] && grid[r+6][c] &&
		!grid[r+7][c] && !grid[r+8][c] && !grid[r+9][c] && !grid[r+10][c]
	if p1 {
		return true
	}
	return !grid[r][c] && !grid[r+1][c] && !grid[r+2][c] && !grid[r+3][c] &&
		grid[r+4][c] && !grid[r+5][c] && grid[r+6][c] && grid[r+7][c] && grid[r+8][c] && !grid[r+9][c] && grid[r+10][c]
}

func absInt(x int) int {
	if x < 0 {
		return -x
	}
	return x
}
