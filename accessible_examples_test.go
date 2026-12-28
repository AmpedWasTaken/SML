package sml_test

import (
	"fmt"
	"strings"
	"testing"

	sml "github.com/AmpedWasTaken/SML"
)

func TestAccessibleExamples(t *testing.T) {
	values := map[string]string{"app.ready": "false", "ui.focus": "Retry"}
	for _, tc := range []struct {
		name string
		cues []string
	}{
		{"badges", []string{"Online", "Queued", "東京"}},
		{"alerts", []string{"WARN: offline", "Reconnect and retry."}},
		{"controls", []string{"Focus: Retry", "Save (disabled)", "Save needs a link."}},
	} {
		view, err := sml.ParseFile("examples/accessible-" + tc.name + ".sml")
		if err != nil {
			t.Fatal(err)
		}
		for _, width := range []int{20, 40} {
			t.Run(fmt.Sprintf("%s/%d", tc.name, width), func(t *testing.T) {
				frame, err := view.RenderFrame(values, width)
				if err != nil {
					t.Fatal(err)
				}
				lines, err := sml.PaintGlowFrame(frame, sml.GlowOptions{NoColor: true})
				if err != nil {
					t.Fatal(err)
				}
				plain := strings.Join(lines, "\n")
				if strings.Contains(plain, "\x1b") {
					t.Errorf("unexpected escape sequence in %q", plain)
				}
				for _, cue := range tc.cues {
					if !strings.Contains(plain, cue) {
						t.Errorf("missing %q in %q", cue, plain)
					}
				}
				if tc.name == "controls" {
					if order := frame.FocusOrder(); len(order) != 1 || order[0].ID != "retry" {
						t.Errorf("expected only retry to be focusable, got %+v", order)
					}
				}
			})
		}
	}
}
