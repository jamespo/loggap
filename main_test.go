package main

import (
	"bytes"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"
)

// Test formatDuration function
func TestFormatDuration(t *testing.T) {
	tests := []struct {
		name     string
		duration time.Duration
		expected string
	}{
		{
			name:     "duration less than minute",
			duration: 30 * time.Second,
			expected: "30.0s",
		},
		{
			name:     "duration in minutes",
			duration: 5 * time.Minute,
			expected: "5.0m",
		},
		{
			name:     "duration in hours",
			duration: 2 * time.Hour,
			expected: "2.0h",
		},
		{
			name:     "duration in days",
			duration: 24 * time.Hour,
			expected: "1.0d",
		},
		{
			name:     "complex duration",
			duration: 2*time.Hour + 5*time.Minute + 30*time.Second,
			expected: "2.1h",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := formatDuration(tt.duration)
			if result != tt.expected {
				t.Errorf("formatDuration(%v) = %v, want %v", tt.duration, result, tt.expected)
			}
		})
	}
}

// Test extractTimestampFromLine function
func TestExtractTimestampFromLine(t *testing.T) {
	timePattern := regexp.MustCompile(`\[([^\]]+)\]`)
	timeFormat := "02/Jan/2006:15:04:05 -0700"

	tests := []struct {
		name      string
		line      string
		hasError  bool
		checkTime bool
	}{
		{
			name:      "valid CLF line",
			line:      `127.0.0.1 - - [25/Dec/2023:10:00:00 +0000] "GET / HTTP/1.1" 200 1234`,
			hasError:  false,
			checkTime: true,
		},
		{
			name:      "valid Combined Log Format line",
			line:      `127.0.0.1 - - [25/Dec/2023:10:00:00 +0000] "GET / HTTP/1.1" 200 1234 "http://example.com" "Mozilla/5.0"`,
			hasError:  false,
			checkTime: true,
		},
		{
			name:      "invalid line - no brackets",
			line:      `127.0.0.1 - - GET / HTTP/1.1 200 1234`,
			hasError:  true,
			checkTime: false,
		},
		{
			name:      "empty line",
			line:      "",
			hasError:  true,
			checkTime: false,
		},
		{
			name:      "line with unclosed bracket",
			line:      `127.0.0.1 - - [25/Dec/2023:10:00:00 +0000 "GET / HTTP/1.1" 200 1234`,
			hasError:  true,
			checkTime: false,
		},
		{
			name:      "line with malformed timestamp",
			line:      `127.0.0.1 - - [invalid-timestamp] "GET / HTTP/1.1" 200 1234`,
			hasError:  true, // The timestamp parsing should fail
			checkTime: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := extractTimestampFromLine(tt.line, timePattern, timeFormat)

			if tt.hasError && err == nil {
				t.Errorf("Expected error but got none")
				return
			}

			if !tt.hasError && err != nil {
				t.Errorf("Unexpected error: %v", err)
				return
			}

			if tt.checkTime && result.IsZero() {
				t.Errorf("Expected valid timestamp but got zero time")
			}
		})
	}
}

