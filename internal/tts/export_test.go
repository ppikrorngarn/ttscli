package tts

// registerForTest adds spec to the registry for the duration of a test and
// returns a function that removes it again.
func registerForTest(spec Spec) func() {
	registry[spec.Name] = spec
	return func() { delete(registry, spec.Name) }
}

// setPlannedForTest replaces the planned-provider list for the duration of a
// test and returns a function that restores it.
func setPlannedForTest(names []string) func() {
	saved := plannedProviders
	plannedProviders = names
	return func() { plannedProviders = saved }
}

// clearDefaultsForTest unmarks every provider's Default flag for the duration
// of a test and returns a function that restores the previous flags.
func clearDefaultsForTest() func() {
	saved := make(map[string]bool, len(registry))
	for name, spec := range registry {
		saved[name] = spec.Default
		spec.Default = false
		registry[name] = spec
	}
	return func() {
		for name, def := range saved {
			spec := registry[name]
			spec.Default = def
			registry[name] = spec
		}
	}
}
