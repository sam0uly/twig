package ansi

// cubeSteps holds the channel intensities for the xterm-256 6x6x6 color cube.
var cubeSteps = [6]uint8{0x00, 0x5f, 0x87, 0xaf, 0xd7, 0xff}

// ansi16Palette holds standard VGA/xterm RGB values for the 16 ANSI colors.
var ansi16Palette = [16][3]uint8{
	{0x00, 0x00, 0x00}, // 0 black
	{0xcd, 0x00, 0x00}, // 1 red
	{0x00, 0xcd, 0x00}, // 2 green
	{0xcd, 0xcd, 0x00}, // 3 yellow
	{0x00, 0x00, 0xee}, // 4 blue
	{0xcd, 0x00, 0xcd}, // 5 magenta
	{0x00, 0xcd, 0xcd}, // 6 cyan
	{0xe5, 0xe5, 0xe5}, // 7 white
	{0x7f, 0x7f, 0x7f}, // 8 bright black
	{0xff, 0x00, 0x00}, // 9 bright red
	{0x00, 0xff, 0x00}, // 10 bright green
	{0xff, 0xff, 0x00}, // 11 bright yellow
	{0x5c, 0x5c, 0xff}, // 12 bright blue
	{0xff, 0x00, 0xff}, // 13 bright magenta
	{0x00, 0xff, 0xff}, // 14 bright cyan
	{0xff, 0xff, 0xff}, // 15 bright white
}

func distSq(r1, g1, b1, r2, g2, b2 uint8) int {
	dr := int(r1) - int(r2)
	dg := int(g1) - int(g2)
	db := int(b1) - int(b2)
	return dr*dr + dg*dg + db*db
}

func nearestCubeIndex(v uint8) int {
	best := 0
	bestDist := 1 << 30
	for i, step := range cubeSteps {
		d := int(v) - int(step)
		if d < 0 {
			d = -d
		}
		if d < bestDist {
			bestDist = d
			best = i
		}
	}
	return best
}

// rgbTo256 quantizes an sRGB color to the nearest fixed xterm-256 palette
// slot (16..231 color cube or 232..255 grayscale ramp).
func rgbTo256(r, g, b uint8) uint8 {
	ri := nearestCubeIndex(r)
	gi := nearestCubeIndex(g)
	bi := nearestCubeIndex(b)
	cubeIdx := uint8(16 + 36*ri + 6*gi + bi)
	cubeDist := distSq(r, g, b, cubeSteps[ri], cubeSteps[gi], cubeSteps[bi])

	avg := (int(r) + int(g) + int(b)) / 3
	grayIdx := min(max((avg-8+5)/10, 0), 23)
	grayVal := uint8(8 + 10*grayIdx)
	grayDist := distSq(r, g, b, grayVal, grayVal, grayVal)

	if grayDist < cubeDist {
		return uint8(232 + grayIdx)
	}
	return cubeIdx
}

// rgbTo16 quantizes an sRGB color to the nearest standard ANSI 16-color index
// (0..15).
func rgbTo16(r, g, b uint8) uint8 {
	best := uint8(0)
	bestDist := 1 << 30
	for i, c := range ansi16Palette {
		d := distSq(r, g, b, c[0], c[1], c[2])
		if d < bestDist {
			bestDist = d
			best = uint8(i)
		}
	}
	return best
}
