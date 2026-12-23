package engine

import (
	"errors"
	"fmt"
	"strings"

	"github.com/rivo/uniseg"
)

// Cell represents one terminal display column. A multi-column grapheme
// occupies one leading cell and one or more continuation cells.
type Cell struct {
	Grapheme     string
	Continuation bool
	ElementID    string
}

// Rect is expressed in zero-based terminal display cells.
type Rect struct{ X, Y, Width, Height int }

// Element records the layout bounds of a named view node.
type Element struct {
	controlPaint cssControlPaint
	transition   cssTransition
	disabled     bool
	ID           string
	Kind         string
	Bounds       Rect
	// Presentation-only SML metadata. The base frame stays plain text;
	// clients opt into ANSI colors through PaintGlowFrame.
	Glow               string
	GlowColor          string
	Accent             string
	HeaderStyle        string
	RowStyle           string
	Animation          string
	AnimationCurve     string
	AnimationRepeat    string
	AnimationDelayMS   int
	AnimationDirection string
	DurationMS         int
	Easing             string
	Foreground         string
	Background         string
	BorderColor        string
	FGGradient         string
	BorderGradient     string
}

// Frame is a validated, positioned terminal snapshot. No I/O is performed.
type Frame struct {
	Width    int
	Height   int
	Lines    []string
	Cells    [][]Cell
	Elements []Element
	Hotspots []Hotspot
}

type layoutBlock struct {
	lines    []string
	elements []Element
	spots    []Hotspot
}
type locatedBlock struct {
	block layoutBlock
	x, y  int
}

func cellLine(text string, width int) []Cell {
	result := make([]Cell, max(0, width))
	col := 0
	g := uniseg.NewGraphemes(text)
	for g.Next() {
		glyph := g.Str()
		if glyph == "\n" || glyph == "\r" {
			continue
		}
		w := g.Width()
		if glyph == "\t" {
			glyph = "    "
			w = 4
		}
		if w < 1 {
			continue
		}
		if col+w > width {
			break
		}
		result[col] = Cell{Grapheme: glyph}
		for step := 1; step < w; step++ {
			result[col+step].Continuation = true
		}
		col += w
	}
	return result
}

func cellLineText(cells []Cell) string {
	var result strings.Builder
	for _, cell := range cells {
		if cell.Continuation {
			continue
		}
		if cell.Grapheme == "" {
			result.WriteByte(' ')
		} else {
			result.WriteString(cell.Grapheme)
		}
	}
	return strings.TrimRight(result.String(), " ")
}
func renderCanvas(width, height int, children []locatedBlock) []string {
	if height == 0 {
		return nil
	}
	canvas := make([][]Cell, height)
	for i := range canvas {
		canvas[i] = make([]Cell, width)
	}
	for _, part := range children {
		for y, line := range part.block.lines {
			yy := part.y + y
			if yy < 0 || yy >= height || part.x >= width {
				continue
			}
			cells := cellLine(line, max(0, width-part.x))
			if part.x < 0 {
				continue
			}
			copy(canvas[yy][part.x:], cells)
		}
	}
	lines := make([]string, height)
	for y := range canvas {
		lines[y] = cellLineText(canvas[y])
	}
	return lines
}

// appendGeometry consumes a freshly rendered child's metadata. When this is
// the first nonempty child, reuse its slice instead of copying the subtree.
func appendGeometry[T any](dst, child []T) []T {
	if dst == nil && len(child) > 0 {
		return child
	}
	return append(dst, child...)
}

