package main

import (
	"flag"
	"fmt"
	"net/http"
	"os"
	"path/filepath"

	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/session"
	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/web"
)

func cmdServe(args []string) {
	fs := flag.NewFlagSet("serve", flag.ExitOnError)
	port := fs.Int("port", 8080, "Port to listen on")
	dataDir := fs.String("data", "", "Data directory (default: ~/.logicanalyzer)")
	fs.Parse(args)

	dir := *dataDir
	if dir == "" {
		home, _ := os.UserHomeDir()
		dir = filepath.Join(home, ".logicanalyzer")
	}

	mgr := session.NewManager(dir)
	srv := web.NewServer(mgr)

	addr := fmt.Sprintf(":%d", *port)
	fmt.Printf("Logic Analyzer Viewer: http://localhost%s\n", addr)
	if err := http.ListenAndServe(addr, srv); err != nil {
		fatal("server: %v", err)
	}
}
