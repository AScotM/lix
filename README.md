# LIX 2.0.0

LIX is a Linux terminal monitor written in Go. It reads procfs and sysfs
and writes a text report, a JSON snapshot or a stream of JSON Lines records.
It requires no daemon, external commands or third-party Go packages.

## Build and test

Use Go 1.27 or newer on Linux. Run these commands in the extracted directory.

```bash
go build -o lix main.go
./lix -version
go test ./...
go vet ./...
```

The tests use temporary Linux data fixtures. For the optional race check,
run `go test -race ./...` on a supported system with cgo and a C compiler.

## First run

```bash
./lix -sections cpu,memory,process -count 2 -interval 1s -top 5
```

The first sample gives current memory use, process sizes and raw counters.
The second gives CPU utilization and rates. A missing baseline appears as
`n/a` in text and `null` in JSON. A measured zero is a valid result.

The interval is a pause between scans. Calculations use elapsed time
between scan starts. Each sample is written immediately. LIX keeps one
previous baseline in memory. Ctrl+C or SIGTERM stops continuous sampling.

## Examples

Monitor disks and network traffic until interrupted.

```bash
./lix -sections disk,network -interval 2s -count 0
```

Inspect the current shell while retaining the system process summary.

```bash
./lix -sections process -pid "$$" -top 0 -count 2
```

Inspect the cgroup of LIX and the available pressure metrics.

```bash
./lix -sections cgroup,pressure -detail
```

Save one snapshot or a series of independent JSON objects.

```bash
./lix -format json -output snapshot.json
./lix -format jsonl -count 10 -interval 2s -output samples.jsonl
```

Use a default threshold with selected overrides.

```bash
./lix -threshold 85 -cpu-threshold 90 -memory-threshold 80 -psi-threshold 15 -count 3
```

## Options

| Flag | Default | Meaning |
| --- | --- | --- |
| -sections | all | Comma-separated section names |
| -count | 1 | Number of samples, 0 for continuous operation |
| -interval | 1s | Positive Go duration such as 500ms or 2s |
| -format | text | text, json for one sample, or jsonl |
| -output | - | Standard output or a file to replace |
| -top | 10 | Number of ranked processes, 0 hides the list |
| -pid | 0 | Add one selected process, requires process or all |
| -detail | false | Expand selected sections and collect process details |
| -threshold | 80 | Default warning percentage, inclusive from 0 to 100 |
| -cpu-threshold | inherited | Aggregate CPU utilization |
| -memory-threshold | inherited | Used RAM percentage |
| -swap-threshold | inherited | Used swap percentage when configured |
| -psi-threshold | inherited | PSI some avg10 for CPU, memory and I/O |
| -disk-threshold | inherited | Busy time percentage for each disk |
| -proc | /proc | Procfs root |
| -sys | /sys | Sysfs root |
| -clock-ticks | 0 | Detect AT_CLKTCK automatically or set ticks per second |
| -version | false | Print the version and exit |
| -h | | Show help |

## Reading the sections

- **cpu** includes aggregate and per-core time, load, context switches and
  interrupts. Busy time includes steal and excludes idle and I/O wait.
- **memory** uses MemTotal minus MemAvailable. If necessary it estimates
  available memory from MemFree, Buffers and Cached and labels the estimate.
  Unitless fields such as huge page counts are separate from byte values.
- **pressure** reads the kernel's CPU, memory and I/O stall averages.
- **process** ranks by CPU percentage, then RSS and PID. On the first scan
  ranking uses RSS. One fully occupied logical CPU is 100 percent, so a
  multithreaded process can exceed 100 percent. A changed start time prevents
  comparison across reused PIDs. A skipped process may have exited mid-scan.
- **network** reports interface counters, byte rates and socket counts.
  Check network.unavailable before interpreting partial socket totals.
- **disk** reads diskstats. Sector deltas use 512 bytes per sector. Devices
  and their partitions can overlap, so avoid adding every row together.
- **mount** lists visible mounts. Use -detail for paths in text.
- **cgroup** reads the observer's cgroup v2 controllers under fs/cgroup
  in the selected sysfs root. It identifies v1 without collecting v1 metrics.
  Controller files vary with the kernel and delegation.
- **vmstat** reads virtual memory counters.
- **files** reports allocated, unused and maximum file handles in JSON.
  Text shows allocated and maximum handles.

## Permissions and automation

Start as an ordinary user. Process visibility, PSI and cgroup access depend
on the environment. Check errors, per-process errors and skipped counts
before interpreting partial results. A missing interface can leave a
section absent. Warnings and partial scans allow continued monitoring.
Invalid options, invalid proc roots and report write failures return nonzero.

The -pid and -detail flags can include command lines containing sensitive
arguments. Review reports before sharing. New report files use mode 0600
subject to umask. Existing files are truncated and retain their permissions.

For captured data, supply both roots and the capture system's -clock-ticks
if self/auxv is absent. Hostname, logical CPU count, page size and timestamps
come from the running system. Reading an unchanged fixture repeatedly
does not reconstruct a historical time series.

## Changes for existing users

The original flags remain available. Unknown sections and non-finite
thresholds are rejected. Detail mode respects the section list. Interval
metrics, unavailable uptime, missing swap data and unread process I/O can
now be null. JSON includes elapsed_seconds and, when detected or specified
for process collection, clock_ticks_per_second. Unitless memory fields
moved from memory.bytes to memory.counts.

## Editing the source

All runtime code lives in main.go. Start with Config and the flags in main.
Collector.Collect dispatches the selected sections. Each sample function
handles a resource and its baseline. The render function controls text output.
JSON names are defined on the report structs. Add fixture cases in main_test.go
and run gofmt and go test after edits.

## License

GNU General Public License version 3. See LICENSE.
