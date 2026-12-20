//go:build !darwin && !windows

package core

import (
	"context"
	"fmt"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var ssUsersPattern = regexp.MustCompile(`users:\(\("([^"]+)",pid=(\d+)`)

func inspectPortOccupant(port int) *PortOccupant {
	if port < 1 || port > 65535 {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	if out, err := exec.CommandContext(ctx, "lsof", "-nP", fmt.Sprintf("-iTCP:%d", port), "-sTCP:LISTEN", "-Fpcn").Output(); err == nil || len(out) > 0 {
		if occ := parseLsofPortOutput(string(out)); occ != nil {
			if occ.PID > 0 {
				if commOut, commErr := exec.CommandContext(ctx, "ps", "-p", strconv.Itoa(occ.PID), "-o", "comm=").Output(); commErr == nil {
					if full := strings.TrimSpace(string(commOut)); full != "" {
						occ.Command = full
						if base := filepath.Base(full); base != "" && base != "." {
							occ.Process = base
						}
					}
				}
			}
			return occ
		}
	}

	if out, err := exec.CommandContext(ctx, "ss", "-ltnp", fmt.Sprintf("sport = :%d", port)).Output(); err == nil && len(out) > 0 {
		if m := ssUsersPattern.FindStringSubmatch(string(out)); len(m) == 3 {
			pid, _ := strconv.Atoi(m[2])
			return &PortOccupant{
				PID:     pid,
				Process: m[1],
				Address: fmt.Sprintf("127.0.0.1:%d", port),
			}
		}
	}
	return nil
}
