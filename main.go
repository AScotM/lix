package main

import (
	"bufio"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"math"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"
)

const version = "2.0.0"

type Config struct {
	Limits    map[string]float64
	Ticks     uint64
	Proc      string
	Sys       string
	Interval  time.Duration
	Count     int
	Format    string
	Top       int
	PID       int
	Detail    bool
	Sections  string
	Threshold float64
	Output    string
}

type CPU struct {
	Name          string   `json:"name"`
	User          uint64   `json:"user"`
	Nice          uint64   `json:"nice"`
	System        uint64   `json:"system"`
	Idle          uint64   `json:"idle"`
	IOWait        uint64   `json:"iowait"`
	IRQ           uint64   `json:"irq"`
	SoftIRQ       uint64   `json:"softirq"`
	Steal         uint64   `json:"steal"`
	Guest         uint64   `json:"guest"`
	GuestNice     uint64   `json:"guest_nice"`
	Usage         *float64 `json:"usage_percent"`
	IOWaitPercent *float64 `json:"iowait_percent"`
	StealPercent  *float64 `json:"steal_percent"`
}

type CPUInfo struct {
	Cores          []CPU  `json:"cores"`
	Context        uint64 `json:"context_switches"`
	Forks          uint64 `json:"forks"`
	Running        uint64 `json:"running"`
	Blocked        uint64 `json:"blocked"`
	Boot           uint64 `json:"boot_unix"`
	Interrupts     uint64 `json:"interrupts"`
	SoftInterrupts uint64 `json:"soft_interrupts"`
}

type Load struct {
	One     float64 `json:"one"`
	Five    float64 `json:"five"`
	Fifteen float64 `json:"fifteen"`
	Running uint64  `json:"running"`
	Total   uint64  `json:"total"`
	LastPID uint64  `json:"last_pid"`
}

type Memory struct {
	Counts      map[string]uint64 `json:"counts,omitempty"`
	Estimated   bool              `json:"available_estimated,omitempty"`
	Values      map[string]uint64 `json:"bytes"`
	Used        uint64            `json:"used"`
	UsedPercent float64           `json:"used_percent"`
	SwapUsed    *uint64           `json:"swap_used"`
	SwapPercent *float64          `json:"swap_percent"`
}

type PressureLine struct {
	Avg10  float64 `json:"avg10"`
	Avg60  float64 `json:"avg60"`
	Avg300 float64 `json:"avg300"`
	Total  uint64  `json:"total_microseconds"`
}

type Pressure struct {
	Some  *PressureLine `json:"some,omitempty"`
	Full  *PressureLine `json:"full,omitempty"`
	Error string        `json:"error,omitempty"`
}

type Process struct {
	PID          int      `json:"pid"`
	PPID         int      `json:"ppid"`
	Name         string   `json:"name"`
	State        string   `json:"state"`
	UID          int      `json:"uid"`
	Threads      int      `json:"threads"`
	RSS          uint64   `json:"rss_bytes"`
	VMSize       uint64   `json:"virtual_bytes"`
	ReadBytes    *uint64  `json:"read_bytes"`
	WriteBytes   *uint64  `json:"write_bytes"`
	FDs          int      `json:"fd_count"`
	Cmdline      string   `json:"cmdline,omitempty"`
	CPUPercent   *float64 `json:"cpu_percent"`
	CPUJiffies   uint64   `json:"cpu_jiffies"`
	StartJiffies uint64   `json:"start_jiffies"`
	Errors       []string `json:"errors,omitempty"`
}

type ProcessSummary struct {
	Total   int            `json:"total"`
	States  map[string]int `json:"states"`
	Zombies int            `json:"zombies"`
	Threads int            `json:"threads"`
	RSS     uint64         `json:"rss_bytes"`
	Skipped int            `json:"skipped"`
}

type Network struct {
	Missing    []string                     `json:"unavailable,omitempty"`
	Interfaces map[string]NetInterface      `json:"interfaces"`
	TCP        map[string]int               `json:"tcp_states"`
	UDP        int                          `json:"udp_sockets"`
	Unix       int                          `json:"unix_sockets"`
	SNMP       map[string]map[string]uint64 `json:"snmp"`
	Netstat    map[string]map[string]uint64 `json:"netstat"`
}

type NetInterface struct {
	RXBytes   uint64   `json:"rx_bytes"`
	RXPackets uint64   `json:"rx_packets"`
	RXErrors  uint64   `json:"rx_errors"`
	RXDrops   uint64   `json:"rx_drops"`
	TXBytes   uint64   `json:"tx_bytes"`
	TXPackets uint64   `json:"tx_packets"`
	TXErrors  uint64   `json:"tx_errors"`
	TXDrops   uint64   `json:"tx_drops"`
	RXRate    *float64 `json:"rx_bytes_per_second"`
	TXRate    *float64 `json:"tx_bytes_per_second"`
}

type Disk struct {
	Name                   string   `json:"name"`
	Reads                  uint64   `json:"reads"`
	ReadSectors            uint64   `json:"read_sectors"`
	Writes                 uint64   `json:"writes"`
	WriteSectors           uint64   `json:"write_sectors"`
	InFlight               uint64   `json:"in_flight"`
	IOMilliseconds         uint64   `json:"io_milliseconds"`
	WeightedIOMilliseconds uint64   `json:"weighted_io_milliseconds"`
	ReadBPS                *float64 `json:"read_bytes_per_second"`
	WriteBPS               *float64 `json:"write_bytes_per_second"`
	BusyPercent            *float64 `json:"busy_percent"`
}

type Mount struct {
	Device  string `json:"device"`
	Target  string `json:"target"`
	FSType  string `json:"fs_type"`
	Options string `json:"options"`
}

type Cgroup struct {
	Path     string            `json:"path"`
	Version  int               `json:"version"`
	CPU      map[string]string `json:"cpu,omitempty"`
	Memory   map[string]string `json:"memory,omitempty"`
	IO       map[string]string `json:"io,omitempty"`
	PIDs     map[string]string `json:"pids,omitempty"`
	Pressure map[string]string `json:"pressure,omitempty"`
}

type Alert struct {
	Severity  string  `json:"severity"`
	Metric    string  `json:"metric"`
	Value     float64 `json:"value"`
	Threshold float64 `json:"threshold"`
	Message   string  `json:"message"`
}

