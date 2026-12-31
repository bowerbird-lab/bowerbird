//go:build windows

package core

import (
	"os"
	"os/exec"
	"syscall"
)

// Windows directory symlinks require Developer Mode or administrator privileges;
// fall back to an NTFS directory junction, which works for standard users.
func linkSkillDir(targetDir, linkDir string) error {
	if err := os.Symlink(targetDir, linkDir); err == nil {
		return nil
	}
	cmd := exec.Command("cmd.exe", "/c", "mklink", "/J", linkDir, targetDir)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	if _, err := cmd.CombinedOutput(); err == nil {
		return nil
	} else {
		return err
	}
}

func isDirectoryLink(info os.FileInfo) bool {
	return info != nil && (info.Mode()&os.ModeSymlink != 0 || info.Mode()&os.ModeIrregular != 0)
}
