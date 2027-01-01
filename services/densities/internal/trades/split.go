package trades

func splitBatches(symbols []string, batchSize int) [][]string {
	if batchSize <= 0 {
		batchSize = len(symbols)
	}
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
