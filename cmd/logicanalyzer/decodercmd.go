package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/decoder/js"
	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/decoder/native"
	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/output"
)

func cmdDecoder(args []string) {
	if len(args) < 1 {
		fmt.Fprintln(os.Stderr, "usage: logicanalyzer decoder <list|info> [flags]")
		os.Exit(1)
	}

	subcmd := args[0]
	subargs := args[1:]

	switch subcmd {
	case "list":
		cmdDecoderList(subargs)
	case "info":
		cmdDecoderInfo(subargs)
	case "load":
		cmdDecoderLoad(subargs)
	default:
		fmt.Fprintf(os.Stderr, "unknown decoder subcommand: %s\n", subcmd)
		os.Exit(1)
	}
}

func cmdDecoderLoad(args []string) {
	fs := flag.NewFlagSet("decoder load", flag.ExitOnError)
	fs.Parse(args)

	if fs.NArg() < 1 {
		fmt.Fprintln(os.Stderr, "usage: logicanalyzer decoder load <file.js>")
		os.Exit(1)
	}
	path := fs.Arg(0)

	data, err := os.ReadFile(path)
	if err != nil {
		fatal("reading decoder file: %v", err)
	}

	dec, err := js.LoadDecoder("user_decoder", string(data))
	if err != nil {
		fatal("loading decoder: %v", err)
	}

	info := dec.Describe()
	fmt.Printf("Decoder loaded: %s (%s)\n", info.Name, info.ID)
	fmt.Printf("Tier:        %s\n", info.Tier)
	fmt.Printf("Description: %s\n", info.Description)
	if len(info.RequiredChannels) > 0 {
		fmt.Println("\nRequired channels:")
		for _, ch := range info.RequiredChannels {
			fmt.Printf("  %s — %s\n", ch.Name, ch.Description)
		}
	}
}

func cmdDecoderList(args []string) {
	fs := flag.NewFlagSet("decoder list", flag.ExitOnError)
	format := fs.String("format", "table", "Output format: json, table")
	fs.Parse(args)

	reg := native.NewRegistry()
	decoders := reg.All()

	summaries := make([]output.DecoderSummary, 0, len(decoders))
	for _, d := range decoders {
		info := d.Describe()
		summaries = append(summaries, output.DecoderSummary{
			ID:          info.ID,
			Name:        info.Name,
			Tier:        string(info.Tier),
			Description: info.Description,
		})
	}

	switch *format {
	case "json":
		output.FormatJSON(os.Stdout, summaries)
	default:
		output.FormatDecoderList(os.Stdout, summaries)
	}
}

func cmdDecoderInfo(args []string) {
	if len(args) < 1 {
		fmt.Fprintln(os.Stderr, "usage: logicanalyzer decoder info <decoder-id>")
		os.Exit(1)
	}
	id := args[0]

	reg := native.NewRegistry()
	dec, ok := reg.Get(id)
	if !ok {
		fatal("decoder %q not found", id)
	}

	info := dec.Describe()
	fmt.Printf("Decoder: %s (%s)\n", info.Name, info.ID)
	fmt.Printf("Tier:    %s\n", info.Tier)
	fmt.Printf("Description: %s\n", info.Description)

	if len(info.RequiredChannels) > 0 {
		fmt.Println("\nRequired channels:")
		for _, ch := range info.RequiredChannels {
			fmt.Printf("  %s — %s\n", ch.Name, ch.Description)
		}
	}
	if len(info.OptionalChannels) > 0 {
		fmt.Println("\nOptional channels:")
		for _, ch := range info.OptionalChannels {
			fmt.Printf("  %s — %s\n", ch.Name, ch.Description)
		}
	}
	if len(info.Options) > 0 {
		fmt.Println("\nOptions:")
		for _, opt := range info.Options {
			fmt.Printf("  %s (%s) — %s [default: %v]\n", opt.ID, opt.Type, opt.Description, opt.Default)
			if len(opt.EnumValues) > 0 {
				fmt.Printf("    values: %v\n", opt.EnumValues)
			}
		}
	}
}
