package interest

// MutationScope verifies that a listener change runs on the owning loop.
type MutationScope func()

func (s *MutationScope) bind(verify func()) { *s = verify }

// BindOwner installs the mutation scope before the target is published.
func BindOwner(target interface{ bind(func()) }, verify func()) {
	target.bind(verify)
}
