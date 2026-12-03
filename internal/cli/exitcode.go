package cli

import "errors"

const (
	ExitCodeFindings = 2
)

type ExitError struct {
	Code    int
	Message string
}

func (e *ExitError) Error() string { return e.Message }

func ExitCode(err error) int {
	if err == nil {
		return 0
	}

	if exitErr, ok := errors.AsType[*ExitError](err); ok {
		return exitErr.Code
	}

	return 1
}
