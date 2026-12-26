package sdk

import "errors"

// ErrNotRun is what a Service that only records commands returns for a call whose
// result it cannot make up.
var ErrNotRun = errors.New("terraform was not run: this session only records commands")
