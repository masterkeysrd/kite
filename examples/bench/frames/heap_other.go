//go:build !unix

package frames

func (r *Recorder) serveHeap() (stop func(), ok bool) { return nil, false }
