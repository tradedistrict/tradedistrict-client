package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadMissingGivesDefaults(t *testing.T) {
	c, err := Load(filepath.Join(t.TempDir(), "config.json"))
	if err != nil {
		t.Fatal(err)
	}
	if c != Defaults() {
		t.Fatalf("got %+v", c)
	}
	if c.House != 110 || c.IntervalMinutes != 60 || !c.AutoUpdateAddon || c.APIBase != "https://tradedistrict.app" {
		t.Fatalf("bad defaults %+v", c)
	}
}

func TestPartialFileKeepsDefaults(t *testing.T) {
	p := filepath.Join(t.TempDir(), "config.json")
	os.WriteFile(p, []byte(`{"wowDir":"D:\\WoW\\_forever_","apiBase":"http://x/"}`), 0o644)
	c, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}
	if c.WowDir != `D:\WoW\_forever_` || c.APIBase != "http://x" || c.House != 110 || !c.AutoUpdateAddon || c.IntervalMinutes != 60 {
		t.Fatalf("got %+v", c)
	}
}

func TestExplicitFalseAutoUpdateIsKept(t *testing.T) {
	p := filepath.Join(t.TempDir(), "config.json")
	os.WriteFile(p, []byte(`{"autoUpdateAddon":false,"intervalMinutes":5}`), 0o644)
	c, _ := Load(p)
	if c.AutoUpdateAddon {
		t.Fatal("autoUpdateAddon should be false")
	}
	if c.IntervalMinutes != MinInterval {
		t.Fatalf("interval not clamped: %d", c.IntervalMinutes)
	}
}

func TestSaveRoundTrip(t *testing.T) {
	p := filepath.Join(t.TempDir(), "sub", "config.json")
	c := Defaults()
	c.WowDir = "X"
	c.House = 111
	c.InstalledAddonVersion = "0.1.0"
	c.AutoUpdateAddon = false
	if err := Save(p, c); err != nil {
		t.Fatal(err)
	}
	got, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}
	if got != c {
		t.Fatalf("got %+v want %+v", got, c)
	}
}

func TestInvalidJSON(t *testing.T) {
	p := filepath.Join(t.TempDir(), "config.json")
	os.WriteFile(p, []byte(`{nope`), 0o644)
	c, err := Load(p)
	if err == nil {
		t.Fatal("expected error")
	}
	if c != Defaults() {
		t.Fatal("expected defaults on error")
	}
}
