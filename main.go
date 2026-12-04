// Command awxlog downloads job and workflow logs from AWX, AAP and Ascender.
package main

import (
	"os"

	"github.com/jvzantvoort/awxlog/cmd"
)

func main() {
	os.Exit(cmd.Execute())
}
