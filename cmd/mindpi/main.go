package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net"
	"os"
	"strconv"

	"github.com/sunaipa5/mindpi/internal/config"
	"github.com/sunaipa5/mindpi/internal/dialer"
	"github.com/sunaipa5/mindpi/internal/dns"
	"github.com/sunaipa5/mindpi/internal/proxy"
	"github.com/sunaipa5/mindpi/internal/strategy"
)

var version = "dev"

func main() {
	var (
		configPath   string
		listenAddr   string
		port         int
		strategyType string
	)

	flag.StringVar(&configPath, "config", "", "path to JSON config file")
	flag.StringVar(&configPath, "c", "", "path to JSON config file")
	flag.StringVar(&listenAddr, "listen", "", "listen address (host:port)")
	flag.StringVar(&listenAddr, "l", "", "listen address (host:port)")
	flag.IntVar(&port, "port", 0, "listen port (1-65535)")
	flag.IntVar(&port, "p", 0, "listen port (1-65535)")
	flag.StringVar(&strategyType, "strategy", "", "strategy type (none, frag, split, snifrag, chain)")
	flag.StringVar(&strategyType, "s", "", "strategy type (none, frag, split, snifrag, chain)")
	getDefault := flag.Bool("getdefault", false, "print default JSON config and exit")

	flag.Usage = func() {
		out := flag.CommandLine.Output()
		printAscii(out)
		fmt.Fprintf(out, "\nMinimal SOCKS5/HTTP anti-DPI proxy %s\n\n", version)
		fmt.Fprintf(out, "Usage:\n")
		fmt.Fprintf(out, "  mindpi [options]\n\n")
		fmt.Fprintf(out, "Options:\n")
		fmt.Fprintf(out, "  -c, -config <path>     Path to JSON configuration file (optional)\n")
		fmt.Fprintf(out, "  -l, -listen <addr>     Listen address, overrides config (e.g. 127.0.0.1:9050, 0.0.0.0:9050)\n")
		fmt.Fprintf(out, "  -p, -port <port>       Listen port, keeps configured host (1-65535)\n")
		fmt.Fprintf(out, "  -s, -strategy <type>   Strategy type, overrides config (none, frag, split, snifrag, chain)\n")
		fmt.Fprintf(out, "  -getdefault            Print default configuration as JSON and exit\n")
		fmt.Fprintf(out, "  -h, -help              Show this help message and exit\n\n")
		fmt.Fprintf(out, "Examples:\n")
		fmt.Fprintf(out, "  mindpi\n")
		fmt.Fprintf(out, "  mindpi -s snifrag\n")
		fmt.Fprintf(out, "  mindpi -p 9050\n")
		fmt.Fprintf(out, "  mindpi -l 0.0.0.0:9050\n")
		fmt.Fprintf(out, "  mindpi -c config.json -s split -p 9050\n")
		fmt.Fprintf(out, "  mindpi -getdefault > config.json\n")
	}

	flag.Parse()

	if *getDefault {
		data, err := json.MarshalIndent(config.DefaultConfig(), "", "  ")
		if err != nil {
			log.Fatalf("marshal default config: %v", err)
		}
		fmt.Println(string(data))
		return
	}

	var listenSet, portSet, strategySet bool
	flag.Visit(func(f *flag.Flag) {
		switch f.Name {
		case "l", "listen":
			listenSet = true
		case "p", "port":
			portSet = true
		case "s", "strategy":
			strategySet = true
		}
	})
	if listenSet && portSet {
		log.Fatal("cannot use -l/-listen and -p/-port together")
	}

	printAscii(os.Stdout)

	if configPath == "" {
		log.Println("no config file specified, using default config")
	}

	cfg, err := config.LoadConfig(configPath)
	if err != nil {
		log.Fatalf("config: %v", err)
	}

	if listenSet {
		if listenAddr == "" {
			log.Fatal("listen address cannot be empty")
		}
		cfg.Listen = listenAddr
	}
	if portSet {
		if port < 1 || port > 65535 {
			log.Fatalf("invalid port %d (must be 1-65535)", port)
		}
		host, _, err := net.SplitHostPort(cfg.Listen)
		if err != nil {
			log.Fatalf("invalid listen address %q: %v", cfg.Listen, err)
		}
		cfg.Listen = net.JoinHostPort(host, strconv.Itoa(port))
	}
	if strategySet {
		if strategyType == "" {
			log.Fatal("strategy cannot be empty")
		}
		cfg.Strategy.Type = strategyType
	}

	strat, err := strategy.Build(cfg.Strategy)
	if err != nil {
		log.Fatalf("strategy: %v", err)
	}
	resolver, err := dns.BuildResolver(cfg.DNS)
	if err != nil {
		log.Fatalf("dns: %v", err)
	}
	d := dialer.NewDialer(resolver, strat)

	ln, err := net.Listen("tcp", cfg.Listen)
	if err != nil {
		log.Fatalf("listen: %v", err)
	}
	log.Printf("mindpi listening on %s | strategy=%s | dns=%s",
		cfg.Listen, cfg.Strategy.Type, cfg.DNS.Mode)

	if err := proxy.NewProxy(ln, d).Serve(); err != nil {
		log.Fatal(err)
	}
}
