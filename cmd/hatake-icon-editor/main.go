// hatake-icon エディタのエントリポイント。
//
//	hatake-icon-editor [file.txt]
package main

import (
	"os"

	"fyne.io/fyne/v2/app"

	"hatake-icon-editor/internal/ui"
)

func main() {
	a := app.NewWithID("io.github.hatake-icon-editor")
	path := ""
	if len(os.Args) > 1 {
		path = os.Args[1]
	}
	ui.Run(a, path)
}
