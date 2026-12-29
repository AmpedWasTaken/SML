package engine

// panelVisibleSpan clips a child's range before applying stylePanel's alignment.
// A wide grapheme that cannot fit leaves a blank cell outside the child.
// Keep the allocated width of layout elements when the line fits unchanged.
func panelVisibleSpan(line string, width int, align string, start, end int) (int, int) {
	clipped := ClipCells(line, width)
	used := CellWidth(clipped)
	if len(clipped) < len(line) {
		end = min(end, used)
	}

	shift := 0
	switch align {
	case "center":
		shift = (width - used) / 2
	case "right":
		shift = width - used
	}
	return max(0, start+shift), min(width, end+shift)
}

// panelVisibleBounds returns the rectangular union of the visible cells of
// a child element. For a multi-line element in a per-line aligned panel the
// union may contain whitespace, but never includes the enclosing border or
// cells clipped from the child. Empty geometry is omitted from the frame.
func panelVisibleBounds(bounds Rect, lines []string, width int, align string) (Rect, bool) {
	top, bottom := max(0, bounds.Y), min(len(lines), bounds.Y+bounds.Height)
	left, right := width, 0
	first, last := bottom, top
	for y := top; y < bottom; y++ {
		x0, x1 := panelVisibleSpan(lines[y], width, align, bounds.X, bounds.X+bounds.Width)
		if x1 <= x0 {
			continue
		}
		left, right = min(left, x0), max(right, x1)
		first, last = min(first, y), max(last, y+1)
	}
	if left >= right || first >= last {
		return Rect{}, false
	}
	return Rect{X: left, Y: first, Width: right - left, Height: last - first}, true
}
