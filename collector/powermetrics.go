package collector

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"sync"
	"time"

	"batteye/model"

	"howett.net/plist"
)

// PowermetricsCollector satisfies the Collector interface by spawning
// a powermetrics subprocess and parsing its plist output.
type PowermetricsCollector struct {
	battery BatteryInfoProvider

	mu      sync.Mutex
	running bool
	cmd     *exec.Cmd
	cancel  context.CancelFunc
}

// NewPowermetricsCollector creates a collector that uses the given
// BatteryInfoProvider to fill battery data in each sample.
func NewPowermetricsCollector(battery BatteryInfoProvider) *PowermetricsCollector {
	return &PowermetricsCollector{battery: battery}
}

func (c *PowermetricsCollector) Start(ctx context.Context, req StartRequest) (SampleStream, ErrorStream, error) {
	c.mu.Lock()
	if c.running {
		c.mu.Unlock()
		return nil, nil, ErrCollectorRunning
	}
	c.mu.Unlock()

	if os.Getuid() != 0 {
		return nil, nil, ErrPrivilegeRequired
	}

	c.mu.Lock()
	c.running = true
	c.mu.Unlock()

	intervalMS := int(req.Interval.Milliseconds())
	if intervalMS < 100 {
		intervalMS = 100
	}

	runCtx, cancel := context.WithCancel(ctx)
	c.mu.Lock()
	c.cancel = cancel
	c.mu.Unlock()

	cmd := exec.CommandContext(runCtx, "powermetrics",
		"--samplers", "cpu_power,tasks",
		"-i", fmt.Sprintf("%d", intervalMS),
		"-f", "plist",
	)
	c.mu.Lock()
	c.cmd = cmd
	c.mu.Unlock()

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		cancel()
		c.mu.Lock()
		c.running = false
		c.mu.Unlock()
		return nil, nil, fmt.Errorf("stdout pipe: %w", err)
	}

	if err := cmd.Start(); err != nil {
		cancel()
		c.mu.Lock()
		c.running = false
		c.mu.Unlock()
		return nil, nil, fmt.Errorf("start powermetrics: %w", err)
	}

	samples := make(chan model.Sample, 4)
	errs := make(chan error, 4)

	go c.readLoop(runCtx, stdout, samples, errs)

	return samples, errs, nil
}

func (c *PowermetricsCollector) Stop(_ context.Context) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if !c.running {
		return ErrCollectorStopped
	}
	c.running = false

	if c.cancel != nil {
		c.cancel()
	}
	return nil
}

// readLoop reads plist documents from the powermetrics stdout stream.
// readLoop reads plist documents from the powermetrics stdout stream.
// Documents are separated by \n\x00 between </plist> and <?xml.
func (c *PowermetricsCollector) readLoop(ctx context.Context, r io.Reader, samples chan<- model.Sample, errs chan<- error) {
	defer close(samples)
	defer close(errs)

	const endMarker = "</plist>"

	var buf []byte
	readBuf := make([]byte, 256*1024)

	for {
		if ctx.Err() != nil {
			return
		}

		n, err := r.Read(readBuf)
		if n > 0 {
			buf = append(buf, readBuf[:n]...)

			// Extract complete plist documents delimited by </plist>.
			for {
				idx := bytes.Index(buf, []byte(endMarker))
				if idx < 0 {
					break
				}
				docEnd := idx + len(endMarker)

				// Copy the document to avoid slice aliasing issues.
				doc := make([]byte, docEnd)
				copy(doc, buf[:docEnd])

				// Advance past </plist> and any \n \x00 between documents.
				buf = buf[docEnd:]
				for len(buf) > 0 && (buf[0] == '\n' || buf[0] == '\r' || buf[0] == 0) {
					buf = buf[1:]
				}

				// Compact: if buf is a large reslice, reallocate to free old memory.
				if cap(buf) > 2*1024*1024 && len(buf) < cap(buf)/4 {
					newBuf := make([]byte, len(buf))
					copy(newBuf, buf)
					buf = newBuf
				}

				c.processPlistDoc(ctx, doc, samples, errs)
			}
		}

		if err != nil {
			return
		}
	}
}