type Snapshot struct {
	Interval        float64             `json:"elapsed_seconds"`
	Ticks           uint64              `json:"clock_ticks_per_second,omitempty"`
	Time            time.Time           `json:"timestamp"`
	Hostname        string              `json:"hostname"`
	Kernel          string              `json:"kernel"`
	Uptime          *float64            `json:"uptime_seconds"`
	CPUs            int                 `json:"logical_cpus"`
	Load            *Load               `json:"load,omitempty"`
	CPU             *CPUInfo            `json:"cpu,omitempty"`
	Memory          *Memory             `json:"memory,omitempty"`
	Pressure        map[string]Pressure `json:"pressure,omitempty"`
	Processes       *ProcessSummary     `json:"process_summary,omitempty"`
	TopProcesses    []Process           `json:"top_processes,omitempty"`
	SelectedProcess *Process            `json:"selected_process,omitempty"`
	Network         *Network            `json:"network,omitempty"`
	Disks           []Disk              `json:"disks,omitempty"`
	Mounts          []Mount             `json:"mounts,omitempty"`
	Cgroup          *Cgroup             `json:"cgroup,omitempty"`
	VMStat          map[string]uint64   `json:"vmstat,omitempty"`
	Filesystems     map[string]uint64   `json:"file_handles,omitempty"`
	Alerts          []Alert             `json:"alerts,omitempty"`
	Errors          []string            `json:"errors,omitempty"`
}

type Baseline struct {
	At        time.Time
	CPU       map[string]CPU
	Processes map[int]Process
	Network   map[string]NetInterface
	Disks     map[string]Disk
}

type Collector struct {
	problems []string
	cfg      Config
	base     *Baseline
	sections map[string]bool
}

func main() {
	cfg := Config{}
	flag.StringVar(&cfg.Proc, "proc", "/proc", "procfs root")
	flag.StringVar(&cfg.Sys, "sys", "/sys", "sysfs root")
	flag.DurationVar(&cfg.Interval, "interval", time.Second, "sampling interval")
	flag.IntVar(&cfg.Count, "count", 1, "samples, zero means continuous")
	flag.StringVar(&cfg.Format, "format", "text", "text, json, jsonl")
	flag.IntVar(&cfg.Top, "top", 10, "maximum processes to display")
	flag.IntVar(&cfg.PID, "pid", 0, "inspect a specific process")
	flag.BoolVar(&cfg.Detail, "detail", false, "include command lines, descriptors, and mounts")
	flag.StringVar(&cfg.Sections, "sections", "all", "comma-separated: cpu,memory,pressure,process,network,disk,mount,cgroup,vmstat,files")
	flag.Float64Var(&cfg.Threshold, "threshold", 80, "warning threshold percent")
	flag.StringVar(&cfg.Output, "output", "-", "output file or - for stdout")

	showVersion := flag.Bool("version", false, "print LIX version")
	flag.Uint64Var(&cfg.Ticks, "clock-ticks", 0, "process clock ticks per second (0 detects automatically)")
	cfg.Limits = map[string]float64{}
	for _, key := range []string{"cpu", "memory", "swap", "psi", "disk"} {
		flag.Func(key+"-threshold", "override warning percentage for "+key, func(raw string) error {
			value, err := strconv.ParseFloat(raw, 64)
			if err == nil {
				cfg.Limits[key] = value
			}
			return err
		})
	}
	flag.Parse()
	if *showVersion {
		fmt.Println("LIX", version)
		return
	}
	if flag.NArg() != 0 {
		fatal(errors.New("unexpected positional arguments"))
	}
	if err := run(cfg); err != nil {
		fatal(err)
	}
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, "lix:", err)
	os.Exit(1)
}

func (cfg Config) limit(key string) float64 {
	if v, ok := cfg.Limits[key]; ok {
		return v
	}
	return cfg.Threshold
}

func validPercent(v float64) bool { return v >= 0 && v <= 100 }

func validate(c Config) error {
	if c.Interval <= 0 {
		return errors.New("interval must be positive")
	}
	if c.Count < 0 || c.Top < 0 || c.PID < 0 {
		return errors.New("count, top and pid cannot be negative")
	}
	if !validPercent(c.Threshold) {
		return errors.New("threshold must be 0..100")
	}
	for key, v := range c.Limits {
		if !validPercent(v) {
			return fmt.Errorf("%s-threshold must be 0..100", key)
		}
	}
	switch c.Format {
	case "json":
		if c.Count != 1 {
			return errors.New("use jsonl for multiple samples")
		}
	case "jsonl", "text":
	default:
		return errors.New("use text, json or jsonl")
	}
	sections := sectionSet(c.Sections)
	for key := range sections {
		switch key {
		case "all", "cpu", "memory", "pressure", "process", "network", "disk", "mount", "cgroup", "vmstat", "files":
		default:
			return fmt.Errorf("unknown section %q", key)
		}
	}
	if c.PID > 0 && !sections["all"] && !sections["process"] {
		return errors.New("-pid requires the process section")
	}
	info, err := os.Stat(c.Proc)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return errors.New("proc root must be a directory")
	}
	return nil
}

