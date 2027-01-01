package stream

func retainActive(symbols []string, active []string) []string {
	set := make(map[string]struct{}, len(active))
	for _, s := range active {
		set[s] = struct{}{}
	}

	result := make([]string, 0, len(symbols))
	for _, s := range symbols {
		if _, ok := set[s]; ok {
			result = append(result, s)
		}
	}
	return result
}

func mergeSymbols(symbols []string, extra []string) []string {
	seen := make(map[string]struct{}, len(symbols)+len(extra))
	result := make([]string, 0, len(symbols)+len(extra))

	for _, s := range symbols {
		if _, ok := seen[s]; ok {
			continue
		}
		seen[s] = struct{}{}
		result = append(result, s)
	}
	for _, s := range extra {
		if _, ok := seen[s]; ok {
			continue
		}
		seen[s] = struct{}{}
		result = append(result, s)
	}
	return result
}
