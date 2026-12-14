//go:build unix

package topology

import "syscall"

func diskUsageStats(dir string) (usedPct float64, freeBytes int64) {
	if dir == "" {
		return 0, 0
	}
	var st syscall.Statfs_t
	if err := syscall.Statfs(dir, &st); err != nil || st.Blocks == 0 {
		return 0, 0
	}
	total := float64(st.Blocks) * float64(st.Bsize)
	avail := float64(st.Bavail) * float64(st.Bsize)
	if total <= 0 {
		return 0, 0
	}
	pct := ((total - avail) / total) * 100.0
	if pct < 0 {
		pct = 0
	} else if pct > 100 {
		pct = 100
	}
	return float64(int(pct*100)) / 100.0, int64(avail)
}
