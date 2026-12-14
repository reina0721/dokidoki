//go:build !unix

package topology

func diskUsageStats(_ string) (usedPct float64, freeBytes int64) {
	return 0, 0
}