func run(cfg Config) (err error) {
	if err = validate(cfg); err != nil {
		return err
	}
	out := os.Stdout
	if cfg.Output != "-" {
		out, err = os.OpenFile(cfg.Output, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0600)
		if err != nil {
			return err
		}
		defer func() { err = errors.Join(err, out.Close()) }()
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	collector := Collector{cfg: cfg, sections: sectionSet(cfg.Sections)}
	for i := 0; cfg.Count == 0 || i < cfg.Count; i++ {
		if i > 0 {
			select {
			case <-ctx.Done():
				return nil
			case <-time.After(cfg.Interval):
			}
		}
		if err = render(out, collector.Collect(), cfg); err != nil {
			return err
		}
	}
	return nil
}

// Procfs helpers. A collector owns the diagnostics for one scan at a time.

func sectionSet(s string) map[string]bool {
	m := map[string]bool{}
	for _, x := range strings.Split(s, ",") {
		m[strings.ToLower(strings.TrimSpace(x))] = true
	}
	return m
}

func (c *Collector) enabled(s string) bool { return c.sections["all"] || c.sections[s] }

func readFile(path string) (string, error) { b, e := os.ReadFile(path); return string(b), e }

func splitLines(s string) []string { return strings.Split(strings.TrimSpace(s), "\n") }

func (c *Collector) path(parts ...string) string {
	return filepath.Join(append([]string{c.cfg.Proc}, parts...)...)
}

func (c *Collector) sys(parts ...string) string {
	return filepath.Join(append([]string{c.cfg.Sys}, parts...)...)
}

func (c *Collector) problem(label string, err error) {
	if err != nil {
		c.problems = append(c.problems, label+": "+err.Error())
	}
}

func (c *Collector) read(path string) (string, bool) {
	data, err := readFile(path)
	if err != nil {
		c.problem("read", err)
		return "", false
	}
	return strings.TrimSpace(data), true
}

func number(s string) (float64, error) {
	v, err := strconv.ParseFloat(s, 64)
	if err != nil || v < 0 || math.IsInf(v, 0) || math.IsNaN(v) {
		return 0, fmt.Errorf("invalid number %q", s)
	}
	return v, nil
}

func values(fields []string, indices ...int) ([]uint64, error) {
	result := make([]uint64, len(indices))
	for i, index := range indices {
		if index >= len(fields) {
			return nil, errors.New("truncated record")
		}
		v, err := strconv.ParseUint(fields[index], 10, 64)
		if err != nil {
			return nil, err
		}
		result[i] = v
	}
	return result, nil
}

// AT_CLKTCK is entry 17 in the Linux auxiliary vector. Each pair uses
// the native word size and byte order of the running program.
func clockTicks(data []byte) (uint64, error) {
	const width = strconv.IntSize / 8
	word := func(b []byte) uint64 {
		if width == 4 {
			return uint64(binary.NativeEndian.Uint32(b))
		}
		return binary.NativeEndian.Uint64(b)
	}
	for len(data) >= 2*width {
		key, val := word(data), word(data[width:])
		if key == 0 {
			break
		}
		if key == 17 && val > 0 {
			return val, nil
		}
		data = data[2*width:]
	}
	return 0, errors.New("AT_CLKTCK unavailable, use -clock-ticks")
}

// A missing baseline or a counter reset yields null, never a fabricated rate.
func rate(now, previous uint64, elapsed, scale float64) *float64 {
	if elapsed <= 0 || now < previous {
		return nil
	}
	result := float64(now-previous) * scale / elapsed
	return &result
}

func (c *Collector) Collect() Snapshot {
	c.problems = nil
	s := Snapshot{Time: time.Now(), CPUs: runtime.NumCPU()}
	host, err := os.Hostname()
	c.problem("hostname", err)
	s.Hostname = host
	s.Kernel, _ = c.read(c.path("sys", "kernel", "osrelease"))
	if data, ok := c.read(c.path("uptime")); ok {
		raw, _, _ := strings.Cut(data, " ")
		v, err := number(raw)
		if err == nil {
			s.Uptime = &v
		} else {
			c.problem("uptime", err)
		}
	}
	old := c.base
	if old == nil {
		old = &Baseline{}
	} else {
		s.Interval = s.Time.Sub(old.At).Seconds()
	}
	next := &Baseline{At: s.Time, CPU: map[string]CPU{}, Processes: map[int]Process{}, Disks: map[string]Disk{}}
	if c.enabled("cpu") {
		c.sampleCPU(&s, old, next)
	}
	if c.enabled("memory") {
		c.sampleMemory(&s)
	}
	if c.enabled("pressure") {
		c.samplePressure(&s)
	}
	if c.enabled("process") {
		c.sampleProcesses(&s, old, next)
	}
	if c.enabled("network") {
		c.sampleNetwork(&s, old, next)
	}
	if c.enabled("disk") {
		c.sampleDisks(&s, old, next)
	}
	if c.enabled("mount") {
		s.Mounts = c.readMounts()
	}
	if c.enabled("cgroup") {
		s.Cgroup = c.readCgroup()
	}
	if c.enabled("vmstat") {
		s.VMStat = c.readKV(c.path("vmstat"))
	}
	if c.enabled("files") {
		s.Filesystems = c.readFileStats()
	}
	s.Errors = c.problems
	c.base = next
	return s
}

func (c *Collector) warn(s *Snapshot, key, metric string, value float64, message string) {
	threshold := c.cfg.limit(key)
	if value >= threshold {
		s.alert(metric, value, threshold, message)
	}
}

// CPU percentages use deltas from the same logical CPU.
func (c *Collector) sampleCPU(s *Snapshot, old, next *Baseline) {
	load, err := c.readLoad()
	if err != nil {
		c.problem("load", err)
	} else {
		s.Load = &load
	}
	info, err := c.readCPU()
	if err != nil {
		c.problem("cpu", err)
		return
	}
	s.CPU = &info
	for i := range info.Cores {
		core := &info.Cores[i]
		prev, ok := old.CPU[core.Name]
		next.CPU[core.Name] = *core
		if !ok || cpuTotal(*core) <= cpuTotal(prev) {
			continue
		}
		elapsed := float64(cpuTotal(*core) - cpuTotal(prev))
		core.Usage = rate(cpuBusy(*core), cpuBusy(prev), elapsed, 100)
		core.IOWaitPercent = rate(core.IOWait, prev.IOWait, elapsed, 100)
		core.StealPercent = rate(core.Steal, prev.Steal, elapsed, 100)
		if core.Usage != nil && *core.Usage > 100 {
			core.Usage = nil
		}
		if core.Name == "cpu" && core.Usage != nil {
			c.warn(s, "cpu", "CPU", *core.Usage, "aggregate CPU utilization")
		}
	}
}

func (s *Snapshot) alert(metric string, value, threshold float64, message string) {
	s.Alerts = append(s.Alerts, Alert{Severity: "warning", Metric: metric, Value: value, Threshold: threshold, Message: message})
}

func cpuTotal(c CPU) uint64 {
	return c.User + c.Nice + c.System + c.Idle + c.IOWait + c.IRQ + c.SoftIRQ + c.Steal
}

func cpuBusy(c CPU) uint64 { return c.User + c.Nice + c.System + c.IRQ + c.SoftIRQ + c.Steal }

func (c *Collector) readCPU() (CPUInfo, error) {
	v, e := readFile(c.path("stat"))
	if e != nil {
		return CPUInfo{}, e
	}
	result := CPUInfo{}
	for _, line := range splitLines(v) {
		f := strings.Fields(line)
		if len(f) < 2 {
			continue
		}
		if f[0] == "cpu" || strings.HasPrefix(f[0], "cpu") && len(f[0]) > 3 && f[0][3] >= '0' && f[0][3] <= '9' {
			if len(f) < 5 {
				return CPUInfo{}, fmt.Errorf("truncated cpu record: %s", line)
			}
			vals := make([]uint64, 10)
			for i := 1; i < len(f) && i <= 10; i++ {
				n, e := strconv.ParseUint(f[i], 10, 64)
				if e != nil {
					return CPUInfo{}, e
				}
				vals[i-1] = n
			}
			result.Cores = append(result.Cores, CPU{
				Name: f[0], User: vals[0], Nice: vals[1], System: vals[2],
				Idle: vals[3], IOWait: vals[4], IRQ: vals[5], SoftIRQ: vals[6],
				Steal: vals[7], Guest: vals[8], GuestNice: vals[9],
			})
			continue
		}
		n, err := strconv.ParseUint(f[1], 10, 64)
		if err != nil {
			c.problem("stat "+f[0], err)
			continue
		}
		switch f[0] {
		case "ctxt":
			result.Context = n
		case "processes":
			result.Forks = n
		case "procs_running":
			result.Running = n
		case "procs_blocked":
			result.Blocked = n
		case "btime":
			result.Boot = n
		case "intr":
			result.Interrupts = n
		case "softirq":
			result.SoftInterrupts = n
		}
	}
	if len(result.Cores) == 0 || result.Cores[0].Name != "cpu" {
		return result, errors.New("missing aggregate CPU")
	}
	return result, nil
}

func (c *Collector) readLoad() (Load, error) {
	v, e := readFile(c.path("loadavg"))
	if e != nil {
		return Load{}, e
	}
	f := strings.Fields(v)
	if len(f) < 5 {
		return Load{}, errors.New("truncated loadavg")
	}
	parts := strings.SplitN(f[3], "/", 2)
	if len(parts) != 2 {
		return Load{}, errors.New("invalid task count")
	}

	var averages [3]float64
	for i := range averages {
		value, err := number(f[i])
		if err != nil {
			return Load{}, err
		}
		averages[i] = value
	}
	counts, err := values([]string{parts[0], parts[1], f[4]}, 0, 1, 2)
	if err != nil {
		return Load{}, err
	}
	return Load{One: averages[0], Five: averages[1], Fifteen: averages[2],
		Running: counts[0], Total: counts[1], LastPID: counts[2]}, nil
}

// Memory counters with a kB suffix are converted to bytes. Page counts
// such as HugePages_Total have no size suffix and stay in a separate map.
func (c *Collector) sampleMemory(s *Snapshot) {
	data, ok := c.read(c.path("meminfo"))
	if !ok {
		return
	}
	m := Memory{Values: map[string]uint64{}, Counts: map[string]uint64{}}
	for _, line := range splitLines(data) {
		f := strings.Fields(line)
		n, err := values(f, 1)
		if err != nil {
			c.problem("meminfo", err)
			continue
		}
		key := strings.TrimSuffix(f[0], ":")
		if len(f) == 2 {
			m.Counts[key] = n[0]
			continue
		}
		if f[2] != "kB" || n[0] > math.MaxUint64/1024 {
			c.problem(key, errors.New("invalid memory size"))
			continue
		}
		m.Values[key] = n[0] * 1024
	}
	total := m.Values["MemTotal"]
	available, found := m.Values["MemAvailable"]
	if !found {
		for _, key := range []string{"MemFree", "Buffers", "Cached"} {
			size, present := m.Values[key]
			if !present || size > total-available {
				c.problem("meminfo", errors.New("cannot estimate available memory"))
				return
			}
			available += size
		}
		m.Estimated = true
		m.Values["MemAvailable"] = available
	}
	if total == 0 || available > total {
		c.problem("meminfo", errors.New("invalid total or available memory"))
		return
	}
	m.Used = total - available
	m.UsedPercent = 100 * float64(m.Used) / float64(total)
	c.warn(s, "memory", "memory", m.UsedPercent, "memory usage")
	swap, hasTotal := m.Values["SwapTotal"]
	free, hasFree := m.Values["SwapFree"]
	if !hasTotal || !hasFree || free > swap {
		c.problem("meminfo", errors.New("swap data unavailable"))
	} else {
		used := swap - free
		percent := 0.0
		if swap > 0 {
			percent = 100 * float64(used) / float64(swap)
			c.warn(s, "swap", "swap", percent, "swap usage")
		}
		m.SwapUsed = &used
		m.SwapPercent = &percent
	}
	s.Memory = &m
}

func parsePressure(line string) (*PressureLine, error) {
	fields := map[string]string{}
	for _, token := range strings.Fields(line) {
		key, value, ok := strings.Cut(token, "=")
		if ok {
			fields[key] = value
		}
	}
	p := PressureLine{}
	for key, dst := range map[string]*float64{"avg10": &p.Avg10, "avg60": &p.Avg60, "avg300": &p.Avg300} {
		v, err := number(fields[key])
		if err != nil || !validPercent(v) {
			return nil, fmt.Errorf("invalid %s", key)
		}
		*dst = v
	}
	total, err := strconv.ParseUint(fields["total"], 10, 64)
	if err != nil {
		return nil, err
	}
	p.Total = total
	return &p, nil
}

func (c *Collector) samplePressure(s *Snapshot) {
	s.Pressure = map[string]Pressure{}
	for _, name := range []string{"cpu", "memory", "io"} {
		data, err := readFile(c.path("pressure", name))
		var p Pressure
		if err == nil {
			for _, line := range splitLines(data) {
				kind, _, _ := strings.Cut(line, " ")
				if kind != "some" && kind != "full" {
					continue
				}
				var row *PressureLine
				row, err = parsePressure(line)
				if err != nil {
					break
				}
				if kind == "some" {
					p.Some = row
				} else {
					p.Full = row
				}
			}
			if err == nil && p.Some == nil {
				err = errors.New("missing some pressure record")
			}
		}
		if err != nil {
			p.Error = err.Error()
			c.problem("psi."+name, err)
		}
		if p.Some != nil {
			c.warn(s, "psi", "psi."+name, p.Some.Avg10, "pressure some avg10")
		}
		s.Pressure[name] = p
	}
}

// Process CPU is a percentage of one logical CPU. Check start time before
// comparing two records because Linux may reuse a PID between scans.
func (c *Collector) sampleProcesses(s *Snapshot, old, next *Baseline) {
	if c.cfg.Ticks == 0 {
		data, err := os.ReadFile(c.path("self", "auxv"))
		if err == nil {
			c.cfg.Ticks, err = clockTicks(data)
		}
		c.problem("process clock ticks", err)
	}
	s.Ticks = c.cfg.Ticks
	list, summary, err := c.readProcesses()
	if err != nil {
		c.problem("process", err)
		return
	}
	s.Processes = &summary
	for i := range list {
		p := &list[i]
		prev, ok := old.Processes[p.PID]
		if ok && prev.StartJiffies == p.StartJiffies && s.Ticks > 0 {
			p.CPUPercent = rate(p.CPUJiffies, prev.CPUJiffies, s.Interval, 100/float64(s.Ticks))
		}
		next.Processes[p.PID] = Process{CPUJiffies: p.CPUJiffies, StartJiffies: p.StartJiffies}
		if p.PID == c.cfg.PID {
			copy := *p
			s.SelectedProcess = &copy
		}
	}
	sort.Slice(list, func(i, j int) bool {
		a, b := list[i], list[j]
		if a.CPUPercent == nil && b.CPUPercent != nil {
			return false
		}
		if a.CPUPercent != nil && b.CPUPercent == nil {
			return true
		}
		if a.CPUPercent != nil && *a.CPUPercent != *b.CPUPercent {
			return *a.CPUPercent > *b.CPUPercent
		}
		if a.RSS != b.RSS {
			return a.RSS > b.RSS
		}
		return a.PID < b.PID
	})
	s.TopProcesses = list[:min(len(list), c.cfg.Top)]
	if c.cfg.PID > 0 && s.SelectedProcess == nil {
		c.problem("process", fmt.Errorf("pid %d not found or inaccessible", c.cfg.PID))
	}
	if summary.Zombies > 0 {
		s.Alerts = append(s.Alerts, Alert{Severity: "info", Metric: "zombies", Value: float64(summary.Zombies), Message: "zombie processes detected"})
	}
}

func (c *Collector) readProcesses() ([]Process, ProcessSummary, error) {
	entries, e := os.ReadDir(c.path())
	if e != nil {
		return nil, ProcessSummary{}, e
	}
	summary := ProcessSummary{States: map[string]int{}}
	list := make([]Process, 0, len(entries))
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		pid, e := strconv.Atoi(entry.Name())
		if e != nil || pid <= 0 {
			continue
		}
		p, e := c.readProcess(pid)
		if e != nil {
			summary.Skipped++
			if !errors.Is(e, os.ErrNotExist) || c.cfg.PID == pid {
				c.problem(fmt.Sprintf("process %d", pid), e)
			}
			continue
		}
		summary.Total++
		summary.States[p.State]++
		summary.Threads += p.Threads
		summary.RSS += p.RSS
		if p.State == "Z" {
			summary.Zombies++
		}
		list = append(list, p)
	}
	return list, summary, nil
}

