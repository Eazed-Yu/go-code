package main

import (
	"log"

	"github.com/eazed/go-code/cmd"
)

func main() {
	if err := cmd.Execute(); err != nil {
		log.Fatal(err)
	}
}
