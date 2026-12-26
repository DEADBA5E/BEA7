package sysmem

import (
	"bufio"
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// ! linuxAvailable is what Available reports on Linux, reading /proc and /sys under root: MemAvailable,
// ! or less when the process's cgroup or one above it leaves it less. Page cache the kernel can drop
// ! (inactive_file) counts as free, as it does in MemAvailable.
func linuxAvailable(root string) uint64 {
	avail := meminfo(root, "MemAvailable")
	if free, ok := cgroupFree(root); ok && (avail == 0 || free < avail) {
		return free
	}
	return avail
}

func meminfo(root, key string) uint64 {
	f, err := os.Open(filepath.Join(root, "proc/meminfo"))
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

type cgroupFiles struct {
	inactive []string
	limit    string
	usage    string
}

var (
	cgroupV1 = cgroupFiles{inactive: []string{"total_inactive_file", "inactive_file"}, limit: "memory.limit_in_bytes", usage: "memory.usage_in_bytes"}
	cgroupV2 = cgroupFiles{inactive: []string{"inactive_file"}, limit: "memory.max", usage: "memory.current"}
)

// ! cgroupFree finds the process's memory cgroup in /proc/self/cgroup: the memory controller's line under
// ! cgroup v1, else the unified "0::" line of cgroup v2.
func cgroupFree(root string) (uint64, bool) {
	data, err := os.ReadFile(filepath.Join(root, "proc/self/cgroup"))
	if err != nil {
		return 0, false
	}
	var v1, v2 string
	for line := range strings.Lines(string(data)) {
		f := strings.SplitN(strings.TrimSpace(line), ":", 3)
		switch {
		case len(f) != 3:
		case f[0] == "0" && f[1] == "":
			v2 = f[2]
		case slices.Contains(strings.Split(f[1], ","), "memory"):
			v1 = f[2]
		}
	}
	mount := filepath.Join(root, "sys/fs/cgroup")
	switch {
	case v1 != "":
		return cgroupWalk(filepath.Join(mount, "memory"), v1, cgroupV1)
	case v2 != "":
		return cgroupWalk(mount, v2, cgroupV2)
	}
	return 0, false
}

// ! cgroupWalk takes the least memory left by the cgroup and each one above it. A container without its
// ! own cgroup namespace sees the host's path, but its cgroup mounted at the root.
func cgroupWalk(mount, path string, files cgroupFiles) (uint64, bool) {
	dir := filepath.Join(mount, path)
	if _, err := os.Stat(dir); err != nil || !strings.HasPrefix(dir, mount) {
		dir = mount
	}
	var free uint64
	var found bool
	for {
		if limit, ok := cgroupValue(dir, files.limit); ok {
			used, _ := cgroupValue(dir, files.usage)
			used -= min(cgroupStat(dir, files.inactive), used)
			if left := limit - min(used, limit); !found || left < free {
				free, found = left, true
			}
		}
		if len(dir) <= len(mount) {
			return free, found
		}
		dir = filepath.Dir(dir)
	}
}

func cgroupValue(dir, name string) (uint64, bool) {
	data, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		return 0, false
	}
	v, err := strconv.ParseUint(string(bytes.TrimSpace(data)), 10, 64)
	return v, err == nil
}

func cgroupStat(dir string, keys []string) uint64 {
	data, err := os.ReadFile(filepath.Join(dir, "memory.stat"))
	if err != nil {
		return 0
	}
	stat := map[string]uint64{}
	for line := range strings.Lines(string(data)) {
		if k, v, ok := strings.Cut(strings.TrimSpace(line), " "); ok {
			if n, err := strconv.ParseUint(v, 10, 64); err == nil {
				stat[k] = n
			}
		}
	}
	for _, k := range keys {
		if n, ok := stat[k]; ok {
			return n
		}
	}
	return 0
}
