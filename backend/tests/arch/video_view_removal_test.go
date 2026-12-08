package arch_test

// The snapshot edition retains the native HTTP registration and DTOs.
func videoViewBindings() []string {
	return []string{
		"asset_uses.go", "author_feed.go", "index_maintenance.go", "index_ports.go",
		"index_preparation.go", "index_storage.go", "repair_intents.go", "repair_maintenance.go",
		"repair_worker.go", "retention.go", "setup.go", "store.go", "views.go", "passive.go",
		"internal/maintenance",
	}
}
