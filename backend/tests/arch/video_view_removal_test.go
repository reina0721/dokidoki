package arch_test

// The alternate edition keeps the public read HTTP registration. Each removed
// Go file registers an unselected unit in the same Go package.
func removeVideoViewBindings(f *archiveFixture) {
	f.t.Helper()
	for _, file := range []string{
		"asset_uses.go", "index_maintenance.go", "index_ports.go",
		"index_preparation.go", "index_storage.go", "legacy_search.go",
		"management_routes.go", "repair_intents.go", "repair_maintenance.go",
		"repair_worker.go", "retention.go", "setup.go", "store.go", "transfer.go",
	} {
		f.remove("extensions/domains/video/videos/" + file)
	}
}
