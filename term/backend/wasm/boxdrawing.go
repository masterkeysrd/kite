package wasm

type arms uint8

const (
	north arms = 1 << iota
	east
	south
	west
)

type lineStyle uint8

const (
	single lineStyle = iota
	double
	rounded
	heavy
)

type border struct {
	arms  arms
	style lineStyle
}

type boxEntry struct {
	border border
	ok     bool
}

const (
	boxRangeMin rune = 0x2500
	boxRangeMax rune = 0x257F
)

var boxTable = func() [boxRangeMax - boxRangeMin + 1]boxEntry {
	var table [boxRangeMax - boxRangeMin + 1]boxEntry
	shapes := []arms{
		east | west,
		north | south,
		east | south,
		west | south,
		east | north,
		west | north,
		north | east | south,
		north | west | south,
		west | south | east,
		west | north | east,
		north | east | south | west,
	}

	for style, alphabet := range map[lineStyle]string{
		single: "─│┌┐└┘├┤┬┴┼",
		double: "═║╔╗╚╝╠╣╦╩╬",
		heavy:  "━┃┏┓┗┛┣┫┳┻╋",
	} {
		for i, r := range []rune(alphabet) {
			table[r-boxRangeMin] = boxEntry{border: border{arms: shapes[i], style: style}, ok: true}
		}
	}

	for i, r := range []rune("╭╮╰╯") {
		table[r-boxRangeMin] = boxEntry{border: border{arms: shapes[i+2], style: rounded}, ok: true}
	}
	return table
}()

func boxDrawingSegments(r rune) (border, bool) {
	if r < boxRangeMin || r > boxRangeMax {
		return border{}, false
	}
	entry := boxTable[r-boxRangeMin]
	return entry.border, entry.ok
}
