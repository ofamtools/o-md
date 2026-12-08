package documents

import "errors"

func joinRollback(err, rollback error) error { return errors.Join(err, rollback) }

func Published(err error) bool {
	var published interface{ Published() bool }
	return errors.As(err, &published) && published.Published()
}
