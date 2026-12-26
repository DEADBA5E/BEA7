//go:build !darwin && !linux

package sysmem

func Available() uint64 { return 0 }
