package main

import (
	"bufio"
	"context"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"regexp"
	"strings"
	"time"

	accesslogparser "github.com/nekrassov01/access-log-parser"
)

type Config struct {
	InputFile      string
	GapThreshold   time.Duration
	LogFormat      string
	TimeFormat     string
	TimeField      string
	ShowProgress   bool
	ColorOutput    bool
	FollowMode     bool
}

type Gap struct {
	Start    time.Time
	End      time.Time
	Duration time.Duration
	Previous int64
	Next     int64
}

func main() {
	config := parseFlags()

	if err := validateConfig(config); err != nil {
		log.Fatalf("Configuration error: %v", err)
	}

	var input io.Reader
	var err error

	if config.InputFile == "-" {
		input = os.Stdin
	} else {
		file, err := os.Open(config.InputFile)
		if err != nil {
			log.Fatalf("Failed to open input file: %v", err)
		}
		defer file.Close()
		input = file
	}

	if config.FollowMode && config.InputFile != "-" {
		go followFile(config.InputFile, input)
	}

	parser, timePattern := setupParser(config)
	if parser == nil {
		log.Fatalf("Failed to create parser for format: %s", config.LogFormat)
	}
	gaps, err := analyzeLogs(input, parser, timePattern, config)
	if err != nil {
		log.Fatalf("Failed to analyze logs: %v", err)
	}

	outputResults(gaps, config)
}

func parseFlags() *Config {
	config := &Config{}

	flag.StringVar(&config.InputFile, "file", "-", "Input file path (use - for stdin)")
	flag.DurationVar(&config.GapThreshold, "threshold", 5*time.Minute, "Gap threshold duration (e.g., 5m, 30s, 1h)")
	flag.StringVar(&config.LogFormat, "format", "common", "Log format (common, combined, or custom pattern)")
	flag.StringVar(&config.TimeFormat, "time-format", "02/Jan/2006:15:04:05 -0700", "Time format for parsing timestamps")
	flag.StringVar(&config.TimeField, "time-field", "time_local", "Time field name in log format")
	flag.BoolVar(&config.ShowProgress, "progress", false, "Show progress while processing")
	flag.BoolVar(&config.ColorOutput, "color", true, "Enable colored output")
	flag.BoolVar(&config.FollowMode, "follow", false, "Follow file for new entries (tail -f mode)")

	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, "Usage: %s [options]\n\n", os.Args[0])
		fmt.Fprintf(os.Stderr, "LogGap - Detect gaps in Apache access logs\n\n")
		fmt.Fprintf(os.Stderr, "Options:\n")
		flag.PrintDefaults()
		fmt.Fprintf(os.Stderr, "\nExamples:\n")
		fmt.Fprintf(os.Stderr, "  %s -file /var/log/apache2/access.log -threshold 10m\n", os.Args[0])
		fmt.Fprintf(os.Stderr, "  %s -file access.log -threshold 30s -color=false\n", os.Args[0])
		fmt.Fprintf(os.Stderr, "  cat access.log | %s -threshold 5m\n", os.Args[0])
	}

	flag.Parse()

	return config
}

func validateConfig(config *Config) error {
	if config.GapThreshold <= 0 {
		return fmt.Errorf("gap threshold must be positive")
	}

	if config.InputFile != "-" {
		if _, err := os.Stat(config.InputFile); os.IsNotExist(err) {
			return fmt.Errorf("input file does not exist: %s", config.InputFile)
		}
	}

	return nil
}

func setupParser(config *Config) (accesslogparser.Parser, *regexp.Regexp) {
	ctx := context.Background()
	var parser accesslogparser.Parser
	var timePattern *regexp.Regexp

	opt := accesslogparser.Option{
		Labels: []string{"remote_addr", "remote_user", "time_local", "request", "status", "body_bytes_sent", "http_referer", "http_user_agent"},
	}

	switch strings.ToLower(config.LogFormat) {
	case "common", "clf":
		parser = accesslogparser.NewApacheCLFRegexParser(ctx, io.Discard, opt)
		timePattern = regexp.MustCompile(`\[([^\]]+)\]`)
	case "combined":
		parser = accesslogparser.NewApacheCLFRegexParser(ctx, io.Discard, opt)
		timePattern = regexp.MustCompile(`\[([^\]]+)\]`)
	default:
		return nil, nil
	}

	return parser, timePattern
}

func followFile(filename string, input io.Reader) {
	for {
		time.Sleep(1 * time.Second)
	}
}

