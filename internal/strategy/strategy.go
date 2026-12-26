package strategy

import (
	"fmt"
	"net"
	"slices"
	"time"
)

func (c *Config) ApplyDefaults() {
	if c.Type == "" {
		c.Type = "frag"
	}
	if c.Frag.Min <= 0 {
		c.Frag.Min = 1
	}
	if c.Frag.Max < c.Frag.Min {
		c.Frag.Max = c.Frag.Min
	}
	if c.Frag.DelayMS <= 0 {
		c.Frag.DelayMS = 2
	}
	if c.Frag.Budget <= 0 {
		c.Frag.Budget = 1024
	}
	if len(c.Split.Positions) == 0 {
		c.Split.Positions = []int{2}
	}
	if c.Split.DelayMS < 0 {
		c.Split.DelayMS = 0
	}
	if c.SNIFrag.DelayMS < 0 {
		c.SNIFrag.DelayMS = 0
	}
	if c.SNIFrag.FallbackPos < 0 {
		c.SNIFrag.FallbackPos = 0
	}
}

// NoopStrategy passes the connection through unchanged.
type NoopStrategy struct{}

func (NoopStrategy) Apply(c net.Conn) net.Conn { return c }

// Build creates a Strategy from cfg.
func Build(cfg Config) (Strategy, error) {
	return buildByType(cfg.Type, cfg, false)
}

func buildByType(typ string, cfg Config, inChain bool) (Strategy, error) {
	switch typ {
	case "none":
		return NoopStrategy{}, nil
	case "frag":
		return FragStrategy{
			Min:    cfg.Frag.Min,
			Max:    cfg.Frag.Max,
			Delay:  time.Duration(cfg.Frag.DelayMS) * time.Millisecond,
			Budget: cfg.Frag.Budget,
		}, nil
	case "split":
		positions := normalizePositions(cfg.Split.Positions)
		if len(positions) == 0 {
			return nil, fmt.Errorf("split strategy requires at least one positive position")
		}
		return SplitStrategy{
			Positions: positions,
			Delay:     time.Duration(cfg.Split.DelayMS) * time.Millisecond,
		}, nil
	case "snifrag":
		return SNIFragStrategy{
			Delay:       time.Duration(cfg.SNIFrag.DelayMS) * time.Millisecond,
			FallbackPos: cfg.SNIFrag.FallbackPos,
		}, nil
	case "chain":
		if inChain {
			return nil, fmt.Errorf("nested chain strategy is not supported")
		}
		if len(cfg.Chain) == 0 {
			return nil, fmt.Errorf("chain strategy requires at least one entry")
		}
		strategies := make([]Strategy, 0, len(cfg.Chain))
		for _, name := range cfg.Chain {
			s, err := buildByType(name, cfg, true)
			if err != nil {
				return nil, fmt.Errorf("chain[%q]: %w", name, err)
			}
			strategies = append(strategies, s)
		}
		return ChainStrategy{Strategies: strategies}, nil
	default:
		return nil, fmt.Errorf("unknown strategy %q (supported: none, frag, split, snifrag, chain)", typ)
	}
}

func normalizePositions(raw []int) []int {
	if len(raw) == 0 {
		return nil
	}
	out := make([]int, 0, len(raw))
	for _, p := range raw {
		if p > 0 {
			out = append(out, p)
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}
