package collector

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"regexp"
	"strconv"
	"time"
)

// PmsetAssertions implements AssertionProbe by running pmset -g assertions
// and parsing the output.
type PmsetAssertions struct{}

// NewPmset creates a pmset-backed AssertionProbe.
func NewPmset() *PmsetAssertions {
	return &PmsetAssertions{}
}

func (p *PmsetAssertions) ReadAssertions(ctx context.Context) ([]SleepAssertion, error) {
	out, err := exec.CommandContext(ctx, "pmset", "-g", "assertions").Output()
	if err != nil {
		return nil, fmt.Errorf("pmset: %w", err)
	}
	return parseAssertions(out)
}

// assertionRe matches the real pmset -g assertions format:
//   pid 330(powerd): [0x00ec1be600018c1e] 00:34:31 PreventUserIdleSystemSleep named: "..."
// Groups: 1=pid, 2=name, 3=HH, 4=MM, 5=SS, 6=type
var assertionRe = regexp.MustCompile(
	`^\s*pid\s+(\d+)\(([^)]+)\):\s+\[0x[0-9a-f]+\]\s+(\d+):(\d+):(\d+)\s+(\S+)\s+named:`,
)

// parseAssertions parses the text output of `pmset -g assertions`.
func parseAssertions(data []byte) ([]SleepAssertion, error) {
	var result []SleepAssertion
	scanner := bufio.NewScanner(bytes.NewReader(data))
	for scanner.Scan() {
		line := scanner.Text()
		m := assertionRe.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		pid, _ := strconv.Atoi(m[1])
		hours, _ := strconv.Atoi(m[3])
		mins, _ := strconv.Atoi(m[4])
		secs, _ := strconv.Atoi(m[5])
		age := time.Duration(hours)*time.Hour +
			time.Duration(mins)*time.Minute +
			time.Duration(secs)*time.Second
		result = append(result, SleepAssertion{
			PID:  pid,
			Name: m[2],
			Type: m[6],
			Age:  age,
		})
	}
	return result, nil
}
