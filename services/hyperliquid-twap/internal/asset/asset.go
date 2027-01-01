package asset

import (
	"context"
	"fmt"

	"warden/services/hyperliquid-twap/internal/hl"
)

type Maps struct {
	Display map[int]string
	Match   map[int]string
}

func (m *Maps) DisplayName(a int) string {
	if m == nil {
		return fmt.Sprintf("asset:%d", a)
	}
	if name, ok := m.Display[a]; ok {
		return name
	}
	return fmt.Sprintf("asset:%d", a)
}

func (m *Maps) MatchName(a int) (string, bool) {
	if m == nil {
		return "", false
	}
	name, ok := m.Match[a]
	return name, ok
}

func (m *Maps) Has(a int) bool {
	if m == nil {
		return false
	}
	_, ok := m.Display[a]
	return ok
}

type Loader struct {
	hlClient *hl.Client
}

func NewLoader(hlClient *hl.Client) *Loader {
	return &Loader{hlClient: hlClient}
}

func (l *Loader) Load(ctx context.Context) (*Maps, error) {
	perp, err := l.hlClient.FetchPerpMeta(ctx)
	if err != nil {
		return nil, fmt.Errorf("perp meta: %w", err)
	}

	maps := &Maps{
		Display: make(map[int]string, len(perp.Universe)),
		Match:   make(map[int]string, len(perp.Universe)),
	}

	for i, a := range perp.Universe {
		maps.Display[i] = a.Name
		maps.Match[i] = a.Name
	}

	return maps, nil
}
