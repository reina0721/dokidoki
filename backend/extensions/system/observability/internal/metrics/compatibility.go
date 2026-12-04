package metrics

import "github.com/reina0721/dokidoki/backend/contracts/infra/telemetry"

// Only emit vendor-labelled v1 series for the implementation that produced them.
type previousName struct{ source, label string }

func v1DependencyLabels() map[string]previousName {
	return map[string]previousName{
		"image.sign":   {"integrations.image-upload.sign", "cfimages"},
		"video.upload": {"integrations.video-upload.reserve", "cfstream"},
		"video.index":  {"integrations.video-search.index", "elasticvideo"},
		"secret.read":  {"integrations.secret-reader.read", "awssecrets"},
		"mail.deliver": {"integrations.mail-delivery.send", "smtp"},
	}
}
func v1SignalLabels() map[string]previousName {
	return map[string]previousName{
		"storage.command":      {"system.mongo.pool", "mongo.command"},
		"storage.pool.acquire": {"system.mongo.pool", "mongo.pool"},
		"storage.transaction":  {"system.mongo.pool", "mongo.transaction"},
		"mail.deliver":         {"integrations.mail-delivery.send", "smtp.send"},
		"credential.password":  {"domains.accounts.passwords", "bcrypt.work"},
	}

}

func (m *Registry) SelectSource(id string) {
	for _, names := range []map[string]previousName{m.dependenciesV1, m.signalsV1} {
		for _, source := range names {
			if source.source == id {
				m.labelsMu.Lock()
				m.sources[id] = true
				m.labelsMu.Unlock()
				return
			}
		}
	}
}
func (m *Registry) selected(id string) bool {
	m.labelsMu.RLock()
	defer m.labelsMu.RUnlock()
	return m.sources[id]
}
func (m *Registry) previousSample(s telemetry.Sample) (telemetry.Sample, bool) {
	if s.Signal == "dependency.gate" {
		if name, known := m.dependenciesV1[s.Operation]; known {
			if !m.selected(name.source) {
				return s, false
			}
			s.Operation = name.label
		}
	} else if s.Signal == "input.work" && s.Operation == "query_pattern" {
		if !m.selected("system.mongo.pool") {
			return s, false
		}
		s.Operation = "mongo_regex"
	} else if name, known := m.signalsV1[s.Signal]; known {
		if !m.selected(name.source) {
			return s, false
		}
		s.Signal = name.label
	}
	return s, true
}
func (m *Registry) previousActive(signal string) (string, bool) {
	if signal == "storage.pool.acquire" {
		return "mongo.checkout", m.selected("system.mongo.pool")
	}
	if signal == "credential.password" {
		return "bcrypt.work", m.selected("domains.accounts.passwords")
	}
	return signal, true
}
func (m *Registry) TraceName(signal string) string {
	if v, ok := m.signalsV1[signal]; ok && m.selected(v.source) {
		return v.label
	}
	return signal
}
