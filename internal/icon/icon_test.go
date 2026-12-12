package icon

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestICOHeader(t *testing.T) {
	b := ICO(16, 32)
	var hdr [3]uint16
	binary.Read(bytes.NewReader(b), binary.LittleEndian, &hdr)
	if hdr != [3]uint16{0, 1, 2} {
		t.Fatalf("header %v", hdr)
	}
	want := 6 + 2*16 + (40 + 16*16*4 + 4*16) + (40 + 32*32*4 + 4*32)
	if len(b) != want {
		t.Fatalf("len %d want %d", len(b), want)
	}
}

func TestCommittedIconIsCurrent(t *testing.T) {
	_, file, _, _ := runtime.Caller(0)
	committed, err := os.ReadFile(filepath.Join(filepath.Dir(file), "..", "..", "assets", "icon.ico"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(committed, ICO(Sizes...)) {
		t.Fatal("assets/icon.ico is stale; run: go run ./cmd/genicon")
	}
}
