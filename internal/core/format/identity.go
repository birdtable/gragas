package format

func intOf(v any) int {
	if n, ok := v.(int64); ok {
		return int(n)
	}
	return 0
}
