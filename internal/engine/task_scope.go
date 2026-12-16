//go:build !kitestrict

package engine

const checkTasks = false

type taskScope struct{}

func (*taskScope) leave() {}

func (*taskScope) enter() bool { return false }

// AssertInTask has no effect in release builds.
func (*taskScope) AssertInTask() {}
