// Command genicon writes assets/icon.ico (run from the client folder: go run ./cmd/genicon).
package main

import (
	"image/png"
	"log"
	"os"

	"tradedistrict/client/internal/icon"
)

func main() {
	if err := os.WriteFile("assets/icon.ico", icon.ICO(icon.Sizes...), 0o644); err != nil {
		log.Fatal(err)
	}
	if len(os.Args) > 1 { // optional PNG preview path
		f, err := os.Create(os.Args[1])
		if err != nil {
			log.Fatal(err)
		}
		defer f.Close()
		png.Encode(f, icon.Render(256))
	}
}