func (c *Collector) readProcess(pid int) (Process, error) {
	p := Process{PID: pid, UID: -1, FDs: -1}
	base := c.path(strconv.Itoa(pid))
	v, e := readFile(filepath.Join(base, "stat"))
	if e != nil {
		return p, e
	}
	left := strings.IndexByte(v, '(')
	right := strings.LastIndexByte(v, ')')
	if left < 0 || right <= left {
		return p, errors.New("invalid process stat")
	}
	p.Name = v[left+1 : right]
	f := strings.Fields(v[right+1:])
	if len(f) < 22 {
		return p, errors.New("truncated process stat")
	}

	// Fields after the final ')' begin with Linux stat field 3 (state).
	n, err := values(f, 1, 11, 12, 17, 19, 20, 21)
	if err != nil {
		return p, err
	}
	p.State = f[0]
	p.PPID = int(n[0])
	p.CPUJiffies = n[1] + n[2]
	p.Threads = int(n[3])
	p.StartJiffies = n[4]
	p.VMSize = n[5]
	p.RSS = n[6] * uint64(os.Getpagesize())
	read := func(name string) string {
		data, err := readFile(filepath.Join(base, name))
		if err != nil {
			p.Errors = append(p.Errors, err.Error())
		}
		return data
	}
	for _, line := range splitLines(read("status")) {
		if strings.HasPrefix(line, "Uid:") {
			uid, err := values(strings.Fields(line), 1)
			if err == nil {
				p.UID = int(uid[0])
			} else {
				p.Errors = append(p.Errors, "invalid UID")
			}
		}
	}
	if c.cfg.Detail || pid == c.cfg.PID {
		p.Cmdline = strings.TrimSpace(strings.ReplaceAll(read("cmdline"), "\x00", " "))
		entries, err := os.ReadDir(filepath.Join(base, "fd"))
		if err != nil {
			p.Errors = append(p.Errors, err.Error())
		} else {
			p.FDs = len(entries)
		}
		for _, line := range splitLines(read("io")) {
			key, raw, ok := strings.Cut(line, ":")
			if !ok || (key != "read_bytes" && key != "write_bytes") {
				continue
			}
			count, err := strconv.ParseUint(strings.TrimSpace(raw), 10, 64)
			if err != nil {
				p.Errors = append(p.Errors, err.Error())
				continue
			}
			if key == "read_bytes" {
				p.ReadBytes = &count
			} else {
				p.WriteBytes = &count
			}
		}
	}
	return p, nil
}

