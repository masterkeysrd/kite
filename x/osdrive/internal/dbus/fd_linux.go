package dbus

import (
	"errors"
	"io"
	"net"
	"os"
	"syscall"
)

// unixFDReader reads a Unix stream socket and queues the SCM_RIGHTS
// descriptors that arrive with the data, in arrival order.
type unixFDReader struct {
	conn  *net.UnixConn
	queue *FDs
	oob   []byte
}

var _ io.Reader = (*unixFDReader)(nil)

// FDTransport reports whether nc can carry descriptors and, if so, returns a
// reader that collects them into queue.
func FDTransport(nc net.Conn, queue *FDs) (io.Reader, bool) {
	conn, ok := nc.(*net.UnixConn)
	if !ok {
		return nil, false
	}
	reader := &unixFDReader{
		conn:  conn,
		queue: queue,
		oob:   make([]byte, syscall.CmsgSpace(maxFDs*4)),
	}

	return reader, true
}

func (r *unixFDReader) Read(p []byte) (int, error) {
	n, oobn, _, _, err := r.conn.ReadMsgUnix(p, r.oob)
	if oobn > 0 {
		r.collect(r.oob[:oobn])
	}
	if errors.Is(err, io.EOF) {
		err = io.EOF
	}

	return n, err
}

// collect queues every descriptor in the control messages.
func (r *unixFDReader) collect(oob []byte) {
	messages, err := syscall.ParseSocketControlMessage(oob)
	if err != nil {
		return
	}
	for i := range messages {
		if messages[i].Header.Level != syscall.SOL_SOCKET {
			continue
		}
		if messages[i].Header.Type != syscall.SCM_RIGHTS {
			continue
		}
		fds, err := syscall.ParseUnixRights(&messages[i])
		if err != nil {
			continue
		}
		for _, fd := range fds {
			syscall.CloseOnExec(fd)
			r.queue.Push(os.NewFile(uintptr(fd), "dbus-fd"))
		}
	}
}
