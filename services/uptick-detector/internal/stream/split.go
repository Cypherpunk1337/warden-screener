package stream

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

func splitBatches(symbols []string, batchSize int) [][]string {
	var batches [][]string
	for i := 0; i < len(symbols); i += batchSize {
		end := i + batchSize
		if end > len(symbols) {
			end = len(symbols)
		}
		batches = append(batches, symbols[i:end])
	}
	return batches
}
