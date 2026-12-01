// The myna command. Everything it does is in internal/myna.
package main

import (
	"os"

	"github.com/costasmicha/myna/internal/myna"
)

func main() { os.Exit(myna.Main(os.Args[1:])) }
