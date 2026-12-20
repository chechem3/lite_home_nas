//go:build linux

package fsx

import "syscall"

// Usage 查共享目录所在分区的空间。
func (s *Store) Usage() Usage {
	var st syscall.Statfs_t
	if err := syscall.Statfs(s.root, &st); err != nil {
		return Usage{}
	}
	blockSize := uint64(st.Bsize)
	return Usage{
		Available: true,
		Total:     blockSize * st.Blocks,
		Used:      blockSize * (st.Blocks - st.Bfree),
		Free:      blockSize * st.Bavail,
	}
}
