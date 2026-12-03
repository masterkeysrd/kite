package flight

// Route represents a target screen or view to navigate to.
// Concrete route configurations are user-defined structs.
type Route any

// Navigator defines the operations to manipulate and inspect the navigation history stack.
type Navigator interface {
	// Push pushes a new route onto the stack.
	Push(r Route)
	// Pop pops the current route from the stack, returning to the previous one.
	Pop()
	// PopToTop pops all routes above the initial root route.
	PopToTop()
	// CanPop reports whether there is a previous route on the stack to pop to.
	CanPop() bool
	// Current returns the top-most route on the stack, or nil if the stack is empty.
	Current() Route
	// Depth returns the number of routes currently on the stack.
	Depth() int
	// Replace replaces the current top route with a new one.
	Replace(r Route)
	// Reset clears the stack and sets the given route as the only entry.
	Reset(r Route)
}
