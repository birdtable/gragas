package porttest

// Remember keeps v under key in this world and answers what the key held
// before, so a test's helper carries a value from one call to the next with no
// state of its own.
func (w *World) Remember(key string, v any) (was any, held bool) {
	return w.remembered.Swap(key, v)
}
