// easypxe: a simple PXE boot server with a web UI.
package main

import (
	"flag"
	"fmt"
	"log"
	"os"

	"github.com/eliasthecactus/easypxe/internal/app"
	"github.com/eliasthecactus/easypxe/internal/config"
)

// version is set at build time: -ldflags "-X main.version=v0.1.0".
var version = "dev"

func main() {
	showVersion := flag.Bool("version", false, "print the version and exit")
	flag.Parse()
	if *showVersion {
		fmt.Println(version)
		return
	}
	log.SetFlags(log.LstdFlags)
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("config: %v", err)
	}
	a, err := app.New(cfg, version)
	if err != nil {
		log.Fatalf("startup: %v", err)
	}
	if err := a.Run(); err != nil {
		log.Printf("error: %v", err)
		os.Exit(1)
	}
}
