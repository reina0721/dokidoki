package indexstate

import "time"

// Reason bounds the diagnostic vocabulary persisted or shown to operators.
func Reason(s string) string {
	switch s {
	case "upstream", "timeout", "canceled", "database", "uncertain":
		return s
	}
	return "unknown"
}
func (cfg Settings) Delay(attempts int) time.Duration {
	d := min(cfg.Backoff, cfg.MaxBackoff)
	for i := 1; i < attempts && d < cfg.MaxBackoff; i++ {
		if d > cfg.MaxBackoff/2 {
			return cfg.MaxBackoff
		}
		d *= 2
	}
	return d
}
