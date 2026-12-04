package migrations

import "context"

// DetectSoftApplied exposes detectSoftApplied to the external test package,
// which ports the tests of Django's MigrationExecutor.detect_soft_applied.
func (x *Executor) DetectSoftApplied(ctx context.Context, state *ProjectState, m *Migration) (bool, error) {
	return x.detectSoftApplied(ctx, state, m)
}
