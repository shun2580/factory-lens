// Command factory-lens will read the records of a factory run and report which step to improve next.
// The specification is docs/spec.md. Nothing of it is implemented yet.
package main

import (
	"fmt"
	"io"
	"os"
)

func main() {
	os.Exit(run(os.Stderr))
}

// run reports that there is nothing to do yet and returns a non-zero status, so that no caller takes it for a result.
func run(stderr io.Writer) int {
	fmt.Fprintln(stderr, "factory-lens: not implemented yet (see docs/spec.md)")
	return 1
}