// Network data belongs to the current network namespace.
func (c *Collector) sampleNetwork(s *Snapshot, old, next *Baseline) {
	n := Network{Interfaces: map[string]NetInterface{}, TCP: map[string]int{}}
	s.Network = &n
	next.Network = n.Interfaces
	data, ok := c.read(c.path("net", "dev"))
	if !ok {
		n.Missing = append(n.Missing, "dev")
	}
	for _, line := range splitLines(data) {
		name, raw, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		name = strings.TrimSpace(name)
		fields, err := values(strings.Fields(raw), 0, 1, 2, 3, 8, 9, 10, 11)
		if err != nil {
			c.problem("network "+name, err)
			continue
		}
		v := NetInterface{
			RXBytes: fields[0], RXPackets: fields[1], RXErrors: fields[2], RXDrops: fields[3],
			TXBytes: fields[4], TXPackets: fields[5], TXErrors: fields[6], TXDrops: fields[7],
		}
		if prev, ok := old.Network[name]; ok {
			v.RXRate = rate(v.RXBytes, prev.RXBytes, s.Interval, 1)
			v.TXRate = rate(v.TXBytes, prev.TXBytes, s.Interval, 1)
		}
		n.Interfaces[name] = v
	}
	states := []string{"", "ESTABLISHED", "SYN_SENT", "SYN_RECV", "FIN_WAIT1", "FIN_WAIT2", "TIME_WAIT",
		"CLOSE", "CLOSE_WAIT", "LAST_ACK", "LISTEN", "CLOSING", "NEW_SYN_RECV"}
	for _, name := range []string{"tcp", "tcp6", "udp", "udp6", "unix"} {
		value, ok := c.read(c.path("net", name))
		if !ok {
			n.Missing = append(n.Missing, name)
			continue
		}
		for _, line := range splitLines(value)[1:] {
			f := strings.Fields(line)
			if len(f) < 4 {
				c.problem(name, errors.New("truncated socket record"))
				continue
			}
			switch name {
			case "unix":
				n.Unix++
			case "udp", "udp6":
				n.UDP++
			default:
				state := f[3]
				code, err := strconv.ParseUint(state, 16, 8)
				if err == nil && code > 0 && int(code) < len(states) {
					state = states[code]
				}
				n.TCP[state]++
			}
		}
	}
	n.SNMP = c.readProtocolMap("snmp")
	n.Netstat = c.readProtocolMap("netstat")
}

