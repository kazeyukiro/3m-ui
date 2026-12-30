// Package safego provides panic recovery helpers for background goroutines,
// timers and callbacks so an unexpected panic cannot terminate the panel.
package safego

import (
	"fmt"
	"log"
	"runtime/debug"
)

// Recover logs a recovered panic with stack trace. Use as `defer
// safego.Recover("name")` inside a goroutine or callback.
func Recover(name string) {
	if r := recover(); r != nil {
		log.Printf("[PANIC] %s: %v\n%s", name, r, debug.Stack())
	}
}

// Go runs fn in a new goroutine guarded by Recover.
func Go(name string, fn func()) {
	go func() {
		defer Recover(name)
		fn()
	}()
}

// Do runs fn synchronously, converting a panic into a returned error.
func Do(name string, fn func() error) (err error) {
	defer func() {
		if r := recover(); r != nil {
			log.Printf("[PANIC] %s: %v\n%s", name, r, debug.Stack())
			err = fmt.Errorf("%s panic: %v", name, r)
		}
	}()
	return fn()
}
