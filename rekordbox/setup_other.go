//go:build !(darwin && arm64)

package rekordbox

import "context"

func Setup(context.Context, Config) (*Runtime, error) { return nil, ErrUnsupported }
