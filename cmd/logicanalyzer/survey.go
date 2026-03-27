package main

import (
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/analyzer"
	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/hal/mock"
	"github.com/DatanoiseTV/logicanalyzer-mcp/pkg/output"
)

func cmdSurvey(args []string) {
	fs := flag.NewFlagSet("survey", flag.ExitOnError)
	duration := fs.String("duration", "100ms", "Survey duration")
	format := fs.String("format", "table", "Output format: json, table")
	fs.Parse(args)

	d := parseDuration(*duration)

	// Without hardware, use mock device for demo
	fmt.Fprintln(os.Stderr, "Note: using mock device (hardware support in Phase 4)")

	a, err := analyzer.OpenMock(analyzer.MockConfig{
		NumChannels: 4,
		Signals: []mock.SignalConfig{
			{Channel: 0, Generator: mock.ClockSignal(1_000_000)},
		},
	})
	if err != nil {
		fatal("open mock: %v", err)
	}
	defer a.Close()

	report, err := a.Survey(d)
	if err != nil {
		fatal("survey: %v", err)
	}

	_ = time.Second // keep import

	switch *format {
	case "json":
		output.FormatJSON(os.Stdout, report)
	default:
		output.FormatChannelSurvey(os.Stdout, report)
	}
}