func (c *Collector) readProtocolMap(name string) map[string]map[string]uint64 {
	v, e := readFile(c.path("net", name))
	if e != nil {
		c.problem(name, e)
		return nil
	}
	lines := splitLines(v)
	result := map[string]map[string]uint64{}
	for i := 0; i+1 < len(lines); i += 2 {
		keys := strings.Fields(lines[i])
		vals := strings.Fields(lines[i+1])
		if len(keys) != len(vals) || len(keys) == 0 || keys[0] != vals[0] {
			continue
		}
		group := strings.TrimSuffix(keys[0], ":")
		result[group] = map[string]uint64{}
		for j := 1; j < len(keys); j++ {
			if n, e := strconv.ParseUint(vals[j], 10, 64); e == nil {
				result[group][keys[j]] = n
			}
		}
	}
	return result
}

// Diskstats sector counters use 512-byte units.
func (c *Collector) sampleDisks(s *Snapshot, old, next *Baseline) {
	data, ok := c.read(c.path("diskstats"))
	if !ok {
		return
	}
	for _, line := range splitLines(data) {
		if line == "" {
			continue
		}
		f := strings.Fields(line)
		counts, err := values(f, 3, 5, 7, 9, 11, 12, 13)
		if err != nil {
			c.problem("diskstats", err)
			continue
		}
		d := Disk{Name: f[2], Reads: counts[0], ReadSectors: counts[1],
			Writes: counts[2], WriteSectors: counts[3], InFlight: counts[4],
			IOMilliseconds: counts[5], WeightedIOMilliseconds: counts[6]}
		if prev, ok := old.Disks[d.Name]; ok {
			d.ReadBPS = rate(d.ReadSectors, prev.ReadSectors, s.Interval, 512)
			d.WriteBPS = rate(d.WriteSectors, prev.WriteSectors, s.Interval, 512)
			d.BusyPercent = rate(d.IOMilliseconds, prev.IOMilliseconds, s.Interval, 0.1)
			if d.BusyPercent != nil {
				c.warn(s, "disk", "disk."+d.Name, *d.BusyPercent, "disk busy time")
			}
		}
		next.Disks[d.Name] = d
		s.Disks = append(s.Disks, d)
	}
}

func unescapeMount(s string) string {
	r := strings.NewReplacer("\\040", " ", "\\011", "\t", "\\012", "\n", "\\134", "\\")
	return r.Replace(s)
}

func (c *Collector) readMounts() []Mount {
	v, e := readFile(c.path("self", "mountinfo"))
	if e != nil {
		c.problem("read", e)
		return nil
	}
	out := []Mount{}
	for _, line := range splitLines(v) {
		parts := strings.SplitN(line, " - ", 2)
		if len(parts) != 2 {
			c.problem("mountinfo", errors.New("invalid mount record"))
			continue
		}
		a := strings.Fields(parts[0])
		b := strings.Fields(parts[1])
		if len(a) < 6 || len(b) < 3 {
			c.problem("mountinfo", errors.New("short mount record"))
			continue
		}
		out = append(out, Mount{Device: unescapeMount(b[1]), Target: unescapeMount(a[4]), FSType: b[0], Options: a[5]})
	}
	return out
}

func (c *Collector) readKV(path string) map[string]uint64 {
	v, e := readFile(path)
	if e != nil {
		c.problem("read", e)
		return nil
	}
	m := map[string]uint64{}
	for _, line := range splitLines(v) {
		f := strings.Fields(line)
		n, err := values(f, 1)
		if err != nil {
			c.problem(path, err)
			continue
		}
		m[f[0]] = n[0]
	}
	return m
}

func (c *Collector) readFileStats() map[string]uint64 {
	v, e := readFile(c.path("sys", "fs", "file-nr"))
	if e != nil {
		c.problem("read", e)
		return nil
	}
	f := strings.Fields(v)

	numbers, err := values(f, 0, 1, 2)
	if err != nil {
		c.problem("file-nr", err)
		return nil
	}
	return map[string]uint64{"allocated": numbers[0], "unused": numbers[1], "maximum": numbers[2]}
}

