# LogGap - Apache Log Gap Analyzer

A Go CLI tool that analyzes Apache access logs and highlights time gaps exceeding a configurable threshold.

## Features

- Parse Apache Common Log Format (CLF) and Combined Log Format
- Detect gaps in log entries based on configurable time thresholds
- Colored output for easy visualization of gaps
- Support for file input and stdin
- Progress reporting for large log files
- Detailed gap analysis with timestamps and line numbers

## Installation

### From Source

```bash
git clone <repository-url>
cd loggap
go build -o loggap .
```

### Dependencies

- Go 1.19 or later
- [access-log-parser](https://github.com/nekrassov01/access-log-parser) library

## Usage

### Basic Usage

```bash
# Analyze log file with default 5-minute threshold
./loggap -file /var/log/apache2/access.log

# Set custom threshold
./loggap -file access.log -threshold 10m

# Use stdin
cat access.log | ./loggap -threshold 5m
```

### Command Line Options

```
Usage: ./loggap [options]

LogGap - Detect gaps in Apache access logs

Options:
  -color
        Enable colored output (default true)
  -file string
        Input file path (use - for stdin) (default "-")
  -follow
        Follow file for new entries (tail -f mode)
  -format string
        Log format (common, combined, or custom pattern) (default "common")
  -progress
        Show progress while processing
  -threshold duration
        Gap threshold duration (e.g., 5m, 30s, 1h) (default 5m0s)
  -time-field string
        Time field name in log format (default "time_local")
  -time-format string
        Time format for parsing timestamps (default "02/Jan/2006:15:04:05 -0700")
```

### Examples

```bash
# Find gaps longer than 10 minutes in Apache access log
./loggap -file /var/log/apache2/access.log -threshold 10m

# Analyze with progress reporting for large files
./loggap -file large-access.log -threshold 30s -progress

# Disable colored output for scripts
./loggap -file access.log -threshold 5m -color=false

# Read from stdin
cat access.log | ./loggap -threshold 2m

# Follow mode (similar to tail -f)
./loggap -file /var/log/apache2/access.log -follow -threshold 1m
```

## Output Format

The tool displays gaps in a tabular format with the following columns:

- **Gap #**: Sequential gap number
- **Start Time**: When the gap began (timestamp of previous log entry)
- **End Time**: When the gap ended (timestamp of next log entry)
- **Duration**: Length of the gap
- **Previous**: Line number of the log entry before the gap
- **Next**: Line number of the log entry after the gap

### Sample Output

```
Found 2 gaps exceeding 1m0s threshold:

Gap #    Start Time           End Time             Duration     Previous     Next
-------- -------------------- -------------------- ------------ ------------ ------------
1        2025-10-23 10:00:03  2025-10-23 10:07:15  7.2m         3            4
2        2025-10-23 10:07:16  2025-10-23 10:15:30  8.2m         5            6

Summary:
  Total gaps: 2
  Total gap duration: 15.4m
  Average gap duration: 7.7m
```

## Supported Log Formats

### Common Log Format (CLF)
```
127.0.0.1 - - [23/Oct/2025:10:00:01 +0000] "GET /index.html HTTP/1.1" 200 1024
```

### Combined Log Format
```
127.0.0.1 - - [23/Oct/2025:10:00:01 +0000] "GET /index.html HTTP/1.1" 200 1024 "-" "Mozilla/5.0"
```

## Use Cases

- **Server Downtime Detection**: Identify periods when your web server was down
- **Log Analysis Gaps**: Find missing log entries due to log rotation issues
- **Traffic Pattern Analysis**: Understand periods of low or no activity
- **Monitoring**: Set up alerts for significant gaps in log entries
- **Debugging**: Identify timing issues in request processing

## Time Threshold Formats

The tool supports various time duration formats:

- `30s` - 30 seconds
- `5m` - 5 minutes
- `1h` - 1 hour
- `2h30m` - 2 hours and 30 minutes

## Performance

The tool is optimized for processing large log files:
- Streaming line-by-line processing
- Low memory footprint
- Optional progress reporting
- Efficient timestamp extraction using regular expressions

## Error Handling

The tool gracefully handles:
- Malformed log entries (with warnings)
- Missing or unparseable timestamps
- File I/O errors
- Invalid configuration parameters

## Contributing

1. Fork the repository
2. Create a feature branch
3. Make your changes
4. Add tests if applicable
5. Submit a pull request

## License

[Add your license information here]