package bcdl

const defaultPoolSize = 5

// DefaultPoolSize is the default number of tracks downloaded concurrently.
// Callers that need an isolated setting should use OptionPoolSize or
// WithPoolSize instead of mutating this variable.
var DefaultPoolSize = defaultPoolSize
