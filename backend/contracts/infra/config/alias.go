package config

// Alias preserves the spelling that supplied a value, including an explicitly
// empty one. Identical dual declarations use the canonical spelling.
func Alias(s Section, canonical, legacy string) (value, field string, err error) {
	current, hasCurrent := s.Lookup(canonical)
	old, hasOld := s.Lookup(legacy)
	if hasCurrent {
		if hasOld && current != old {
			return "", canonical, InvalidField(s, canonical)
		}
		return current, canonical, nil
	}
	if hasOld {
		return old, legacy, nil
	}
	return "", canonical, nil
}
