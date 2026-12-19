package main

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// Build a small Linux snapshot without depending on the machine running the tests.
func put(t *testing.T, root, path, data string) {
	t.Helper()
	full := filepath.Join(root, path)
	if err := os.MkdirAll(filepath.Dir(full), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
}

func processStat(start, ticks int) string {
	return fmt.Sprintf("42 (test ) task) R 1 0 0 0 0 0 0 0 0 0 %d 2 0 0 0 0 3 0 %d 8192 2", ticks, start)
}

func fixture(t *testing.T, sections string) *Collector {
	t.Helper()
	root := t.TempDir()
	cfg := Config{Proc: root, Sys: filepath.Join(root, "sysfs"), Sections: sections,
		Format: "text", Interval: time.Second, Count: 1, Threshold: 80, Top: 3, Ticks: 250}
	files := map[string]string{
		"sys/kernel/osrelease": "test",
		"uptime":               "124.5 100",
		"stat":                 "cpu 10 0 5 85 0 0 0 0\nctxt 10",
		"loadavg":              "0.00 0.02 0.10 1/5 99",
		"meminfo":              "MemTotal: 100 kB\nMemAvailable: 30 kB\nSwapTotal: 50 kB\nSwapFree: 20 kB\nHugePages_Total: 8",
		"42/stat":              processStat(70, 50),
		"42/status":            "Uid: 1001 1001 1001 1001",
		"42/io":                "read_bytes: 21\nwrite_bytes: 22",
		"42/cmdline":           "test\x00arg",
		"42/fd/1":              "",
		"net/dev":              "eth0: 100 2 0 0 0 0 0 0 200 1 0 0 0 0 0 0",
		"net/tcp":              "header\n0: aa bb 0A",
		"net/tcp6":             "header", "net/udp": "header", "net/udp6": "header", "net/unix": "header",
		"net/snmp": "Ip: In\nIp: 5", "net/netstat": "TcpExt: Sync\nTcpExt: 7",
		"diskstats":                           "8 0 vda 1 0 20 0 2 0 40 0 1 100 12",
		"self/mountinfo":                      "1 0 8:0 / /a\\040b rw - ext4 /dev/vda rw",
		"self/cgroup":                         "0::/demo",
		"sysfs/fs/cgroup/demo/memory.current": "12",
		"sysfs/fs/cgroup/demo/cpu.max":        "max 100000",
		"vmstat":                              "pgfault 88",
		"sys/fs/file-nr":                      "10 0 999",
	}
	for _, name := range []string{"cpu", "memory", "io"} {
		files["pressure/"+name] = "some avg10=2.50 avg60=2 avg300=0 total=42"
	}
	for name, data := range files {
		put(t, root, name, data)
	}
	return &Collector{cfg: cfg, sections: sectionSet(sections)}
}

func checkRate(t *testing.T, value *float64, want float64) {
	t.Helper()
	if value == nil || math.Abs(*value-want) > 0.00001 {
		t.Fatalf("expected %v, got %s", want, percent(value))
	}
}

func TestTwoSamples(t *testing.T) {
	c := fixture(t, "all")
	c.cfg.PID = 42
	c.cfg.Limits = map[string]float64{"cpu": 49, "memory": 70, "disk": 0, "psi": 2, "swap": 60}
	a := c.Collect()
	if len(a.Errors) != 0 {
		t.Fatal(a.Errors)
	}
	if a.CPU.Cores[0].Usage != nil || a.TopProcesses[0].CPUPercent != nil || a.Network.Interfaces["eth0"].RXRate != nil || a.Disks[0].BusyPercent != nil {
		t.Fatal("baseline reported a rate")
	}
	if a.SelectedProcess.Name != "test ) task" || a.SelectedProcess.FDs != 1 || a.SelectedProcess.Cmdline != "test arg" || *a.SelectedProcess.ReadBytes != 21 {
		t.Fatal(a.SelectedProcess)
	}
	if a.Memory.Counts["HugePages_Total"] != 8 || a.Memory.Used != 70*1024 || a.Mounts[0].Target != "/a b" || a.Cgroup.Memory["memory.current"] != "12" || a.Network.TCP["LISTEN"] != 1 {
		t.Fatal(a)
	}
	put(t, c.cfg.Proc, "stat", "cpu 60 0 5 135")
	put(t, c.cfg.Proc, "42/stat", processStat(70, 300))
	put(t, c.cfg.Proc, "net/dev", "eth0: 110 2 0 0 0 0 0 0 199 1 0 0 0 0 0 0")
	put(t, c.cfg.Proc, "diskstats", "8 0 vda 1 0 22 0 2 0 41 0 1 200 12")
	c.base.At = time.Now().Add(-time.Second)
	b := c.Collect()
	checkRate(t, b.CPU.Cores[0].Usage, 50)
	checkRate(t, b.SelectedProcess.CPUPercent, 100/b.Interval)
	checkRate(t, b.Network.Interfaces["eth0"].RXRate, 10/b.Interval)
	checkRate(t, b.Disks[0].ReadBPS, 1024/b.Interval)
	checkRate(t, b.Disks[0].BusyPercent, 10/b.Interval)
	if b.Network.Interfaces["eth0"].TXRate != nil {
		t.Fatal("counter reset")
	}
	if len(b.Alerts) != 7 {
		t.Fatal(b.Alerts)
	}
	put(t, c.cfg.Proc, "42/stat", processStat(71, 400))
	if c.Collect().SelectedProcess.CPUPercent != nil {
		t.Fatal("PID reuse")
	}
}

func TestMemoryFallback(t *testing.T) {
	c := fixture(t, "memory")
	put(t, c.cfg.Proc, "meminfo", "MemTotal: 100 kB\nMemFree: 20 kB\nCached: 10 kB\nBuffers: 10 kB")
	m := c.Collect().Memory
	if !m.Estimated || m.UsedPercent != 60 || m.SwapUsed != nil {
		t.Fatal(m)
	}
	put(t, c.cfg.Proc, "meminfo", "MemTotal: invalid kB\nMemAvailable: 0 kB")
	s := c.Collect()
	if s.Memory != nil || len(s.Errors) == 0 {
		t.Fatal(s)
	}
}

func TestMissingSources(t *testing.T) {
	c := fixture(t, "mount,vmstat,cgroup,files,pressure")
	for _, file := range []string{"self/mountinfo", "vmstat", "self/cgroup", "sys/fs/file-nr"} {
		if err := os.Remove(filepath.Join(c.cfg.Proc, file)); err != nil {
			t.Fatal(err)
		}
	}
	put(t, c.cfg.Proc, "pressure/io", "some avg10=NaN avg60=0 avg300=1 total=2")
	s := c.Collect()
	if len(s.Errors) != 5 || s.Pressure["io"].Error == "" {
		t.Fatal(s.Errors)
	}
}

func TestDetailRespectsSections(t *testing.T) {
	c := fixture(t, "cpu")
	c.cfg.Detail = true
	if s := c.Collect(); s.CPU == nil || s.Mounts != nil || s.Memory != nil {
		t.Fatal(s)
	}
}

func TestClockTicks(t *testing.T) {
	var buf bytes.Buffer
	for _, word := range []int{3, 5, 17, 250, 0, 0} {
		if strconv.IntSize == 64 {
			binary.Write(&buf, binary.NativeEndian, uint64(word))
		} else {
			binary.Write(&buf, binary.NativeEndian, uint32(word))
		}
	}
	ticks, err := clockTicks(buf.Bytes())
	if err != nil || ticks != 250 {
		t.Fatal(ticks, err)
	}
	if _, err := clockTicks([]byte{1}); err == nil {
		t.Fatal("truncated auxv")
	}
}

func TestInvalidOptions(t *testing.T) {
	c := fixture(t, "all").cfg
	if err := validate(c); err != nil {
		t.Fatal(err)
	}
	for _, change := range []func(*Config){
		func(x *Config) { x.Threshold = math.NaN() },
		func(x *Config) { x.Limits = map[string]float64{"cpu": 101} },
		func(x *Config) { x.Sections = "cpu,typo" },
		func(x *Config) { x.Sections = "cpu"; x.PID = 42 },
		func(x *Config) { x.Count = 2; x.Format = "json" },
		func(x *Config) { x.Interval = 0 },
		func(x *Config) { x.Top = -1 },
	} {
		x := c
		change(&x)
		if validate(x) == nil {
			t.Fatal(x)
		}
	}
}

type lateFailure struct{ writes int }

func (w *lateFailure) Write(data []byte) (int, error) {
	w.writes++
	if w.writes > 1 {
		return 0, io.ErrShortWrite
	}
	return len(data), nil
}

func TestOutput(t *testing.T) {
	c := fixture(t, "all")
	c.cfg.Detail = true
	s := c.Collect()
	var output bytes.Buffer
	if err := render(&output, s, c.cfg); err != nil || !strings.Contains(output.String(), "n/a") {
		t.Fatal(err, output.String())
	}
	s.Errors = []string{strings.Repeat("x", 9000)}
	if err := render(&lateFailure{}, s, c.cfg); err == nil {
		t.Fatal("late write failure lost")
	}
	for _, format := range []string{"json", "jsonl"} {
		output.Reset()
		c.cfg.Format = format
		if err := render(&output, s, c.cfg); err != nil || !json.Valid(output.Bytes()) {
			t.Fatal(err)
		}
		if format == "jsonl" && strings.Count(output.String(), "\n") != 1 {
			t.Fatal("multiline JSONL")
		}
	}
}

func TestRun(t *testing.T) {
	c := fixture(t, "cpu").cfg
	c.Output = filepath.Join(c.Proc, "report.jsonl")
	c.Count = 2
	c.Interval = time.Millisecond
	c.Format = "jsonl"
	if err := run(c); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(c.Output)
	if err != nil || len(splitLines(string(data))) != 2 {
		t.Fatal(err)
	}
}
