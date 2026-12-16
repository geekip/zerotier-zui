package main

import (
	"log"

	"zerotier-zui/internal/server"
)

func main() {
	if err := server.Run(); err != nil {
		log.Fatal(err)
	}
}
