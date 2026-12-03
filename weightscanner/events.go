package main

import (
	"log"
	"time"
)

// WeightEvent is published every time a stable weight is detected.
type WeightEvent struct {
	Weight float32
	At     time.Time
}

// WeightListener is a part of the system that reacts to a final weight.
type WeightListener interface {
	Handle(WeightEvent) error
}

// dispatch hands every event to all listeners, one after the other,
// until the events channel is closed.
func dispatch(events <-chan WeightEvent, listeners ...WeightListener) {
	for event := range events {
		for _, listener := range listeners {
			if err := listener.Handle(event); err != nil {
				log.Printf("%T failed on %.2f Kg: %v", listener, event.Weight, err)
			}
		}
	}
}
