package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/yongdilou/TraceRoot-AI/backend/internal/goldencase"
)

const maxReportBytes = 4 << 20

func main() {
	os.Exit(run())
}

func run() int {
	reportPath := flag.String("report", "", "path to a redacted investigation evaluation JSON report")
	flag.Parse()
	if *reportPath == "" {
		fmt.Fprintln(os.Stderr, "usage: golden-case-eval -report <redacted-report.json>")
		return 2
	}

	raw, err := readBounded(*reportPath)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	var report goldencase.Report
	if err := decoder.Decode(&report); err != nil {
		fmt.Fprintln(os.Stderr, "decode report:", err)
		return 2
	}
	if err := decoder.Decode(new(any)); !errors.Is(err, io.EOF) {
		fmt.Fprintln(os.Stderr, "report must contain exactly one JSON object")
		return 2
	}

	catalog, err := goldencase.LoadCatalog()
	if err != nil {
		fmt.Fprintln(os.Stderr, "load case catalog:", err)
		return 2
	}
	result, err := catalog.Evaluate(report)
	if err != nil {
		fmt.Fprintln(os.Stderr, "evaluate report:", err)
		return 2
	}
	encoder := json.NewEncoder(os.Stdout)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(result); err != nil {
		fmt.Fprintln(os.Stderr, "encode evaluation:", err)
		return 2
	}

	switch result.Status {
	case goldencase.StatusReadyForHumanReview:
		return 0
	case goldencase.StatusInconclusive:
		return 3
	case goldencase.StatusRejected:
		return 1
	default:
		return 2
	}
}

func readBounded(path string) ([]byte, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open report: %w", err)
	}
	defer file.Close()

	raw, err := io.ReadAll(io.LimitReader(file, maxReportBytes+1))
	if err != nil {
		return nil, fmt.Errorf("read report: %w", err)
	}
	if len(raw) > maxReportBytes {
		return nil, fmt.Errorf("report exceeds the %d-byte limit", maxReportBytes)
	}
	return raw, nil
}