// offsetBlock consumes in.spots and in.elements; in.lines remains usable.
func offsetBlock(out *layoutBlock, in layoutBlock, x, y int) {
	spots, elements := len(out.spots), len(out.elements)
	out.spots = appendGeometry(out.spots, in.spots)
	out.elements = appendGeometry(out.elements, in.elements)
	if x == 0 && y == 0 {
		return
	}
	for i := spots; i < len(out.spots); i++ {
		out.spots[i].Line += y
		out.spots[i].Start += x
		out.spots[i].End += x
	}
	for i := elements; i < len(out.elements); i++ {
		out.elements[i].Bounds.X += x
		out.elements[i].Bounds.Y += y
	}
}
func (out *layoutBlock) mark(n Node, id string, width int) {
	actual := 0
	for _, line := range out.lines {
		if w := CellWidth(line); w > actual {
			actual = w
		}
	}
	if n.Kind == "row" || n.Kind == "grid" || n.Kind == "panel" {
		actual = width
	}
	out.elements = append(out.elements, Element{
		ID: id, Kind: n.Kind, Bounds: Rect{Width: min(actual, width), Height: len(out.lines)},
		Glow: n.Attr("glow", "none"), GlowColor: n.Attr("glow-color", ""),
		Accent: n.Attr("accent", ""), HeaderStyle: n.Attr("header-style", "default"), RowStyle: n.Attr("row-style", "plain"),
		Foreground: n.Attr("foreground", ""), Background: n.Attr("background", ""), BorderColor: n.Attr("border-color", ""),
		FGGradient: n.Attr("foreground-gradient", ""), BorderGradient: n.Attr("border-gradient", ""),
		Animation: n.Attr("animate", ""), AnimationCurve: n.Attr("animation-curve", ""), AnimationRepeat: n.Attr("animation-repeat", ""), AnimationDelayMS: boundedInt(n.Attr("animation-delay-ms", "0"), 0, 0, 10000), AnimationDirection: n.Attr("animation-direction", "normal"), DurationMS: boundedInt(n.Attr("duration-ms", "1800"), 1800, 250, 10000), Easing: n.Attr("easing", "ease-in-out"),
	})
}
func controlNode(n Node) bool {
	switch n.Kind {
	case "button", "link", "plugin-action", "toggle", "choice", "input", "number":
		return true
	}
	return false
}
func (v View) renderLayoutNodes(nodes []Node, values map[string]string, width, depth int, path string) (layoutBlock, error) {
	result := layoutBlock{}
	for index, n := range nodes {
		childPath := fmt.Sprintf("%s/%d:%s", path, index, n.Kind)
		child, err := v.renderLayoutNode(n, values, width, depth+1, childPath)
		if err != nil {
			return layoutBlock{}, err
		}
		y := len(result.lines)
		result.lines = append(result.lines, child.lines...)
		offsetBlock(&result, child, 0, y)
		if len(result.lines) > 3000 {
			return layoutBlock{}, errors.New("SML output row limit exceeded")
		}
	}
	return result, nil
}

// weightedGridWidths allocates complete display-cell columns. Every visible
// pane gets at least 14 cells; otherwise the parent grid collapses to one
// column instead of rendering broken or overlapping borders.
func weightedGridWidths(width, gap, count int, weights []int) ([]int, bool) {
	if count < 1 || count > 8 || gap < 0 {
		return nil, false
	}
	available := width - gap*(count-1)
	minWidth := 14
	if count == 1 {
		minWidth = 12
	}
	if available < count*minWidth {
		return nil, false
	}
	total := 0
	for i := 0; i < count; i++ {
		weight := 1
		if i < len(weights) {
			weight = weights[i]
		}
		if weight < 1 || weight > 16 {
			return nil, false
		}
		total += weight
	}
	result := make([]int, count)
	remainingWidth, remainingWeight := available, total
	for i := 0; i < count; i++ {
		weight := 1
		if i < len(weights) {
			weight = weights[i]
		}
		if i == count-1 {
			result[i] = remainingWidth
		} else {
			result[i] = remainingWidth * weight / remainingWeight
		}
		if result[i] < minWidth {
			return nil, false
		}
		remainingWidth -= result[i]
		remainingWeight -= weight
	}
	return result, true
}

