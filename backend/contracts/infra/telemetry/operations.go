package telemetry

// Operations registers a fixed purpose before a release starts recording it.
type Operations interface{ RegisterOperation(string) error }

// Sources identifies selected implementations to a compatibility exporter.
type Sources interface{ SelectSource(string) }

func SelectSource(s Sources, id string) {
	if s != nil {
		s.SelectSource(id)
	}
}
