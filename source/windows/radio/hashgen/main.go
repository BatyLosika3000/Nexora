// Generates the DLL integrity constant for local, explicitly requested builds.
package main

import (
	"crypto/sha256"
	"fmt"
	"os"
)

func main() {
	if len(os.Args) != 3 {
		fmt.Fprintln(os.Stderr, "usage: hashgen <DLL> <radio_hash_windows.go>")
		os.Exit(2)
	}
	data, err := os.ReadFile(os.Args[1])
	if err != nil {
		panic(err)
	}
	source := fmt.Sprintf("// Code generated for this exact native DLL. Regenerate after rebuilding it.\npackage main\n\nconst radioDLLSHA256 = \"%x\"\n", sha256.Sum256(data))
	if err = os.WriteFile(os.Args[2], []byte(source), 0644); err != nil {
		panic(err)
	}
}
