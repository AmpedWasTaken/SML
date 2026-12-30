package engine

import (
	"strings"
	"testing"
)

func TestInteractiveLocalizationUsesHostBindingsAndPreservesAction(t *testing.T) {
	source := `<screen name="localization" version="3"><column><button id="next" label="NEXT" label-key="i18n.navigation.next" page="status"/><link id="help" label="HELP" label-key="i18n.navigation.help" command="help"/></column></screen>`
	view, err := Parse([]byte(source))
	if err != nil {
		t.Fatalf("parse localized controls: %v", err)
	}
	for _, tc := range []struct {
		label  string
		values map[string]string
	}{
		{"下一步", map[string]string{"i18n.navigation.next": "下一步", "i18n.navigation.help": "帮助"}},
		{"Далее", map[string]string{"i18n.navigation.next": "Далее", "i18n.navigation.help": "Помощь"}},
		{"NEXT", nil},
	} {
		frame, e := view.RenderFrame(tc.values, 80)
		if e != nil {
			t.Fatalf("render %q: %v", tc.label, e)
		}
		if len(frame.Hotspots) != 2 {
			t.Fatalf("expected 2 controls, got %d", len(frame.Hotspots))
		}
		control := frame.Hotspots[0]
		if control.Label != tc.label || control.Page != "status" || control.Command != "" {
			t.Errorf("control label or action changed: %+v", control)
		}
		if !strings.Contains(frame.Lines[control.Line], tc.label) {
			t.Fatalf("visible text differs from hotspot metadata: %q / %+v", frame.Lines[control.Line], control)
		}
		if control.Start >= control.End || control.End > 80 {
			t.Fatalf("invalid translated hotspot bounds: %+v", control)
		}
		midpoint := (control.Start + control.End) / 2
		selected, ok := frame.HitTest(midpoint, control.Line)
		if !ok || selected.ID != control.ID {
			t.Fatalf("translated label hit test failed: got %+v (ok=%v)", selected, ok)
		}
	}
}

func TestLocalizedControlLabelsRejectNonI18nBindings(t *testing.T) {
	for _, key := range []string{"user.name", "state.secret", "plugin.command", "i18n.{{secret}}", "i18n.test\nbad", "i18n.", strings.Repeat("i18n.long.", 20)} {
		source := `<screen name="test" version="3"><button label="SAFE" label-key="` + key + `" command="help"/></screen>`
		if _, err := Parse([]byte(source)); err == nil {
			t.Fatalf("accepted unsafe label-key %q", key)
		}
	}
}

func TestUnicodeLabelsAcrossControls(t *testing.T) {
	view, err := Parse([]byte(`<screen name="controls" version="3">
		<link label="Précédent" page="home"/>
		<plugin-action label="🌡️ 温度" plugin="weather" action="read"/>
		<toggle label="启用" key="state.enabled"/>
		<choice label="言語" key="state.lang" options="en,ja"/>
		<input label="Имя" key="state.name"/>
		<number label="数量" key="state.count"/>
	</screen>`))
	if err != nil {
		t.Fatal(err)
	}
	frame, err := view.RenderFrame(nil, 48)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"Précédent", "🌡️ 温度", "启用", "言語", "Имя", "数量"}
	if len(frame.Hotspots) != len(want) {
		t.Fatal(frame.Hotspots)
	}
	for i, spot := range frame.Hotspots {
		if spot.Label != want[i] || !strings.Contains(frame.Lines[spot.Line], want[i]) {
			t.Errorf("want %q, got %q / %+v", want[i], frame.Lines[spot.Line], spot)
		}
	}
}

func TestControlLabelLimitsAndIdentifiers(t *testing.T) {
	parse := func(label, action string) error {
		_, err := Parse([]byte(`<screen name="a"><button label="` + label + `" action="` + action + `"/></screen>`))
		return err
	}
	for _, label := range []string{"A _./:+-9", strings.Repeat("é", 47), strings.Repeat("界", 23) + "A"} {
		if err := parse(label, "app.read"); err != nil {
			t.Errorf("label %q: %v", label, err)
		}
	}
	for _, label := range []string{
		"", " Bad", "A;B", "Go\x1b", "A&#13;B", "X\u0085Y", "A\u2028B", "A\u202eB", "A\u2066B",
		"\u0301", "A\u200d", "A" + strings.Repeat("\u0301", 47), strings.Repeat("界", 24), strings.Repeat("A", 48),
	} {
		if err := parse(label, "app.read"); err == nil {
			t.Errorf("accepted label %q", label)
		}
	}
	if err := parse("保存", "file.保存"); err == nil {
		t.Error("accepted a non-ASCII action ID")
	}
}

func TestUnsafeTranslationKeepsFallback(t *testing.T) {
	view, err := Parse([]byte(`<screen name="a"><button label="Help" command="help" label-key="i18n.help"/></screen>`))
	if err != nil {
		t.Fatal(err)
	}
	for _, value := range []string{
		"Hi\x1b[31m", "Hi\rthere", "Hi\u202ethere", "Hi\u2067there", "Hi\xff", "A" + strings.Repeat("\u0301", 47),
	} {
		frame, err := view.RenderFrame(map[string]string{"i18n.help": value}, 24)
		if err != nil || len(frame.Hotspots) != 1 || frame.Hotspots[0].Label != "Help" || !strings.Contains(frame.Lines[0], "Help") {
			t.Errorf("translation %q: lines %q, hotspots %+v, err %v", value, frame.Lines, frame.Hotspots, err)
		}
	}
}

func TestInteractiveLocaleFallbackAndCellBounds(t *testing.T) {
	view, err := Parse([]byte(`<screen name="test" version="3"><button label="GO BACK" label-key="i18n.nav.back" command="help"/></screen>`))
	if err != nil {
		t.Fatal(err)
	}
	for _, value := range []string{"", strings.Repeat("安全", 100), "\x1b[31m SECRET \x1b[0m"} {
		frame, e := view.RenderFrame(map[string]string{"i18n.nav.back": value}, 24)
		if e != nil {
			t.Fatalf("render bounded label: %v", e)
		}
		if len(frame.Lines) == 0 || len(frame.Hotspots) != 1 {
			t.Fatalf("missing visible control: %+v", frame)
		}
		if CellWidth(frame.Lines[0]) > 24 {
			t.Fatalf("localized label overflow: %q", frame.Lines[0])
		}
		if frame.Hotspots[0].End > 24 {
			t.Fatal("hotspot exceeds viewport")
		}
		if value == "" && frame.Hotspots[0].Label != "GO BACK" {
			t.Fatal("English fallback was not preserved")
		}
		if strings.Contains(frame.Lines[0], "\x1b") {
			t.Fatal("ANSI control sequence leaked")
		}
	}
}
