package main

import (
	"flag"
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/JulesRiquier42/pxe-homelab/internal/server"
)

func main() {
	var c server.Config
	flag.StringVar(&c.Listen, "listen", "127.0.0.1:8080", "HTTP listen address")
	flag.StringVar(&c.BaseURL, "base-url", "http://192.168.1.10:8080", "URL reachable by boot clients")
	flag.StringVar(&c.DataDir, "data", "./data", "persistent state directory")
	flag.StringVar(&c.Assistant, "proxmox-assistant", "", "Proxmox ISO preparation executable")
	flag.StringVar(&c.Cert, "tls-cert", "", "TLS certificate file")
	flag.StringVar(&c.Key, "tls-key", "", "TLS private key file")
	flag.Parse()
	app, err := server.New(c)
	if err != nil {
		log.Fatal(err)
	}
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	go func() { <-stop; app.Close() }()
	if err = app.Serve(); err != nil {
		log.Fatal(err)
	}
}
