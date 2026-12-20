package main

import (
	"errors"
	"os"
	"testing"
	"time"
)

type fakeService struct {
	stopping chan struct{}
	drained  bool
	err      error
}

func (f *fakeService) Serve() error {
	if f.err != nil {
		return f.err
	}
	<-f.stopping
	return nil
}
func (f *fakeService) Close() {
	close(f.stopping)
	time.Sleep(50 * time.Millisecond)
	f.drained = true
}

func TestRunWaitsForClose(t *testing.T) {
	stop := make(chan os.Signal, 1)
	stop <- os.Interrupt
	app := &fakeService{stopping: make(chan struct{})}
	if err := run(app, stop); err != nil || !app.drained {
		t.Fatal("returned before shutdown completed", err)
	}
}

func TestRunReturnsServeError(t *testing.T) {
	want := errors.New("address in use")
	if err := run(&fakeService{err: want}, make(chan os.Signal)); err != want {
		t.Fatal(err)
	}
}