// Test analyzeLogs function with sample data
func TestAnalyzeLogs(t *testing.T) {
	tests := []struct {
		name           string
		input          string
		threshold      time.Duration
		expectedGaps   int
		hasError       bool
	}{
		{
			name: "no gaps within threshold",
			input: `127.0.0.1 - - [25/Dec/2023:10:00:00 +0000] "GET / HTTP/1.1" 200 1234
127.0.0.1 - - [25/Dec/2023:10:01:00 +0000] "GET /page1 HTTP/1.1" 200 5678`,
			threshold:    5 * time.Minute,
			expectedGaps: 0,
			hasError:     false,
		},
		{
			name: "single gap exceeding threshold",
			input: `127.0.0.1 - - [25/Dec/2023:10:00:00 +0000] "GET / HTTP/1.1" 200 1234
127.0.0.1 - - [25/Dec/2023:10:06:00 +0000] "GET /page1 HTTP/1.1" 200 5678`,
			threshold:    5 * time.Minute,
			expectedGaps: 1,
			hasError:     false,
		},
		{
			name: "multiple gaps",
			input: `127.0.0.1 - - [25/Dec/2023:10:00:00 +0000] "GET / HTTP/1.1" 200 1234
127.0.0.1 - - [25/Dec/2023:10:06:00 +0000] "GET /page1 HTTP/1.1" 200 5678
127.0.0.1 - - [25/Dec/2023:10:07:00 +0000] "GET /page2 HTTP/1.1" 200 9012
127.0.0.1 - - [25/Dec/2023:10:13:00 +0000] "GET /page3 HTTP/1.1" 200 3456`,
			threshold:    5 * time.Minute,
			expectedGaps: 2,
			hasError:     false,
		},
		{
			name: "empty input",
			input: "",
			threshold:    5 * time.Minute,
			expectedGaps: 0,
			hasError:     false,
		},
		{
			name: "single log line",
			input: `127.0.0.1 - - [25/Dec/2023:10:00:00 +0000] "GET / HTTP/1.1" 200 1234`,
			threshold:    5 * time.Minute,
			expectedGaps: 0,
			hasError:     false,
		},
		{
			name: "invalid log lines mixed with valid ones",
			input: `invalid line
127.0.0.1 - - [25/Dec/2023:10:00:00 +0000] "GET / HTTP/1.1" 200 1234
another invalid line
127.0.0.1 - - [25/Dec/2023:10:06:00 +0000] "GET /page1 HTTP/1.1" 200 5678`,
			threshold:    5 * time.Minute,
			expectedGaps: 1,
			hasError:     false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			reader := strings.NewReader(tt.input)
			config := Config{
				GapThreshold: tt.threshold,
				LogFormat:    "common",
				TimeFormat:   "02/Jan/2006:15:04:05 -0700",
			}

			parser, timePattern := setupParser(&config)
			if parser == nil {
				t.Fatalf("Failed to create parser")
			}

			gaps, err := analyzeLogs(reader, parser, timePattern, &config)

			if tt.hasError && err == nil {
				t.Errorf("Expected error but got none")
				return
			}

			if !tt.hasError && err != nil {
				t.Errorf("Unexpected error: %v", err)
				return
			}

			if len(gaps) != tt.expectedGaps {
				t.Errorf("analyzeLogs() found %d gaps, want %d", len(gaps), tt.expectedGaps)
			}
		})
	}
}

// Test outputResults function
func TestOutputResults(t *testing.T) {
	tests := []struct {
		name     string
		gaps     []Gap
		contains []string
	}{
		{
			name: "gaps found",
			gaps: []Gap{
				{
					Start: time.Date(2023, 12, 25, 10, 0, 0, 0, time.UTC),
					End:   time.Date(2023, 12, 25, 10, 6, 0, 0, time.UTC),
					Duration: 6 * time.Minute,
					Previous: 1,
					Next:     2,
				},
			},
			contains: []string{
				"10:00:00",
				"10:06:00",
				"6.0m",
			},
		},
		{
			name:     "no gaps found",
			gaps:     []Gap{},
			contains: []string{
				"No gaps found",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Capture stdout since outputResults writes to stdout
			oldStdout := os.Stdout
			r, w, _ := os.Pipe()
			os.Stdout = w

			config := Config{
				ColorOutput: false, // Disable colors for consistent testing
			}

			outputResults(tt.gaps, &config)

			// Restore stdout and capture output
			w.Close()
			os.Stdout = oldStdout

			var buf bytes.Buffer
			buf.ReadFrom(r)
			output := buf.String()

			for _, expected := range tt.contains {
				if !strings.Contains(output, expected) {
					t.Errorf("outputResults() output does not contain %q. Output:\n%s", expected, output)
				}
			}
		})
	}
}

