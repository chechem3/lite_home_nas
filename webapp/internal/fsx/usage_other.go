//go:build !linux

package fsx

// Usage 查共享目录所在分区的空间。只在 Linux 上实现了（用 statfs）；别的系统上返回“查不了”。
func (s *Store) Usage() Usage { return Usage{} }
