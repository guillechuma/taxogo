package main

import (
	"fmt"
	"github.com/guillechuma/taxogo/internal/testfixture"
	"os"
)

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: go run ./testdata NEW_DIRECTORY")
		os.Exit(2)
	}
	id, err := testfixture.Create(os.Args[1])
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println(id)
}
