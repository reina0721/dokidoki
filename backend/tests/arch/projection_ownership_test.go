package arch_test

// Direct physical access always belongs to the business leaf. Both its binder
// and its private storage implementation may use that collection. A consumer
// of another leaf's records must receive an explicit owner-provided port.
func claimPhysicalCollection(owners map[string]ownershipUse, name, registration, file string) string {
	// The deployed Mongo counter stores per-domain sequence keys in one collection.
	if name == "sequence-values" {
		return ""
	}
	owner := leaf(registration)
	if old, exists := owners[name]; exists && old.Owner != owner {
		return "use the collection owner's narrow projection or write port; other owner " + old.Owner + " at " + old.File
	}
	owners[name] = ownershipUse{owner, file}
	return ""
}
