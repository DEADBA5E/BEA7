package sysmem

import "golang.org/x/sys/unix"

// ! Available is the memory the system could give this process without swapping, in bytes, or 0 when
// ! unknown. On macOS it is the share of physical memory that kern.memorystatus_level, the figure behind
// ! memory pressure, reports as free.
func Available() uint64 {
	total, err := unix.SysctlUint64("hw.memsize")
	if err != nil {
		return 0
	}
	level, err := unix.SysctlUint32("kern.memorystatus_level")
	if err != nil || level > 100 {
		return 0
	}
	return total / 100 * uint64(level)
}
