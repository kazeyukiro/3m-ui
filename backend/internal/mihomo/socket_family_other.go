//go:build !linux

package mihomo

import (
	"context"
	"fmt"
)

func ipv6OnlySockets(context.Context, byte) (map[uint32]bool, error) {
	return nil, fmt.Errorf("socket diagnostics unavailable")
}

func localIPv6Only(uint32, uint64) (bool, bool) { return false, false }