func (c *PowermetricsCollector) processPlistDoc(ctx context.Context, doc []byte, samples chan<- model.Sample, errs chan<- error) {
	// Trim any leading NUL bytes or whitespace that leaked from inter-document boundaries.
	for len(doc) > 0 && (doc[0] == 0 || doc[0] == '\n' || doc[0] == '\r') {
		doc = doc[1:]
	}
	if len(doc) == 0 {
		return
	}

	power, procs, parseErr := parsePowermetricsPlist(doc)
	if parseErr != nil {
		select {
		case errs <- fmt.Errorf("parse plist: %w", parseErr):
		case <-ctx.Done():
		}
		return
	}

	s := model.Sample{
		Timestamp: time.Now(),
		Power:     power,
		Processes: procs,
	}

	if c.battery != nil {
		bh, bhErr := c.battery.ReadHealth(ctx)
		if bhErr != nil {
			select {
			case errs <- fmt.Errorf("battery: %w", bhErr):
			case <-ctx.Done():
			}
		} else {
			s.Battery = model.BatterySample{
				CurrentPercent:  bh.CurrentPercent,
				VoltageMV:       bh.VoltageMV,
				AmperageMA:      bh.AmperageMA,
				WattsDrain:      bh.WattsDrain,
				TemperatureC:    bh.TemperatureC,
				CycleCount:      bh.CycleCount,
				HealthPct:       bh.HealthPct,
				DesignCapacity:  bh.DesignCapacity,
				NominalCapacity: bh.NominalCapacity,
				IsCharging:      bh.IsCharging,
			}
		}
	}

	select {
	case samples <- s:
	case <-ctx.Done():
	}
}

// ---------------------------------------------------------------------------
// Plist structure — matches real powermetrics -f plist output on Apple Silicon
// ---------------------------------------------------------------------------

// ---------------------------------------------------------------------------
// Plist structure — verified against real powermetrics output on M1 Pro
// ---------------------------------------------------------------------------
//
// Real output structure (from /tmp/pm_raw.plist):
//   processor.cpu_energy: integer (mJ)
//   processor.cpu_power: real (mW, already a rate)
//   processor.gpu_energy: integer (mJ)
//   processor.gpu_power: real (mW)
//   processor.combined_power: real (mW)
//   processor.clusters[]: name ("E-Cluster", "P0-Cluster"), no per-cluster power
//   tasks[]: pid, name, cputime_ms_per_s, idle_wakeups
//   tasks[].coalition: ONLY present with --show-process-coalition flag

type pmPlist struct {
	Processor *pmProcessor `plist:"processor"`
	Tasks     []pmTask     `plist:"tasks"`
}

type pmProcessor struct {
	CPUPower      float64     `plist:"cpu_power"`
	GPUPower      float64     `plist:"gpu_power"`
	ANEPower      float64     `plist:"ane_power"`
	CombinedPower float64     `plist:"combined_power"`
	Clusters      []pmCluster `plist:"clusters"`
}

type pmCluster struct {
	Name string `plist:"name"`
}

type pmTask struct {
	PID         int     `plist:"pid"`
	Name        string  `plist:"name"`
	Coalition   string  `plist:"coalition"`
	CPUTimeMS   float64 `plist:"cputime_ms_per_s"`
	IdleWakeups int     `plist:"idle_wakeups"`
}

// parsePowermetricsPlist parses a single plist document from powermetrics.
// Power values (cpu_power, gpu_power, combined_power) are in mW. Convert to W.
func parsePowermetricsPlist(data []byte) (model.PowerSample, []model.ProcessSample, error) {
	var raw pmPlist
	if _, err := plist.Unmarshal(data, &raw); err != nil {
		return model.PowerSample{}, nil, fmt.Errorf("unmarshal plist: %w", err)
	}

	var power model.PowerSample

	if raw.Processor != nil {
		power.PackageW = raw.Processor.CombinedPower / 1000.0
		power.CPUW = raw.Processor.CPUPower / 1000.0
		power.GPUW = raw.Processor.GPUPower / 1000.0
		// Cluster-level power breakdown not available in plist;
		// approximate from CPU/GPU ratio if needed.
	}

	procs := make([]model.ProcessSample, 0, len(raw.Tasks))
	for _, t := range raw.Tasks {
		// Skip DEAD_TASKS pseudo-entry
		if t.PID < 0 {
			continue
		}
		coalition := t.Coalition
		if coalition == "" {
			coalition = t.Name
		}
		procs = append(procs, model.ProcessSample{
			PID:         t.PID,
			Name:        t.Name,
			Coalition:   coalition,
			CPUPercent:  t.CPUTimeMS / 10.0,
			CPUTimeMS:   t.CPUTimeMS,
			IdleWakeups: t.IdleWakeups,
		})
	}

	return power, procs, nil
}
