package dbus

import (
	"bufio"
	"io"
	"net"
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

// unixPair returns the two ends of a connected Unix stream socket.
func unixPair(t *testing.T) (client, server *net.UnixConn) {
	t.Helper()

	dir, err := os.MkdirTemp("", "d")
	if err != nil {
		t.Skip(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })

	socket := filepath.Join(dir, "s")
	listener, err := net.ListenUnix("unix", &net.UnixAddr{Name: socket, Net: "unix"})
	if err != nil {
		t.Skipf("unix sockets unavailable: %v", err)
	}
	t.Cleanup(func() { listener.Close() })

	accepted := make(chan *net.UnixConn, 1)
	go func() {
		conn, err := listener.AcceptUnix()
		if err != nil {
			close(accepted)

			return
		}
		accepted <- conn
	}()

	client, err = net.DialUnix("unix", nil, &net.UnixAddr{Name: socket, Net: "unix"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { client.Close() })

	server = <-accepted
	if server == nil {
		t.Fatal("accept failed")
	}
	t.Cleanup(func() { server.Close() })

	return client, server
}

func TestFDTransportReceivesDescriptors(t *testing.T) {
	sender, receiver := unixPair(t)

	var queue FDs
	reader, ok := FDTransport(receiver, &queue)
	if !ok {
		t.Fatal("a Unix socket must carry descriptors")
	}

	file, err := os.CreateTemp(t.TempDir(), "payload")
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	if _, err := file.WriteString("secret"); err != nil {
		t.Fatal(err)
	}

	rights := syscall.UnixRights(int(file.Fd()), int(file.Fd()))
	if _, _, err := sender.WriteMsgUnix([]byte("hi"), rights, nil); err != nil {
		t.Fatal(err)
	}

	got := make([]byte, 2)
	if _, err := io.ReadFull(reader, got); err != nil || string(got) != "hi" {
		t.Fatalf("read %q, %v", got, err)
	}

	files := queue.take(2)
	if len(files) != 2 {
		t.Fatalf("received %d descriptors, want 2", len(files))
	}
	defer closeFiles(files)

	content := make([]byte, 6)
	if _, err := files[0].ReadAt(content, 0); err != nil || string(content) != "secret" {
		t.Errorf("descriptor content %q, %v", content, err)
	}
}

func TestFDTransportPlainDataQueuesNothing(t *testing.T) {
	sender, receiver := unixPair(t)

	var queue FDs
	reader, _ := FDTransport(receiver, &queue)

	if _, err := sender.Write([]byte("plain")); err != nil {
		t.Fatal(err)
	}
	got := make([]byte, 5)
	if _, err := io.ReadFull(reader, got); err != nil || string(got) != "plain" {
		t.Fatalf("read %q, %v", got, err)
	}
	if files := queue.take(1); files != nil {
		t.Errorf("unexpected descriptors %v", files)
	}

	sender.Close()
	if _, err := reader.Read(got); err != io.EOF {
		t.Errorf("read after close: %v, want EOF", err)
	}
}

func TestFDTransportRejectsOtherConnections(t *testing.T) {
	client, server := net.Pipe()
	defer client.Close()
	defer server.Close()

	if reader, ok := FDTransport(client, &FDs{}); ok || reader != nil {
		t.Error("a net.Pipe cannot carry descriptors")
	}
}

func TestDBusReceivesDescriptorOverUnixSocket(t *testing.T) {
	client, server := unixPair(t)

	conn := &Conn{}
	reader, _ := FDTransport(client, &conn.fds)
	conn.br = bufio.NewReader(reader)

	file, err := os.CreateTemp(t.TempDir(), "pw")
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()

	body := &Encoder{}
	body.PutUint32(0)
	reply := Message{
		kind:        methodReturn,
		serial:      5,
		replySerial: 1,
		Sig:         "h",
		Body:        body.Buf,
		unixFDs:     1,
	}
	rights := syscall.UnixRights(int(file.Fd()))
	if _, _, err := server.WriteMsgUnix(reply.marshal(), rights, nil); err != nil {
		t.Fatal(err)
	}

	msg, err := conn.read()
	if err != nil || len(msg.Files) != 1 {
		t.Fatalf("message %+v, %v", msg, err)
	}
	msg.Files[0].Close()
}
