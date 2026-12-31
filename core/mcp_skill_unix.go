//go:build !windows

package core

import (
	"os"
)

func linkSkillDir(targetDir, linkDir string) error {
	return os.Symlink(targetDir, linkDir)
}

func isDirectoryLink(info os.FileInfo) bool {
	return info != nil && info.Mode()&os.ModeSymlink != 0
}
