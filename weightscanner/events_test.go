package main

import (
	"errors"
	"slices"
	"testing"
	"time"
)

type recordingListener struct {
	weights []float32
	fail    bool
}

func (r *recordingListener) Handle(event WeightEvent) error {
	r.weights = append(r.weights, event.Weight)
	if r.fail {
		return errors.New("boom")
	}
	return nil
}

func TestDispatchDeliversEveryEventToEveryListener(t *testing.T) {
	failing := &recordingListener{fail: true}
	other := &recordingListener{}
	events := make(chan WeightEvent, 3)
	for _, w := range []float32{70, 71, 72} {
		events <- WeightEvent{Weight: w, At: time.Now()}
	}
	close(events)

	dispatch(events, failing, other)

	want := []float32{70, 71, 72}
	if !slices.Equal(failing.weights, want) {
		t.Errorf("failing listener got %v, want %v", failing.weights, want)
	}
	if !slices.Equal(other.weights, want) {
		t.Errorf("other listener got %v, want %v", other.weights, want)
	}
}
