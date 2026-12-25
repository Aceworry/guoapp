package core

import "context"

func nativeNeedsExtraMetadata(drama nativeDrama) bool {
	return false
}

func (engine *nativeEngine) nativeExtraMetadata(ctx context.Context, drama nativeDrama) (nativeDrama, error) {
	return drama, nil
}

func (engine *nativeEngine) nativeMetadata(ctx context.Context, drama nativeDrama) (any, error) {
	return map[string]any{"drama": drama, "warning": ""}, nil
}
