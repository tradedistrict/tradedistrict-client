package logx

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRotates(t *testing.T) {
	p := filepath.Join(t.TempDir(), "client.log")
	r, err := Open(p, 100)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	line := strings.Repeat("a", 60) + "\n"
	for i := 0; i < 3; i++ {
		if _, err := r.Write([]byte(line)); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := os.Stat(p + ".1"); err != nil {
		t.Fatal("no rotated file")
	}
	st, _ := os.Stat(p)
	if st.Size() > 100 {
		t.Fatalf("log not rotated, size %d", st.Size())
	}
}
