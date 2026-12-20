package core

import (
	"fmt"
	"net"
	"strconv"
	"strings"
)

type PortOccupant struct {
	PID     int    `json:"pid,omitempty"`
	Process string `json:"process,omitempty"`
	Command string `json:"command,omitempty"`
	Address string `json:"address,omitempty"`
}

type MCPPortConflictInfo struct {
	Port          int           `json:"port"`
	Available     bool          `json:"available"`
	Error         string        `json:"error,omitempty"`
	Occupant      *PortOccupant `json:"occupant,omitempty"`
	SuggestedPort int           `json:"suggestedPort,omitempty"`
}

func SuggestAvailableMCPPort(preferred int) int {
	if preferred < 1024 || preferred > 65535 {
		preferred = 41596
	}
	for offset := 1; offset <= 100; offset++ {
		candidate := preferred + offset
		if candidate > 65535 {
			candidate = 41596 + (candidate - 65536)
		}
		if candidate < 1024 || candidate == preferred {
			continue
		}
		ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", candidate))
		if err == nil {
			_ = ln.Close()
			return candidate
		}
	}
	if ln, err := net.Listen("tcp", "127.0.0.1:0"); err == nil {
		port := ln.Addr().(*net.TCPAddr).Port
		_ = ln.Close()
		return port
	}
	return preferred + 1
}

func parseLsofPortOutput(output string) *PortOccupant {
	var (
		pid     int
		cmd     string
		address string
	)
	for _, rawLine := range strings.Split(output, "\n") {
		line := strings.TrimSpace(rawLine)
		if len(line) < 2 {
			continue
		}
		switch line[0] {
		case 'p':
			if pid == 0 {
				if parsed, err := strconv.Atoi(line[1:]); err == nil && parsed > 0 {
					pid = parsed
				}
			}
		case 'c':
			if cmd == "" {
				cmd = strings.ReplaceAll(line[1:], `\x20`, " ")
			}
		case 'n':
			if address == "" {
				address = line[1:]
			}
		}
		if pid > 0 && cmd != "" && address != "" {
			break
		}
	}
	if pid == 0 && cmd == "" {
		return nil
	}
	return &PortOccupant{
		PID:     pid,
		Process: cmd,
		Address: address,
	}
}