func (v View) renderLayoutNode(n Node, values map[string]string, width, depth int, path string) (layoutBlock, error) {
	if depth > maxDepth {
		return layoutBlock{}, errors.New("SML layout depth exceeded")
	}
	width = max(12, min(240, width))
	n = v.responsiveNode(n)
	result := layoutBlock{}
	id := n.Attr("id", path)
	// Repeated component controls must get a stable, iteration-local identity.
	// Otherwise two <button id="inspect"> controls in a <repeat> produce a
	// duplicate hotspot error and the entire SML frame fails to render.
	if controlNode(n) && (strings.Contains(path, "/repeat:") ||
		strings.Contains(path, "/use:") || strings.Contains(path, "/include:")) {
		id = path + "/id:" + id
	}
	switch n.Kind {
	case "gradient", "derive":
		return result, nil
	case "box":
		childWidth, left := boxDimensions(n, width)
		var child layoutBlock
		var err error
		if hasStickyHeader(n) {
			child, err = v.renderStickyBox(n, values, childWidth, depth, path)
		} else if n.Attr("position", "static") == "relative" {
			child, err = v.renderPositionedBox(n, values, childWidth, depth, path)
		} else {
			child, err = v.renderLayoutNodes(n.Children, values, childWidth, depth, path)
		}
		if err != nil {
			return result, err
		}
		if !hasStickyHeader(n) {
			child = clipBoxViewport(n, values, child)
		}
		result.lines = boxLines(child.lines, childWidth, left)
		offsetBlock(&result, child, left, 0)
	case "column", "component", "screen":
		child, err := v.renderLayoutNodes(n.Children, values, width, depth, path)
		if err != nil {
			return result, err
		}
		result = child
	case "use":
		expanded, local, err := v.expandUse(n, values)
		if err != nil {
			return result, err
		}
		result, err = v.renderLayoutNodes(expanded, local, width, depth, path+"/use:"+n.Attr("name", ""))
		if err != nil {
			return result, err
		}
	case "include":
		component, err := v.component(n.Attr("name", ""))
		if err != nil {
			return result, err
		}
		result, err = v.renderLayoutNodes(component.Children, values, width, depth, path+"/include:"+n.Attr("name", ""))
		if err != nil {
			return result, err
		}
	case "if", "when":
		key := n.Attr("field", n.Attr("value", ""))
		value := values[key]
		matched := value != "" && value != "0" && value != "false" && value != "no"
		if n.Kind == "if" {
			matched = value == n.Attr("equals", "true")
		}
		yes := n.Children
		var no []Node
		for i, child := range n.Children {
			if child.Kind == "otherwise" {
				yes = n.Children[:i]
				no = child.Children
				break
			}
		}
		selected := yes
		if !matched {
			selected = no
		}
		var err error
		result, err = v.renderLayoutNodes(selected, values, width, depth, path+"/branch")
		if err != nil {
			return result, err
		}
	case "empty":
		if values[n.Attr("field", "")] != "" {
			return result, nil
		}
		var err error
		result, err = v.renderLayoutNodes(n.Children, values, width, depth, path+"/empty")
		if err != nil {
			return result, err
		}
	case "repeat":
		items, err := repeatItems(n, values[n.Attr("source", "")])
		if err != nil {
			return layoutBlock{}, err
		}
		seen := make(map[string]bool)
		for i, raw := range items {
			item := strings.TrimSpace(raw)
			identity, err := repeatInstanceID(n, item, i, seen)
			if err != nil {
				return layoutBlock{}, err
			}
			local := make(map[string]string, len(values)+2)
			for k, val := range values {
				local[k] = val
			}
			local[n.Attr("as", "item")] = item
			if indexAlias := n.Attr("index-as", ""); indexAlias != "" {
				local[indexAlias] = fmt.Sprintf("%d", i)
			}
			child, err := v.renderLayoutNodes(n.Children, local, width, depth, path+"/"+identity)
			if err != nil {
				return result, err
			}
			y := len(result.lines)
			result.lines = append(result.lines, child.lines...)
			offsetBlock(&result, child, 0, y)
			if len(result.lines) > 3000 {
				return layoutBlock{}, errors.New("SML repeat output limit exceeded")
			}
		}
	case "row", "grid":
		if n.Kind == "row" && n.Attr("display", "") == "flex" {
			var err error
			result, err = v.renderFlex(n, values, width, depth, path)
			if err != nil {
				return result, err
			}
			break
		}
		if len(n.Children) == 0 {
			return result, nil
		}
		cols := len(n.Children)
		if n.Kind == "grid" {
			cols = boundedInt(n.Attr("columns", "3"), 3, 1, 8)
		}
		if width < boundedInt(n.Attr("collapse-below", "65"), 65, 20, 240) {
			cols = 1
		}
		gap := boundedInt(n.Attr("gap", "2"), 2, 0, 8)
		cols = min(cols, len(n.Children))
		var weights []int
		if n.Kind == "grid" && n.Attr("weights", "") != "" {
			for _, part := range strings.Split(n.Attr("weights", ""), ",") {
				weights = append(weights, boundedInt(strings.TrimSpace(part), 1, 1, 16))
			}
		}
		if _, ok := weightedGridWidths(width, gap, cols, weights); !ok {
			cols = 1
		}
		for start := 0; start < len(n.Children); start += cols {
			count := min(cols, len(n.Children)-start)
			paneWidths, _ := weightedGridWidths(width, gap, count, weights)
			parts := make([]locatedBlock, 0, count)
			h := 0
			x := 0
			for col := 0; col < count; col++ {
				index := start + col
				childWidth := paneWidths[col]
				child, err := v.renderLayoutNode(n.Children[index], values, childWidth, depth+1, fmt.Sprintf("%s/%d:%s", path, index, n.Children[index].Kind))
				if err != nil {
					return layoutBlock{}, err
				}
				if len(child.lines) > h {
					h = len(child.lines)
				}
				parts = append(parts, locatedBlock{block: child, x: x})
				x += childWidth + gap
			}
			for i := range parts {
				switch n.Attr("align-items", "start") {
				case "center":
					parts[i].y = (h - len(parts[i].block.lines)) / 2
				case "end":
					parts[i].y = h - len(parts[i].block.lines)
				}
			}
			rendered := renderCanvas(width, h, parts)
			if start > 0 {
				result.lines = append(result.lines, make([]string, boundedInt(n.Attr("row-gap", "0"), 0, 0, 8))...)
			}
			baseY := len(result.lines)
			result.lines = append(result.lines, rendered...)
			for _, part := range parts {
				offsetBlock(&result, part.block, part.x, baseY+part.y)
			}
			if len(result.lines) > 3000 {
				return layoutBlock{}, errors.New("SML layout exceeds output limit")
			}
		}
	case "panel":
		padding := boundedInt(n.Attr("padding", "1"), 1, 0, 3)
		noBorder := n.Attr("border", "round") == "none"
		innerWidth := width - 2 - 2*padding
		if noBorder {
			innerWidth = width - padding
		}
		child, err := v.renderLayoutNodes(n.Children, values, max(12, innerWidth), depth, path)
		if err != nil {
			return result, err
		}
		title := interpolate(n.Attr("title", ""), values)
		result.lines = stylePanel(n, child.lines, title, width)
		offsetX, offsetY := 1+padding, 1+max(0, padding-1)
		if noBorder {
			offsetX = padding
			offsetY = 0
			if title != "" {
				offsetY++
			}
		}
		align := n.Attr("align", "left")
		if noBorder {
			align = "left"
		}
		for _, spot := range child.spots {
			if spot.Line >= 0 && spot.Line < len(child.lines) {
				shift := panelLineShift(child.lines[spot.Line], innerWidth, align)
				spot.Start += shift
				spot.End += shift
			}
			// The nested renderer must use >=12 columns, but a narrow panel
			// with padding 2..3 can display fewer. Clip the actionable area
			// to the *visible* panel interior before translating it.
			// A clipped control must not invalidate the entire SML frame.
			spot.Start = max(0, min(innerWidth, spot.Start))
			spot.End = max(0, min(innerWidth, spot.End))
			if spot.End <= spot.Start {
				continue
			}
			spot.Line += offsetY
			spot.Start += offsetX
			spot.End += offsetX
			result.spots = append(result.spots, spot)
		}
		for _, el := range child.elements {
			bounds, visible := panelVisibleBounds(el.Bounds, child.lines, innerWidth, align)
			if !visible {
				continue
			}
			bounds.X += offsetX
			bounds.Y += offsetY
			el.Bounds = bounds
			result.elements = append(result.elements, el)
		}
	case "section":
		title := trim(interpolate(n.Attr("title", ""), values), width)
		if title != "" {
			result.lines = append(result.lines, styleMetric(n, title, width), styleDivider(n, min(width, 60)))
		}
		child, err := v.renderLayoutNodes(n.Children, values, width, depth, path)
		if err != nil {
			return result, err
		}
		y := len(result.lines)
		result.lines = append(result.lines, child.lines...)
		offsetBlock(&result, child, 0, y)
	case "text":
		content := interpolate(n.Attr("value", strings.TrimSpace(n.Text)), values)
		padding := boundedInt(n.Attr("padding", "0"), 0, 0, 3)
		usable := max(1, width-2*padding-CellWidth(styleTone(n)))
		for _, line := range WrapText(content, usable) {
			result.lines = append(result.lines, styleMetric(n, line, width))
		}
	case "otherwise", "slot", "fill":
		return result, errors.New("unexpanded conditional, slot or fill")
	default:
		lines, err := v.node(n, values, width, depth)
		if err != nil {
			return result, err
		}
		result.lines = lines
		if controlNode(n) && len(lines) > 0 {
			interactive := controlEnabled(n, values)
			controlLine := 0
			if len(lines) == 3 {
				controlLine = 1
			}
			text := lines[controlLine]
			lead := CellWidth(text) - CellWidth(strings.TrimLeft(text, " "))
			right := CellWidth(strings.TrimRight(text, " "))
			right = min(right, width)
			if controlLine == 1 {
				lead, right = 1, min(width, CellWidth(text))-1
			}
			if interactive && right > lead {
				generic := ""
				if n.Kind == "button" || n.Kind == "link" {
					generic = n.Attr("action", "")
				}
				result.spots = append(result.spots, Hotspot{
					ID: id, Action: generic, Line: controlLine, Start: lead, End: right,
					Label: controlDisplayLabel(n, values), Page: n.Attr("page", ""), Command: n.Attr("command", ""),
					Kind: n.Kind, Key: n.Attr("key", ""), Options: controlOptions(n),
					PluginID: n.Attr("plugin", ""), PluginAction: n.Attr("action", ""),
					Arg: n.Attr("arg", ""), Source: n.Attr("source", ""), Bindings: n.Attr("bindings", ""),
					Min: boundedInt(n.Attr("min", "0"), 0, 0, 1000000),
					Max: boundedInt(n.Attr("max", "100"), 100, 0, 1000000),
				})
			}
		}
	}
	if len(result.lines) > 3000 {
		return layoutBlock{}, errors.New("SML render output exceeds limit")
	}
	result.mark(n, id, width)
	if controlNode(n) {
		element := &result.elements[len(result.elements)-1]
		element.controlPaint = v.controlPaint(n.Kind)
		if n.cssPaint != nil {
			element.controlPaint = *n.cssPaint
		}
		if v.styles != nil {
			element.transition = v.styles.Transitions[n.Kind]
		}
		element.disabled = !controlEnabled(n, values)
	}
	if n.Kind == "box" {
		childWidth, left := boxDimensions(n, width)
		result.elements[len(result.elements)-1].Bounds.X = left
		result.elements[len(result.elements)-1].Bounds.Width = childWidth
	}
	return result, nil
}