func analyzeLogs(input io.Reader, parser accesslogparser.Parser, timePattern *regexp.Regexp, config *Config) ([]Gap, error) {
	scanner := bufio.NewScanner(input)
	var gaps []Gap
	var lastTime time.Time
	var lastLineNum int64
	lineNum := int64(0)

	if config.ShowProgress {
		fmt.Fprintf(os.Stderr, "Processing log entries...\n")
	}

	for scanner.Scan() {
		lineNum++
		line := scanner.Text()

		if line == "" {
			continue
		}

		currentTime, err := extractTimestampFromLine(line, timePattern, config.TimeFormat)
		if err != nil {
			if config.ShowProgress {
				fmt.Fprintf(os.Stderr, "Warning: Failed to extract timestamp from line %d: %v\n", lineNum, err)
			}
			continue
		}

		if !lastTime.IsZero() {
			gapDuration := currentTime.Sub(lastTime)
			if gapDuration > config.GapThreshold {
				gap := Gap{
					Start:    lastTime,
					End:      currentTime,
					Duration: gapDuration,
					Previous: lastLineNum,
					Next:     lineNum,
				}
				gaps = append(gaps, gap)
			}
		}

		lastTime = currentTime
		lastLineNum = lineNum

		if config.ShowProgress && lineNum%10000 == 0 {
			fmt.Fprintf(os.Stderr, "Processed %d lines...\n", lineNum)
		}
	}

	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("error reading input: %v", err)
	}

	return gaps, nil
}

func extractTimestampFromLine(line string, timePattern *regexp.Regexp, timeFormat string) (time.Time, error) {
	matches := timePattern.FindStringSubmatch(line)
	if len(matches) < 2 {
		return time.Time{}, fmt.Errorf("no timestamp found in line")
	}

	timestampStr := matches[1]
	return time.Parse(timeFormat, timestampStr)
}

func outputResults(gaps []Gap, config *Config) {
	if len(gaps) == 0 {
		fmt.Println("No gaps found exceeding the threshold.")
		return
	}

	if config.ColorOutput {
		fmt.Printf("\nFound %d gaps exceeding %v threshold:\n\n", len(gaps), config.GapThreshold)
		fmt.Printf("%s%-8s %-20s %-20s %-12s %-12s %-12s%s\n",
			colorRed, "Gap #", "Start Time", "End Time", "Duration", "Previous", "Next", colorReset)
		fmt.Printf("%s%-8s %-20s %-20s %-12s %-12s %-12s%s\n",
			colorRed, strings.Repeat("-", 8), strings.Repeat("-", 20), strings.Repeat("-", 20),
			strings.Repeat("-", 12), strings.Repeat("-", 12), strings.Repeat("-", 12), colorReset)
	} else {
		fmt.Printf("\nFound %d gaps exceeding %v threshold:\n\n", len(gaps), config.GapThreshold)
		fmt.Printf("%-8s %-20s %-20s %-12s %-12s %-12s\n",
			"Gap #", "Start Time", "End Time", "Duration", "Previous", "Next")
		fmt.Printf("%-8s %-20s %-20s %-12s %-12s %-12s\n",
			strings.Repeat("-", 8), strings.Repeat("-", 20), strings.Repeat("-", 20),
			strings.Repeat("-", 12), strings.Repeat("-", 12), strings.Repeat("-", 12))
	}

	for i, gap := range gaps {
		startStr := gap.Start.Format("2006-01-02 15:04:05")
		endStr := gap.End.Format("2006-01-02 15:04:05")
		durationStr := formatDuration(gap.Duration)

		if config.ColorOutput {
			fmt.Printf("%s%-8d %-20s %-20s %-12s %-12d %-12d%s\n",
				colorYellow, i+1, startStr, endStr, durationStr, gap.Previous, gap.Next, colorReset)
		} else {
			fmt.Printf("%-8d %-20s %-20s %-12s %-12d %-12d\n",
				i+1, startStr, endStr, durationStr, gap.Previous, gap.Next)
		}
	}

	totalGapDuration := time.Duration(0)
	for _, gap := range gaps {
		totalGapDuration += gap.Duration
	}

	fmt.Printf("\nSummary:\n")
	fmt.Printf("  Total gaps: %d\n", len(gaps))
	fmt.Printf("  Total gap duration: %s\n", formatDuration(totalGapDuration))
	fmt.Printf("  Average gap duration: %s\n", formatDuration(totalGapDuration/time.Duration(len(gaps))))
}

func formatDuration(d time.Duration) string {
	if d < time.Minute {
		return fmt.Sprintf("%.1fs", d.Seconds())
	} else if d < time.Hour {
		return fmt.Sprintf("%.1fm", d.Minutes())
	} else if d < 24*time.Hour {
		return fmt.Sprintf("%.1fh", d.Hours())
	} else {
		return fmt.Sprintf("%.1fd", d.Hours()/24)
	}
}

const (
	colorReset  = "\033[0m"
	colorRed    = "\033[31m"
	colorYellow = "\033[33m"
)