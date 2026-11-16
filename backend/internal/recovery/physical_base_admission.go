package recovery

import (
	"context"
	"fmt"
	"os"
	"syscall"
)

func physicalBaseStagingLocation(directory string, s PhysicalBaseSource) error {
	if directory == s.Origin.Directory {
		return fmt.Errorf("physical base staging cannot be the original source directory")
	}
	dir, err := physicalDirectory(directory)
	if err != nil {
		return err
	}
	defer dir.Close()
	info, err := dir.Stat()
	if err != nil {
		return err
	}
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok || (uint64(st.Dev) == s.SourceDirectory.Device && st.Ino == s.SourceDirectory.Inode) {
		return fmt.Errorf("physical base staging aliases original source inode")
	}
	if original, err := os.Stat(s.Origin.Directory); err == nil && os.SameFile(original, info) {
		return fmt.Errorf("physical base staging aliases original source path")
	} else if err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("physical base source path identity unavailable")
	}
	return nil
}

// CheckPhysicalBaseSource rechecks declared source files before independent
// sealing. It does not authenticate an unsigned source or prove that capture
// ran. Already signed consumers must use CheckPhysicalBase instead.
func CheckPhysicalBaseSource(ctx context.Context, directory, bin string, s PhysicalBaseSource) error {
	if err := s.Validate(); err != nil {
		return err
	}
	return verifyPhysicalBaseFiles(ctx, directory, bin, s)
}
