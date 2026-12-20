//go:build windows

package core

import (
	"context"
	"encoding/csv"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

func inspectPortOccupant(port int) *PortOccupant {
	if port < 1 || port > 65535 {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	out, err := exec.CommandContext(ctx, "netstat", "-ano", "-p", "tcp").Output()
	if err != nil && len(out) == 0 {
		return nil
	}
	suffix := fmt.Sprintf(":%d", port)
	var (
		pid     int
		address string
	)
	for _, rawLine := range strings.Split(string(out), "\n") {
		fields := strings.Fields(rawLine)
		if len(fields) < 5 {
			continue
		}
		if !strings.EqualFold(fields[0], "TCP") || !strings.EqualFold(fields[3], "LISTENING") {
			continue
		}
		if !strings.HasSuffix(fields[1], suffix) {
			continue
		}
		if p, convErr := strconv.Atoi(fields[4]); convErr == nil && p > 0 {
			pid = p
			address = fields[1]
			break
		}
	}
	if pid == 0 {
		return nil
	}
	occ := &PortOccupant{
		PID:     pid,
		Address: address,
	}
	if taskOut, taskErr := exec.CommandContext(ctx, "tasklist", "/FI", fmt.Sprintf("PID eq %d", pid), "/FO", "CSV", "/NH").Output(); taskErr == nil {
		rec, csvErr := csv.NewReader(strings.NewReader(strings.TrimSpace(string(taskOut)))).Read()
		if csvErr == nil && len(rec) > 0 && !strings.HasPrefix(rec[0], "INFO:") {
			occ.Process = strings.TrimSpace(rec[0])
		}
	}
	return occ
}
