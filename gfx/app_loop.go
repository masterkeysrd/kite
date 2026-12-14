package gfx

import "sync"

type appLoop struct {
	mu     sync.Mutex
	wake   chan struct{}
	macro  []func()
	micro  []func()
	closed bool
}

func (l *appLoop) start() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.wake = make(chan struct{}, 1)
	if len(l.macro) != 0 {
		l.wake <- struct{}{}
	}
	go l.run()
}

func (l *appLoop) post(fn func()) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.closed {
		return
	}
	l.macro = append(l.macro, fn)
	select {
	case l.wake <- struct{}{}:
	default:
	}
}

func (l *appLoop) checkpoint(fn func()) {
	l.micro = append(l.micro, fn)
}

func (l *appLoop) run() {
	for range l.wake {
		l.mu.Lock()
		batch := l.macro
		l.macro = nil
		l.mu.Unlock()
		for _, task := range batch {
			task()
			for len(l.micro) != 0 {
				micro := l.micro
				l.micro = nil
				for _, fn := range micro {
					fn()
				}
			}
		}
	}
}

func (l *appLoop) finish(fn func()) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.closed = true
	l.macro = append(l.macro, fn)
	select {
	case l.wake <- struct{}{}:
	default:
	}
	close(l.wake)
}
