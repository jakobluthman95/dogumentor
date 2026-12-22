package preview

import (
	"reflect"
	"testing"
)

func TestExports(t *testing.T) {
	cases := []struct {
		path, src, framework string
		want                 []Export
	}{
		{"a/Card.vue", "<template/>", "vue", []Export{{"default", "Card"}}},
		{"a/a11y-viewer.tsx", "export function Row() {}\nexport function A11yViewer() {}\nexport type Props = {}\nconst x = 1", "react", []Export{{"A11yViewer", "A11yViewer"}, {"Row", "Row"}}},
		{"a/Button.tsx", "export default function Button() {}\nexport const SIZE = 1\nexport const Icon = () => null", "react", []Export{{"default", "Button"}, {"Icon", "Icon"}}},
		{"a/x.tsx", "const Panel = () => null\nexport default memo(Panel);\nexport { Helper, type T, Other as Shown }", "react", []Export{{"default", "Panel"}, {"Helper", "Helper"}, {"Shown", "Shown"}}},
		{"a/util.ts", "export const value = 1", "react", nil},
	}
	for _, c := range cases {
		if got := Exports(c.path, c.src, c.framework); !reflect.DeepEqual(got, c.want) {
			t.Errorf("Exports(%s) = %v, want %v", c.path, got, c.want)
		}
	}
}
