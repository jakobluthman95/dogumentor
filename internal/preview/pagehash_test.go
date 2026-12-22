package preview

import "testing"

func TestPageSetupHashes(t *testing.T) {
	setup := "export function wrap(node) { return node }\n"
	overlay := map[string]string{"/repo/app/pages/bar.vue": "<template>old</template>"}
	old, now := PageSetupHashes(setup, overlay)

	t.Run("same input, same hashes", func(t *testing.T) {
		o, n := PageSetupHashes(setup, map[string]string{"/repo/app/pages/bar.vue": "<template>old</template>"})
		if o != old || n != now {
			t.Fatalf("got %s %s, want %s %s", o, n, old, now)
		}
	})

	t.Run("setup change moves both", func(t *testing.T) {
		o, n := PageSetupHashes(setup+"// changed\n", overlay)
		if o == old || n == now {
			t.Fatalf("old %s→%s, new %s→%s: both should change", old, o, now, n)
		}
	})

	overlays := map[string]map[string]string{
		"file added to the overlay": {"/repo/app/pages/bar.vue": "<template>old</template>", "/repo/nuxt.config.ts": "export default {}"},
		"file content changed":      {"/repo/app/pages/bar.vue": "<template>older</template>"},
		"file dropped":              {},
		"file renamed":              {"/repo/app/pages/baz.vue": "<template>old</template>"},
	}
	for name, ov := range overlays {
		t.Run(name+" moves only old", func(t *testing.T) {
			o, n := PageSetupHashes(setup, ov)
			if o == old {
				t.Errorf("old hash stayed %s", o)
			}
			if n != now {
				t.Errorf("new hash moved %s→%s", now, n)
			}
		})
	}
}
