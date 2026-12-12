package wow

import (
	"os"
	"path/filepath"
	"testing"
)

func mk(t *testing.T, parts ...string) string {
	t.Helper()
	p := filepath.Join(parts...)
	if err := os.MkdirAll(p, 0o755); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestCheck(t *testing.T) {
	root := t.TempDir()
	good := mk(t, root, "good", "Interface", "AddOns")
	_ = good
	if err := Check(filepath.Join(root, "good")); err != nil {
		t.Fatal(err)
	}
	mk(t, root, "empty")
	if err := Check(filepath.Join(root, "empty")); err == nil {
		t.Fatal("empty folder accepted")
	}
	if err := Check(filepath.Join(root, "missing")); err == nil {
		t.Fatal("missing folder accepted")
	}
	if err := Check(""); err == nil {
		t.Fatal("empty path accepted")
	}
}

func TestAddOnsDirCreatesAddOnsWhenInterfaceExists(t *testing.T) {
	root := t.TempDir()
	mk(t, root, "Interface")
	got, err := AddOnsDir(root)
	if err != nil {
		t.Fatal(err)
	}
	if got != filepath.Join(root, "Interface", "AddOns") {
		t.Fatalf("got %s", got)
	}
	if st, err := os.Stat(got); err != nil || !st.IsDir() {
		t.Fatal("AddOns not created")
	}
}

func TestAddOnsDirDoesNotCreateInterface(t *testing.T) {
	root := t.TempDir()
	if _, err := AddOnsDir(root); err == nil {
		t.Fatal("expected error")
	}
	if _, err := os.Stat(filepath.Join(root, "Interface")); err == nil {
		t.Fatal("Interface was created")
	}
}

func TestDetectAndNormalize(t *testing.T) {
	root := t.TempDir()
	wowRoot := filepath.Join(root, "World of Warcraft")
	forever := mk(t, wowRoot, FlavorDir, "Interface", "AddOns")
	forever = filepath.Dir(filepath.Dir(forever))
	got := Detect([]string{"", filepath.Join(root, "nope"), FromInstallPath(filepath.Join(wowRoot, "_retail_")), forever})
	if got != forever {
		t.Fatalf("detect got %q want %q", got, forever)
	}
	if Detect([]string{filepath.Join(root, "nope")}) != "" {
		t.Fatal("detected a missing folder")
	}
	for _, in := range []string{wowRoot, forever, filepath.Join(forever, "Interface"), filepath.Join(forever, "Interface", "AddOns")} {
		if n := Normalize(in); n != forever {
			t.Errorf("Normalize(%q) = %q", in, n)
		}
	}
}

func TestFromInstallPath(t *testing.T) {
	cases := map[string]string{
		`C:\Games\World of Warcraft\_retail_\`: filepath.Join(`C:\Games\World of Warcraft`, FlavorDir),
		`C:\Games\World of Warcraft`:           filepath.Join(`C:\Games\World of Warcraft`, FlavorDir),
		"":                                     "",
	}
	for in, want := range cases {
		if got := FromInstallPath(in); got != want {
			t.Errorf("FromInstallPath(%q) = %q want %q", in, got, want)
		}
	}
}
