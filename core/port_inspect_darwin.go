//go:build darwin

package core

import (
	"context"
	"fmt"
	"os/exec"
	"path/filepath"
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

	out, err := exec.CommandContext(ctx, "lsof", "-nP", fmt.Sprintf("-iTCP:%d", port), "-sTCP:LISTEN", "-Fpcn").Output()
	if err != nil && len(out) == 0 {
		return nil
	}
	occ := parseLsofPortOutput(string(out))
	if occ == nil {
		return nil
	}
	if occ.PID > 0 {
		if commOut, commErr := exec.CommandContext(ctx, "ps", "-p", strconv.Itoa(occ.PID), "-o", "comm=").Output(); commErr == nil {
			fullPath := strings.TrimSpace(string(commOut))
			if fullPath != "" {
				occ.Command = fullPath
				if base := filepath.Base(fullPath); base != "" && base != "." && base != string(filepath.Separator) {
					occ.Process = base
				}
			}
		}
	}
	return occ
}
