package render

const minCut = 8

// fit cuts the cells of the columns named in order, one column after another, until the table is no wider
// than width. A column keeps at least minCut characters and its header's width. Folder keeps a path's end,
// the others their start. A width of 0 cuts nothing.
func fit(width int, headers []string, rows [][]string, order []string) [][]string {
	if width <= 0 || len(rows) == 0 {
		return rows
	}
	widths := make([]int, len(headers))
	for i, h := range headers {
		widths[i] = columns(h)
		for _, r := range rows {
			widths[i] = max(widths[i], columns(r[i]))
		}
	}
	total := 2 * (len(headers) - 1)
	for _, w := range widths {
		total += w
	}
	out := make([][]string, len(rows))
	for j, r := range rows {
		out[j] = append([]string(nil), r...)
	}
	for _, name := range order {
		if total <= width {
			break
		}
		i := indexOf(headers, name)
		if i < 0 {
			continue
		}
		target := max(minCut, columns(headers[i]), widths[i]-(total-width))
		if target >= widths[i] {
			continue
		}
		for _, r := range out {
			r[i] = cut(r[i], target, name == "Folder")
		}
		total -= widths[i] - target
		widths[i] = target
	}
	return out
}

// cut shortens s to at most n terminal columns with …: at its start when keepEnd, else at its end. A wide
// character that would overflow goes whole, as does a combining mark whose letter goes.
func cut(s string, n int, keepEnd bool) string {
	if columns(s) <= n {
		return s
	}
	runes := []rune(s)
	room := n - 1
	if keepEnd {
		start := len(runes)
		for start > 0 && runeColumns(runes[start-1]) <= room {
			start--
			room -= runeColumns(runes[start])
		}
		for start < len(runes) && runeColumns(runes[start]) == 0 {
			start++
		}
		return "…" + string(runes[start:])
	}
	end := 0
	for end < len(runes) && runeColumns(runes[end]) <= room {
		room -= runeColumns(runes[end])
		end++
	}
	return string(runes[:end]) + "…"
}

func indexOf(list []string, s string) int {
	for i, x := range list {
		if x == s {
			return i
		}
	}
	return -1
}
