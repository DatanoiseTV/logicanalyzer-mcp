package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/output"
	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/session"
)

func cmdSession(args []string) {
	if len(args) < 1 {
		fmt.Fprintln(os.Stderr, "usage: logicanalyzer session <list|show|tag> [flags]")
		os.Exit(1)
	}

	homeDir, _ := os.UserHomeDir()
	baseDir := filepath.Join(homeDir, ".logicanalyzer")
	mgr := session.NewManager(baseDir)

	subcmd := args[0]
	subargs := args[1:]

	switch subcmd {
	case "list":
		cmdSessionList(mgr, subargs)
	case "show":
		cmdSessionShow(mgr, subargs)
	case "tag":
		cmdSessionTag(mgr, subargs)
	default:
		fmt.Fprintf(os.Stderr, "unknown session subcommand: %s\n", subcmd)
		os.Exit(1)
	}
}

func cmdSessionList(mgr *session.Manager, args []string) {
	fs := flag.NewFlagSet("session list", flag.ExitOnError)
	limit := fs.Int("limit", 20, "Max sessions")
	tag := fs.String("tag", "", "Filter by tag")
	format := fs.String("format", "table", "Output format: json, table")
	fs.Parse(args)

	sessions, err := mgr.ListSessions(*limit, *tag)
	if err != nil {
		fatal("list sessions: %v", err)
	}

	if len(sessions) == 0 {
		fmt.Println("No sessions found.")
		return
	}

	switch *format {
	case "json":
		output.FormatJSON(os.Stdout, sessions)
	default:
		fmt.Printf("Sessions (%d):\n", len(sessions))
		for _, s := range sessions {
			tags := ""
			if len(s.Tags) > 0 {
				tags = " [" + strings.Join(s.Tags, ", ") + "]"
			}
			captures := fmt.Sprintf("%d captures", len(s.Captures))
			fmt.Printf("  %s  %s  %s%s\n", s.ID, s.CreatedAt, captures, tags)
		}
	}
}

func cmdSessionShow(mgr *session.Manager, args []string) {
	if len(args) < 1 {
		fmt.Fprintln(os.Stderr, "usage: logicanalyzer session show <session-id>")
		os.Exit(1)
	}
	id := args[0]

	sess, err := mgr.GetSession(id)
	if err != nil {
		fatal("get session: %v", err)
	}

	fmt.Printf("Session: %s\n", sess.ID)
	fmt.Printf("Created: %s\n", sess.CreatedAt)
	if len(sess.Tags) > 0 {
		fmt.Printf("Tags:    %s\n", strings.Join(sess.Tags, ", "))
	}
	if sess.Notes != "" {
		fmt.Printf("Notes:   %s\n", sess.Notes)
	}
	fmt.Printf("Captures: %d\n", len(sess.Captures))
	for i, capID := range sess.Captures {
		fmt.Printf("  %d. %s\n", i+1, capID)
	}
}

func cmdSessionTag(mgr *session.Manager, args []string) {
	if len(args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: logicanalyzer session tag <session-id> <tag1,tag2,...>")
		os.Exit(1)
	}
	id := args[0]
	tags := strings.Split(args[1], ",")

	if err := mgr.Annotate(id, "", tags); err != nil {
		fatal("annotate: %v", err)
	}
	fmt.Printf("Tagged session %s with: %s\n", id, strings.Join(tags, ", "))
}
