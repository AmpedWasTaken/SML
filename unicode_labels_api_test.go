package sml_test

import (
	"strings"
	"testing"

	sml "github.com/AmpedWasTaken/SML"
)

func TestUnicodeActionLabelUsesTerminalCells(t *testing.T) {
	const label = "Cafe\u0301 保存👩🏽‍💻"
	view, err := sml.Parse([]byte(`<screen name="actions"><button id="save" label="` + label + `" action="file.save"/></screen>`))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		width int
		line  string
		end   int
	}{
		{32, "[ " + label + " ]", 15},
		{12, "[ Cafe\u0301 保存", 11}, // One spare cell cannot fit the emoji.
	} {
		frame, err := view.RenderFrame(nil, tc.width)
		if err != nil {
			t.Fatal(err)
		}
		if len(frame.Hotspots) != 1 || strings.TrimRight(frame.Lines[0], " ") != tc.line {
			t.Fatalf("width %d: lines %q, hotspots %+v", tc.width, frame.Lines, frame.Hotspots)
		}
		spot := frame.Hotspots[0]
		if spot.Start != 0 || spot.End != tc.end || spot.Label != label {
			t.Fatalf("width %d: %+v", tc.width, spot)
		}
		for x := 0; x < tc.end; x++ {
			if hit, ok := frame.HitTest(x, 0); !ok || hit.ID != "save" || hit.Action != "file.save" {
				t.Fatalf("width %d, cell %d: hit %+v, ok=%v", tc.width, x, hit, ok)
			}
		}
		if _, ok := frame.HitTest(tc.end, 0); ok {
			t.Fatalf("width %d: hit outside the visible control", tc.width)
		}
	}
}