// Read the observer's unified hierarchy. Controllers are optional.
func (c *Collector) readCgroup() *Cgroup {
	data, ok := c.read(c.path("self", "cgroup"))
	if !ok {
		return nil
	}
	g := &Cgroup{}
	for _, line := range splitLines(data) {
		fields := strings.SplitN(line, ":", 3)
		if len(fields) != 3 {
			continue
		}
		if fields[0] == "0" && fields[1] == "" {
			g.Version = 2
			g.Path = fields[2]
			break
		}
		g.Version = 1
	}
	if g.Version == 1 {
		c.problem("cgroup", errors.New("v1 detected, controller metrics require v2"))
		return g
	}
	if !filepath.IsAbs(g.Path) || filepath.Clean(g.Path) != g.Path {
		c.problem("cgroup", errors.New("invalid or unreachable cgroup path"))
		return nil
	}
	dir := c.sys("fs", "cgroup", strings.TrimPrefix(g.Path, "/"))
	if _, err := os.Stat(dir); err != nil {
		c.problem("cgroup", err)
		return g
	}
	readGroup := func(names ...string) map[string]string {
		result := map[string]string{}
		for _, name := range names {
			data, err := readFile(filepath.Join(dir, name))
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			if err != nil {
				c.problem("cgroup", err)
				continue
			}
			result[name] = strings.TrimSpace(data)
		}
		return result
	}
	g.CPU = readGroup("cpu.stat", "cpu.max", "cpu.weight", "cpu.pressure")
	g.Memory = readGroup(
		"memory.current", "memory.max", "memory.peak", "memory.swap.current", "memory.swap.max",
		"memory.events", "memory.stat", "memory.pressure")
	g.IO = readGroup("io.stat", "io.max", "io.pressure")
	g.PIDs = readGroup("pids.current", "pids.max", "pids.events")
	g.Pressure = make(map[string]string)
	for _, group := range []map[string]string{g.CPU, g.Memory, g.IO} {
		for key, value := range group {
			if strings.HasSuffix(key, ".pressure") {
				g.Pressure[key] = value
			}
		}
	}
	if len(g.CPU)+len(g.Memory)+len(g.IO)+len(g.PIDs)+len(g.Pressure) == 0 {
		c.problem("cgroup", errors.New("no readable v2 metrics"))
	}
	return g
}

// Report formatting.
func percent(v *float64) string {
	if v == nil {
		return "n/a"
	}
	return fmt.Sprintf("%.2f%%", *v)
}

func throughput(v *float64) string {
	if v == nil {
		return "n/a"
	}
	if *v < 1024 {
		return fmt.Sprintf("%.2f B", *v)
	}
	return human(uint64(*v))
}

func human(n uint64) string {
	if n < 1024 {
		return fmt.Sprintf("%d B", n)
	}
	x := float64(n)
	units := []string{"B", "KiB", "MiB", "GiB", "TiB", "PiB", "EiB"}
	i := 0
	for x >= 1024 && i < len(units)-1 {
		x /= 1024
		i++
	}
	return fmt.Sprintf("%.2f %s", x, units[i])
}

func duration(seconds *float64) string {
	if seconds == nil {
		return "n/a"
	}
	s := *seconds
	if s < 0 || math.IsNaN(s) || math.IsInf(s, 0) {
		return "unknown"
	}
	d := uint64(s)
	return fmt.Sprintf("%dd %02dh %02dm %02ds", d/86400, d%86400/3600, d%3600/60, d%60)
}

