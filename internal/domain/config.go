package domain

import "maps"

// Equal reports whether two immutable model config snapshots are identical.
// Struct equality cannot be used directly because Options is a map.
func (c ModelConfig) Equal(other ModelConfig) bool {
	return c.Provider == other.Provider &&
		c.Model == other.Model &&
		c.Temperature == other.Temperature &&
		c.MaxTokens == other.MaxTokens &&
		c.SystemPrompt == other.SystemPrompt &&
		c.Version == other.Version &&
		maps.Equal(c.Options, other.Options)
}
