package main

import (
	"log"
	"time"
)

// DryRunListener doesn't store the weight anywhere, it only logs it.
type DryRunListener struct{}

func (DryRunListener) Handle(event WeightEvent) error {
	log.Printf("[dry-run] Would store weight %.2f Kg for %s", event.Weight, event.At.Format(time.DateOnly))
	return nil
}
