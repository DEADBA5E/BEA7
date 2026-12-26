package sysmem

import (
	"bufio"
	"bytes"
	"os"
	"strconv"
	"strings"
)

// ! Available is the memory the system could give this process without swapping, in bytes, or 0 when
// ! unknown: MemAvailable, or less when a cgroup limits the process to less.
func Available() uint64 {
	avail := meminfo("MemAvailable")
	if limit, ok := cgroupFree(); ok && (avail == 0 || limit < avail) {
		return limit
	}
	return avail
}

func meminfo(key string) uint64 {
	f, err := os.Open("/proc/meminfo")
	if err != nil {
		return 0
	}
	defer f.Close()
	s := bufio.NewScanner(f)
	for s.Scan() {
		name, rest, ok := strings.Cut(s.Text(), ":")
		if !ok || name != key {
			continue
		}
		kb, err := strconv.ParseUint(strings.TrimSuffix(strings.TrimSpace(rest), " kB"), 10, 64)
		if err != nil {
			return 0
		}
		return kb << 10
	}
	return 0
}

func cgroupFree() (uint64, bool) {
	limit, ok := cgroupValue("memory.max")
	if !ok {
		return 0, false
	}
	used, _ := cgroupValue("memory.current")
	return limit - min(used, limit), true
}

func cgroupValue(name string) (uint64, bool) {
	data, err := os.ReadFile("/sys/fs/cgroup/" + name)
	if err != nil {
		return 0, false
	}
	v, err := strconv.ParseUint(string(bytes.TrimSpace(data)), 10, 64)
	return v, err == nil
}