// Test setupParser function
func TestSetupParser(t *testing.T) {
	tests := []struct {
		name         string
		logFormat    string
		shouldWork   bool
		expectError  bool
	}{
		{
			name:        "common format",
			logFormat:   "common",
			shouldWork:  true,
			expectError: false,
		},
		{
			name:        "clf format",
			logFormat:   "clf",
			shouldWork:  true,
			expectError: false,
		},
		{
			name:        "combined format",
			logFormat:   "combined",
			shouldWork:  true,
			expectError: false,
		},
		{
			name:        "invalid format",
			logFormat:   "invalid",
			shouldWork:  false,
			expectError: false, // setupParser returns nil,nil instead of error
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			config := Config{
				LogFormat: tt.logFormat,
			}

			parser, timePattern := setupParser(&config)

			if tt.shouldWork {
				if parser == nil {
					t.Errorf("Expected parser to be created for format %s", tt.logFormat)
				}
				if timePattern == nil {
					t.Errorf("Expected timePattern to be created for format %s", tt.logFormat)
				}
			} else {
				if parser != nil || timePattern != nil {
					t.Errorf("Expected parser and timePattern to be nil for invalid format %s", tt.logFormat)
				}
			}
		})
	}
}

// Integration test with the sample.log file
func TestWithSampleLogFile(t *testing.T) {
	// Check if sample.log exists
	if _, err := os.Stat("sample.log"); os.IsNotExist(err) {
		t.Skip("sample.log file not found, skipping integration test")
		return
	}

	file, err := os.Open("sample.log")
	if err != nil {
		t.Fatalf("Failed to open sample.log: %v", err)
	}
	defer file.Close()

	config := Config{
		GapThreshold: 5 * time.Minute,
		LogFormat:    "combined",
		TimeFormat:   "02/Jan/2006:15:04:05 -0700",
		ColorOutput:  false,
	}

	parser, timePattern := setupParser(&config)
	if parser == nil {
		t.Fatalf("Failed to create parser")
	}

	gaps, err := analyzeLogs(file, parser, timePattern, &config)
	if err != nil {
		t.Fatalf("analyzeLogs() error = %v", err)
	}

	// The sample.log should have gaps (as designed in the project)
	if len(gaps) == 0 {
		t.Errorf("Expected to find gaps in sample.log, but found none")
	}

	// Verify gaps have reasonable properties
	for i, gap := range gaps {
		if gap.Start.IsZero() {
			t.Errorf("Gap %d has zero start time", i)
		}
		if gap.End.IsZero() {
			t.Errorf("Gap %d has zero end time", i)
		}
		if gap.Duration <= 0 {
			t.Errorf("Gap %d has non-positive duration: %v", i, gap.Duration)
		}
		if gap.Previous < 1 || gap.Next < 1 {
			t.Errorf("Gap %d has invalid line numbers: previous=%d, next=%d", i, gap.Previous, gap.Next)
		}
	}
}

// Benchmark test for log processing
func BenchmarkAnalyzeLogs(b *testing.B) {
	// Use a reasonably sized test log to avoid scanner buffer limits
	testInput := `IP - - [25/Dec/2023:10:00:00 +0000] "GET /p1 HTTP/1.1" 200 100
IP - - [25/Dec/2023:10:01:00 +0000] "GET /p2 HTTP/1.1" 200 100
IP - - [25/Dec/2023:10:06:00 +0000] "GET /p3 HTTP/1.1" 200 100
IP - - [25/Dec/2023:10:07:00 +0000] "GET /p4 HTTP/1.1" 200 100
IP - - [25/Dec/2023:10:13:00 +0000] "GET /p5 HTTP/1.1" 200 100
IP - - [25/Dec/2023:10:14:00 +0000] "GET /p6 HTTP/1.1" 200 100`

	config := Config{
		GapThreshold: 5 * time.Minute,
		LogFormat:    "common",
		TimeFormat:   "02/Jan/2006:15:04:05 -0700",
	}

	parser, timePattern := setupParser(&config)
	if parser == nil {
		b.Fatalf("Failed to create parser")
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		reader := strings.NewReader(testInput)
		_, err := analyzeLogs(reader, parser, timePattern, &config)
		if err != nil {
			b.Fatalf("analyzeLogs() error = %v", err)
		}
	}
}