// RenderFrame lays out the actual tree, rather than reverse-matching control
// text from rendered output. Both cells and hotspots use display cell columns.
func (v View) RenderFrame(values map[string]string, width int) (Frame, error) {
	if width < 12 || width > 240 {
		return Frame{}, errors.New("SML frame width must be 12..240")
	}
	v.cssWidth = width
	resolved := v.ResolveBindings(values)
	block, err := v.renderLayoutNodes(v.Nodes, resolved, width, 0, "screen:"+v.Name)
	if err != nil {
		return Frame{}, err
	}
	frame := Frame{Width: width, Height: len(block.lines), Lines: block.lines, Elements: block.elements, Hotspots: block.spots}
	if frame.Height > 3000 {
		return Frame{}, errors.New("frame too tall")
	}
	frame.Cells = make([][]Cell, frame.Height)
	for y, line := range frame.Lines {
		frame.Cells[y] = cellLine(line, width)
	}
	idMap := map[string]bool{}
	for _, spot := range frame.Hotspots {
		if idMap[spot.ID] {
			return Frame{}, fmt.Errorf("duplicate visible control id %q", spot.ID)
		}
		idMap[spot.ID] = true
		if spot.Line < 0 || spot.Line >= frame.Height || spot.Start < 0 || spot.End > width {
			return Frame{}, fmt.Errorf("invalid control bounds for %q", spot.ID)
		}
		for x := spot.Start; x < spot.End; x++ {
			frame.Cells[spot.Line][x].ElementID = spot.ID
		}
	}
	return frame, nil
}
