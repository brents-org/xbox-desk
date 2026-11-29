package main

import (
	"fmt"
	"os"
)

func main() {
	fmt.Fprintln(os.Stderr, "xbox-desk runs on Windows only")
	os.Exit(1)
}
