package server

import (
	"fmt"

	operator "github.com/qualithm/operator-go"
)

// checkLimit refuses a page size the platform would refuse, before any
// request: 0 leaves the size to the server, otherwise 1 to
// [operator.WalkLimit].
func checkLimit(limit int) error {
	if limit < 0 || limit > operator.WalkLimit {
		return fmt.Errorf("limit %d is out of range: pass 1 to %d, or 0 for the server default", limit, operator.WalkLimit)
	}
	return nil
}
