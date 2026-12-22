package preview

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writePkg(t *testing.T, dir, version string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "package.json"), []byte(`{"version":"`+version+`"}`), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestFindStylesTailwind4WithoutCLI(t *testing.T) {
	root := t.TempDir()
	app := filepath.Join(root, "apps", "admin")
	writePkg(t, app, "1.0.0")
	store := filepath.Join(root, "node_modules", ".pnpm", "@tailwindcss+vite@4.3.3", "node_modules")
	writePkg(t, filepath.Join(store, "@tailwindcss", "vite"), "4.3.3")
	writePkg(t, filepath.Join(store, "@tailwindcss", "node"), "4.3.3")
	writePkg(t, filepath.Join(store, "@tailwindcss", "oxide"), "4.3.3")
	writePkg(t, filepath.Join(app, "node_modules", "tailwindcss"), "4.3.3")
	if err := os.MkdirAll(filepath.Join(app, "node_modules", "@tailwindcss"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(store, "@tailwindcss", "vite"), filepath.Join(app, "node_modules", "@tailwindcss", "vite")); err != nil {
		t.Fatal(err)
	}

	st, err := FindStyles(root, "apps/admin/app/Comp.vue", "", "")
	if err != nil || st == nil {
		t.Fatalf("FindStyles = %v, %v", st, err)
	}
	if st.CLI != "" || !strings.HasSuffix(st.Compiler, filepath.Join("@tailwindcss", "node")) || !strings.HasSuffix(st.Oxide, filepath.Join("@tailwindcss", "oxide")) {
		t.Fatalf("got CLI %q, compiler %q, oxide %q", st.CLI, st.Compiler, st.Oxide)
	}

	if err := os.RemoveAll(filepath.Join(app, "node_modules", "@tailwindcss")); err != nil {
		t.Fatal(err)
	}
	if _, err := FindStyles(root, "apps/admin/app/Comp.vue", "", ""); err == nil || !strings.Contains(err.Error(), "can't build its styles") {
		t.Fatalf("without any Tailwind 4 build package: %v", err)
	}
}