func render(output io.Writer, s Snapshot, c Config) error {
	if c.Format == "json" || c.Format == "jsonl" {
		enc := json.NewEncoder(output)
		enc.SetIndent("", "  ")
		if c.Format == "jsonl" {
			enc.SetIndent("", "")
		}
		return enc.Encode(s)
	}
	w := bufio.NewWriter(output)
	_, e := fmt.Fprintf(w, "LIX  %s  %s  kernel=%s  uptime=%s  cpus=%d\n",
		s.Time.Format(time.RFC3339), s.Hostname, s.Kernel, duration(s.Uptime), s.CPUs)
	if e != nil {
		return e
	}
	if s.Interval == 0 && (s.CPU != nil || s.Network != nil || s.Processes != nil || len(s.Disks) > 0) {
		fmt.Fprintln(w, "BASELINE  interval metrics need another sample (use -count 2)")
	}
	if s.Load != nil {
		fmt.Fprintf(w, "LOAD  1m=%.2f  5m=%.2f  15m=%.2f  tasks=%d/%d\n",
			s.Load.One, s.Load.Five, s.Load.Fifteen, s.Load.Running, s.Load.Total)
	}
	if s.CPU != nil {
		fmt.Fprintln(w, "CPU")
		for i, v := range s.CPU.Cores {
			if i > 0 && i > 64 && !c.Detail {
				fmt.Fprintln(w, "  additional cores omitted (use -detail)")
				break
			}
			fmt.Fprintf(w, "  %-8s usage=%7s iowait=%7s steal=%7s ticks=%d\n",
				v.Name, percent(v.Usage), percent(v.IOWaitPercent), percent(v.StealPercent), cpuTotal(v))
		}
		fmt.Fprintf(w, "  context=%d forks=%d running=%d blocked=%d interrupts=%d\n",
			s.CPU.Context, s.CPU.Forks, s.CPU.Running, s.CPU.Blocked, s.CPU.Interrupts)
	}
	if s.Memory != nil {
		m := s.Memory
		swap := "n/a"
		if m.SwapUsed != nil {
			swap = fmt.Sprintf("%s/%s (%s)", human(*m.SwapUsed), human(m.Values["SwapTotal"]), percent(m.SwapPercent))
		}
		available := human(m.Values["MemAvailable"])
		if m.Estimated {
			available += " (estimated)"
		}
		fmt.Fprintf(w, "MEMORY  used=%s (%.2f%%) total=%s available=%s swap=%s\n",
			human(m.Used), m.UsedPercent, human(m.Values["MemTotal"]), available, swap)
		if c.Detail {
			for _, key := range sortedKeys(m.Counts) {
				fmt.Fprintf(w, "  %-24s %d\n", key, m.Counts[key])
			}
			keys := sortedKeys(m.Values)
			for _, k := range keys {
				fmt.Fprintf(w, "  %-24s %s\n", k, human(m.Values[k]))
			}
		}
	}
	if len(s.Pressure) > 0 {
		fmt.Fprintln(w, "PRESSURE")
		for _, name := range []string{"cpu", "memory", "io"} {
			p := s.Pressure[name]
			if p.Error != "" {
				fmt.Fprintf(w, "  %-8s unavailable: %s\n", name, p.Error)
				continue
			}
			if p.Some != nil {
				fmt.Fprintf(w, "  %-8s some avg10=%6.2f avg60=%6.2f avg300=%6.2f total=%d\n",
					name, p.Some.Avg10, p.Some.Avg60, p.Some.Avg300, p.Some.Total)
			}
			if p.Full != nil {
				fmt.Fprintf(w, "           full avg10=%6.2f avg60=%6.2f avg300=%6.2f total=%d\n",
					p.Full.Avg10, p.Full.Avg60, p.Full.Avg300, p.Full.Total)
			}
		}
	}
	if s.Processes != nil {
		p := s.Processes
		fmt.Fprintf(w, "PROCESSES  total=%d zombies=%d threads=%d skipped=%d\n",
			p.Total, p.Zombies, p.Threads, p.Skipped)
		for _, k := range sortedKeys(p.States) {
			fmt.Fprintf(w, "  state %-4s %d\n", k, p.States[k])
		}
		for _, p := range s.TopProcesses {
			fmt.Fprintf(w, "  pid=%-7d ppid=%-7d state=%-2s cpu=%7s rss=%-12s threads=%-4d %s\n",
				p.PID, p.PPID, p.State, percent(p.CPUPercent), human(p.RSS), p.Threads, strconv.Quote(p.Name))
			if c.Detail && p.Cmdline != "" {
				fmt.Fprintf(w, "    cmdline=%q fds=%d\n", p.Cmdline, p.FDs)
			}
			for _, msg := range p.Errors {
				fmt.Fprintf(w, "    %s\n", msg)
			}
		}
		if s.SelectedProcess != nil {
			b, _ := json.MarshalIndent(s.SelectedProcess, "  ", "  ")
			fmt.Fprintf(w, "SELECTED PROCESS\n  %s\n", b)
		}
	}
	if s.Network != nil {
		fmt.Fprintln(w, "NETWORK")
		for _, name := range sortedKeys(s.Network.Interfaces) {
			v := s.Network.Interfaces[name]
			fmt.Fprintf(w, "  %-14s rx=%-12s tx=%-12s rx/s=%-12s tx/s=%-12s errors=%d/%d drops=%d/%d\n",
				name, human(v.RXBytes), human(v.TXBytes), throughput(v.RXRate), throughput(v.TXRate), v.RXErrors, v.TXErrors, v.RXDrops, v.TXDrops)
		}
		if len(s.Network.Missing) > 0 {
			fmt.Fprintf(w, "  Partial network data, missing %v\n", s.Network.Missing)
		}
		fmt.Fprintf(w, "  TCP=%v UDP=%d UNIX=%d\n", s.Network.TCP, s.Network.UDP, s.Network.Unix)
	}
	if s.Disks != nil {
		fmt.Fprintln(w, "DISKS")
		for _, d := range s.Disks {
			fmt.Fprintf(w, "  %-12s reads=%-10d writes=%-10d read/s=%-12s write/s=%-12s busy=%7s\n",
				d.Name, d.Reads, d.Writes, throughput(d.ReadBPS), throughput(d.WriteBPS), percent(d.BusyPercent))
		}
	}
	if s.Cgroup != nil {
		fmt.Fprintf(w, "CGROUP  version=%d path=%s\n", s.Cgroup.Version, s.Cgroup.Path)
		if !c.Detail {
			for _, group := range []map[string]string{s.Cgroup.CPU, s.Cgroup.Memory, s.Cgroup.PIDs} {
				for _, key := range []string{"cpu.max", "memory.current", "memory.max", "pids.current", "pids.max"} {
					if value, ok := group[key]; ok {
						fmt.Fprintf(w, "  %-18s %s\n", key, value)
					}
				}
			}
		}
		if c.Detail {
			for _, m := range []map[string]string{s.Cgroup.CPU, s.Cgroup.Memory, s.Cgroup.IO, s.Cgroup.PIDs} {
				for _, k := range sortedKeys(m) {
					fmt.Fprintf(w, "  %s: %s\n", k, strings.ReplaceAll(m[k], "\n", "; "))
				}
			}
		}
	}
	if s.Mounts != nil {
		fmt.Fprintf(w, "MOUNTS  count=%d\n", len(s.Mounts))
		if !c.Detail {
			for _, group := range []map[string]string{s.Cgroup.CPU, s.Cgroup.Memory, s.Cgroup.PIDs} {
				for _, key := range []string{"cpu.max", "memory.current", "memory.max", "pids.current", "pids.max"} {
					if value, ok := group[key]; ok {
						fmt.Fprintf(w, "  %-18s %s\n", key, value)
					}
				}
			}
		}
		if c.Detail {
			for _, m := range s.Mounts {
				fmt.Fprintf(w, "  %-10s %-30s %s\n", m.FSType, m.Target, m.Device)
			}
		}
	}
	if s.VMStat != nil {
		fmt.Fprintf(w, "VMSTAT  keys=%d", len(s.VMStat))
		for _, key := range []string{"pgfault", "pgmajfault", "pswpin", "pswpout"} {
			if value, ok := s.VMStat[key]; ok {
				fmt.Fprintf(w, " %s=%d", key, value)
			}
		}
		fmt.Fprintln(w)
	}
	if s.Filesystems != nil {
		fmt.Fprintf(w, "FILE HANDLES  allocated=%d max=%d\n", s.Filesystems["allocated"], s.Filesystems["maximum"])
	}
	for _, a := range s.Alerts {
		fmt.Fprintf(w, "ALERT [%s] %s: %s (%.2f)\n", a.Severity, a.Metric, a.Message, a.Value)
	}
	for _, msg := range s.Errors {
		fmt.Fprintf(w, "ERROR %s\n", msg)
	}
	fmt.Fprintln(w)
	return w.Flush()
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
