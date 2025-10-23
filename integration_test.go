package main

import (
	"bytes"
	"os"
	"strings"
	"testing"
	"time"
)

// Test file-based integration scenarios
func TestFileBasedIntegration(t *testing.T) {
	tests := []struct {
		name           string
		filename       string
		threshold      time.Duration
		logFormat      string
		expectedGaps   int
		shouldHaveGaps bool
	}{
		{
			name:           "empty log file",
			filename:       "test_data/empty.log",
			threshold:      5 * time.Minute,
			logFormat:      "clf",
			expectedGaps:   0,
			shouldHaveGaps: false,
		},
		{
			name:           "single line log",
			filename:       "test_data/single_line.log",
			threshold:      5 * time.Minute,
			logFormat:      "clf",
			expectedGaps:   0,
			shouldHaveGaps: false,
		},
		{
			name:           "no gaps in short intervals",
			filename:       "test_data/no_gaps.log",
			threshold:      5 * time.Minute,
			logFormat:      "clf",
			expectedGaps:   0,
			shouldHaveGaps: false,
		},
		{
			name:           "multiple gaps detection",
			filename:       "test_data/multiple_gaps.log",
			threshold:      5 * time.Minute,
			logFormat:      "clf",
			expectedGaps:   2,
			shouldHaveGaps: true,
		},
		{
			name:           "malformed log lines mixed with valid ones",
			filename:       "test_data/malformed.log",
			threshold:      5 * time.Minute,
			logFormat:      "clf",
			expectedGaps:   1, // Should still detect the gap between valid lines
			shouldHaveGaps: true,
		},
		{
			name:           "combined log format with gaps",
			filename:       "test_data/combined_format.log",
			threshold:      5 * time.Minute,
			logFormat:      "combined",
			expectedGaps:   2,
			shouldHaveGaps: true,
		},
		{
			name:           "original sample log file",
			filename:       "sample.log",
			threshold:      5 * time.Minute,
			logFormat:      "combined",
			expectedGaps:   0, // We expect some gaps, but will verify they exist
			shouldHaveGaps: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Skip test if file doesn't exist
			if _, err := os.Stat(tt.filename); os.IsNotExist(err) {
				t.Skipf("Test file %s not found, skipping", tt.filename)
				return
			}

			file, err := os.Open(tt.filename)
			if err != nil {
				t.Fatalf("Failed to open %s: %v", tt.filename, err)
			}
			defer file.Close()

			config := Config{
				GapThreshold: tt.threshold,
				LogFormat:    tt.logFormat,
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

			// Check if we found expected number of gaps (if specified)
			if tt.expectedGaps > 0 && len(gaps) != tt.expectedGaps {
				t.Errorf("Expected %d gaps, found %d", tt.expectedGaps, len(gaps))
			}

			// Check if gaps should exist at all
			if tt.shouldHaveGaps && len(gaps) == 0 {
				t.Errorf("Expected to find gaps in %s, but found none", tt.filename)
			}

			// Validate gap properties if any gaps were found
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
				if gap.Duration < tt.threshold {
					t.Errorf("Gap %d duration %v is below threshold %v", i, gap.Duration, tt.threshold)
				}
				if gap.Previous < 1 || gap.Next < 1 {
					t.Errorf("Gap %d has invalid line numbers: previous=%d, next=%d", i, gap.Previous, gap.Next)
				}
			}
		})
	}
}

// Test different threshold values
func TestDifferentThresholds(t *testing.T) {
	filename := "test_data/multiple_gaps.log"

	// Skip test if file doesn't exist
	if _, err := os.Stat(filename); os.IsNotExist(err) {
		t.Skipf("Test file %s not found, skipping", filename)
		return
	}

	tests := []struct {
		name         string
		threshold    time.Duration
		expectedGaps int
	}{
		{
			name:         "1 minute threshold - should catch all gaps",
			threshold:    1 * time.Minute,
			expectedGaps: 2,
		},
		{
			name:         "5 minute threshold - should catch gaps over 5 minutes",
			threshold:    5 * time.Minute,
			expectedGaps: 2,
		},
		{
			name:         "10 minute threshold - should catch no gaps (both are 6m)",
			threshold:    10 * time.Minute,
			expectedGaps: 0,
		},
		{
			name:         "15 minute threshold - should catch no gaps",
			threshold:    15 * time.Minute,
			expectedGaps: 0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			file, err := os.Open(filename)
			if err != nil {
				t.Fatalf("Failed to open %s: %v", filename, err)
			}
			defer file.Close()

			config := Config{
				GapThreshold: tt.threshold,
				LogFormat:    "common",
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

			if len(gaps) != tt.expectedGaps {
				t.Errorf("Expected %d gaps with threshold %v, found %d", tt.expectedGaps, tt.threshold, len(gaps))
			}

			// Verify all found gaps meet the threshold
			for i, gap := range gaps {
				if gap.Duration < tt.threshold {
					t.Errorf("Gap %d duration %v is below threshold %v", i, gap.Duration, tt.threshold)
				}
			}
		})
	}
}

