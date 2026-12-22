package server

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"sync"
	"syscall"
	"time"
)

// Front: the HTTP listener, which can move to another address while running
// (the settings change the IP or port) without stopping the companion.
type Front struct {
	Handler http.Handler

	mu   sync.Mutex
	srv  *http.Server
	ln   net.Listener
	done chan struct{} // closed when Stop is called
}

// Start listens on addr and serves in the background.
func (f *Front) Start(addr string) error {
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.done == nil {
		f.done = make(chan struct{})
	}
	f.serveLocked(ln)
	return nil
}

func (f *Front) serveLocked(ln net.Listener) {
	srv := &http.Server{Handler: f.Handler, ReadHeaderTimeout: 10 * time.Second}
	f.srv, f.ln = srv, ln
	go func() {
		if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) && !errors.Is(err, net.ErrClosed) {
			log.Printf("page: %v", err)
		}
	}()
}

// Addr: where the page is served now.
func (f *Front) Addr() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.ln == nil {
		return ""
	}
	return f.ln.Addr().String()
}

// Move: serve on addr from now on. The old address stops taking new
// connections at once; requests already on it (the one asking for the move)
// finish, then it closes. On failure the page stays where it was.
func (f *Front) Move(addr string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.ln == nil {
		return errors.New("not serving")
	}
	oldSrv, oldLn := f.srv, f.ln
	ln, err := net.Listen("tcp", addr)
	if err != nil && errors.Is(err, syscall.EADDRINUSE) {
		// same port, another IP (127.0.0.1 -> 0.0.0.0): free it first
		oldAddr := oldLn.Addr().String()
		if cerr := oldLn.Close(); cerr != nil {
			log.Printf("page: %v", cerr)
		}
		if ln, err = net.Listen("tcp", addr); err != nil {
			back, berr := net.Listen("tcp", oldAddr)
			if berr != nil {
				return fmt.Errorf("%v (and the old address %s is gone too: %v)", err, oldAddr, berr)
			}
			f.serveLocked(back)
			go retire(oldSrv)
			return err
		}
	} else if err != nil {
		return err
	} else if cerr := oldLn.Close(); cerr != nil {
		log.Printf("page: %v", cerr)
	}
	f.serveLocked(ln)
	go retire(oldSrv)
	return nil
}

// retire: let the old server finish its open requests, then close it (open
// event streams end there; the page reconnects on the new address).
func retire(srv *http.Server) {
	time.Sleep(time.Second)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := srv.Shutdown(ctx); err != nil {
		_ = srv.Close() // event streams never go idle
	}
}

// Stop closes the page; Wait returns after that.
func (f *Front) Stop() {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.srv != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		if err := f.srv.Shutdown(ctx); err != nil {
			_ = f.srv.Close()
		}
	}
	if f.done != nil {
		select {
		case <-f.done:
		default:
			close(f.done)
		}
	}
}

// Wait blocks until Stop.
func (f *Front) Wait() {
	f.mu.Lock()
	done := f.done
	f.mu.Unlock()
	if done != nil {
		<-done
	}
}