// Test output formats integration
func TestOutputFormatsIntegration(t *testing.T) {
	// Use sample.log if available, otherwise create a test log
	filename := "sample.log"
	if _, err := os.Stat(filename); os.IsNotExist(err) {
		filename = "test_data/multiple_gaps.log"
	}

	file, err := os.Open(filename)
	if err != nil {
		t.Fatalf("Failed to open %s: %v", filename, err)
	}
	defer file.Close()

	config := Config{
		GapThreshold: 5 * time.Minute,
		LogFormat:    "common",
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

	// Test output with different configurations
	t.Run("output with gaps", func(t *testing.T) {
		// Capture stdout since outputResults writes to stdout
		oldStdout := os.Stdout
		r, w, _ := os.Pipe()
		os.Stdout = w

		outputResults(gaps, &config)

		// Restore stdout and capture output
		w.Close()
		os.Stdout = oldStdout

		var buf bytes.Buffer
		buf.ReadFrom(r)
		output := buf.String()

		if len(gaps) > 0 {
			// Should contain time information
			if !strings.Contains(output, "Start") && !strings.Contains(output, "End") {
				t.Errorf("Output should contain time information")
			}
		} else {
			if !strings.Contains(output, "No gaps found") {
				t.Errorf("Expected 'No gaps found' message when no gaps exist")
			}
		}
	})
}

// Test stdin input integration
func TestStdinInput(t *testing.T) {
	// Test reading from stdin (simulated)
	testLog := `127.0.0.1 - - [25/Dec/2023:10:00:00 +0000] "GET / HTTP/1.1" 200 1234
127.0.0.1 - - [25/Dec/2023:10:06:00 +0000] "GET /page1 HTTP/1.1" 200 5678`

	// Save original stdin
	oldStdin := os.Stdin
	defer func() { os.Stdin = oldStdin }()

	// Create a pipe to simulate stdin
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("Failed to create pipe: %v", err)
	}

	// Write test data to pipe
	go func() {
		defer w.Close()
		w.WriteString(testLog)
	}()

	// Redirect stdin to our pipe
	os.Stdin = r

	config := Config{
		GapThreshold: 5 * time.Minute,
		LogFormat:    "common",
		TimeFormat:   "02/Jan/2006:15:04:05 -0700",
		ColorOutput:  false,
	}

	parser, timePattern := setupParser(&config)
	if parser == nil {
		t.Fatalf("Failed to create parser")
	}

	// Read from stdin
	gaps, err := analyzeLogs(os.Stdin, parser, timePattern, &config)
	if err != nil {
		t.Fatalf("analyzeLogs() from stdin error = %v", err)
	}

	if len(gaps) != 1 {
		t.Errorf("Expected 1 gap from stdin input, found %d", len(gaps))
	}

	// Validate the gap
	if len(gaps) > 0 {
		gap := gaps[0]
		if gap.Duration < 5*time.Minute {
			t.Errorf("Gap duration %v is below expected threshold", gap.Duration)
		}
	}
}

// Test error handling integration
func TestErrorHandlingIntegration(t *testing.T) {
	tests := []struct {
		name        string
		filename    string
		expectError bool
	}{
		{
			name:        "non-existent file",
			filename:    "non_existent_file.log",
			expectError: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			file, err := os.Open(tt.filename)
			if err != nil {
				if !tt.expectError {
					t.Errorf("Unexpected error opening file: %v", err)
				}
				return
			}
			defer file.Close()

			config := Config{
				GapThreshold: 5 * time.Minute,
				LogFormat:    "common",
				TimeFormat:   "02/Jan/2006:15:04:05 -0700",
				ColorOutput:  false,
			}

			parser, timePattern := setupParser(&config)
			if parser == nil {
				t.Fatalf("Failed to create parser")
			}

			_, err = analyzeLogs(file, parser, timePattern, &config)
			if tt.expectError && err == nil {
				t.Errorf("Expected error but got none")
			}
			if !tt.expectError && err != nil {
				t.Errorf("Unexpected error: %v", err)
			}
		})
	}
}