package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"tinygo.org/x/bluetooth"
)

const targetMACAddress = "ED:67:39:0A:C5:C0"
const stabilizationDuration = 2 * time.Second
const dryWindowDuration = 10 * time.Second

// defaultQuietHours applies when QUIET_HOURS is not set. Set QUIET_HOURS= (empty) to record around the clock.
const defaultQuietHours = "11:00-05:00"

func parseWeightData(rawData []byte) float32 {
	if len(rawData) < 19 {
		return -1
	}
	weightBytes := rawData[17:19]
	return float32(int(weightBytes[1])<<8|int(weightBytes[0])) / 100.0
}

func processWeights(incomingWeights <-chan float32, finalWeightDetected chan<- WeightEvent) {
	var currentStableWeight float32 = -1
	var lastStableTime time.Time
	var dryWindowStart time.Time
	for scannedWeight := range incomingWeights {
		if time.Since(dryWindowStart) < dryWindowDuration {
			log.Printf("Skipping weight %.2f because of dry-window", scannedWeight)
			continue
		}
		log.Printf("Scanned weight %.2f", scannedWeight)
		if currentStableWeight != -1 && scannedWeight == currentStableWeight {
			log.Printf("Weight has been stable on %.2f Kg for %.0f seconds", scannedWeight, time.Since(lastStableTime).Seconds())
			if time.Since(lastStableTime) >= stabilizationDuration {
				log.Printf("Found a stable weight: %.2f Kg, publishing it", scannedWeight)
				finalWeightDetected <- WeightEvent{Weight: scannedWeight, At: time.Now()}
				lastStableTime = time.Now()
				currentStableWeight = -1
				dryWindowStart = time.Now()
			}
		} else {
			currentStableWeight = scannedWeight
			lastStableTime = time.Now()
		}
		log.Printf("Done with processing weight %.2f\n", scannedWeight)
	}
	log.Println("Scanner channel closed, will stop processing.")
	close(finalWeightDetected)
}

func scanWeights(btAdapter *bluetooth.Adapter, quiet quietHours, incomingWeights chan<- float32) {
	if btAdapter.Enable() != nil {
		fmt.Println("Failed to enable Bluetooth Adapter")
		close(incomingWeights)
		return
	}
	log.Printf("Scanning... (quiet hours: %s)", quiet)
	wasQuiet := false
	err := btAdapter.Scan(func(adapter *bluetooth.Adapter, result bluetooth.ScanResult) {
		address := strings.ToUpper(result.Address.String())
		if address != targetMACAddress {
			return
		}
		// During quiet hours readings are dropped here, before anything logs them.
		isQuiet := quiet.contains(time.Now())
		if isQuiet != wasQuiet {
			if isQuiet {
				log.Println("Quiet hours: ignoring the scale")
			} else {
				log.Println("Quiet hours over: recording again")
			}
			wasQuiet = isQuiet
		}
		if isQuiet {
			return
		}
		incomingWeights <- parseWeightData(result.ManufacturerData()[0].Data)
	})
	if err != nil {
		close(incomingWeights)
		log.Fatal(err)
	}
	close(incomingWeights)
	log.Println("Scan stopped!")
}

func interruptOnOsSignals(btAdapter *bluetooth.Adapter, osSignals <-chan os.Signal) {
	<-osSignals
	btAdapter.StopScan()
	fmt.Println("Scan interrupted, exiting...")
	os.Exit(0)
}

func mustEnv(name string) string {
	value := os.Getenv(name)
	if value == "" {
		log.Fatalf("Environment variable %s is not set", name)
	}
	return value
}

func main() {
	checkOnly := flag.Bool("check", false, "only check the connection to Postgres, then exit")
	flag.Parse()

	osSignals := make(chan os.Signal, 1)
	finalWeightDetected := make(chan WeightEvent, 5)
	incomingWeights := make(chan float32, 5)
	signal.Notify(osSignals, os.Interrupt, syscall.SIGTERM)

	tunnel, err := newSSHTunnel(mustEnv("SSH_HOST"), mustEnv("SSH_USER"), mustEnv("SSH_KEY_FILE"), mustEnv("SSH_KNOWN_HOSTS_FILE"))
	if err != nil {
		log.Fatalf("Setting up SSH tunnel: %v", err)
	}
	postgres, err := NewPostgresListener(mustEnv("DATABASE_URL"), tunnel)
	if err != nil {
		log.Fatalf("Setting up Postgres: %v", err)
	}
	checkCtx, cancelCheck := context.WithTimeout(context.Background(), 15*time.Second)
	checkErr := postgres.CheckConnection(checkCtx)
	cancelCheck()
	if *checkOnly {
		if checkErr != nil {
			log.Fatalf("Check failed: %v", checkErr)
		}
		log.Println("Check passed")
		return
	}
	if checkErr != nil {
		log.Printf("WARNING: Postgres is not reachable, will retry at the next weight: %v", checkErr)
	}

	quietSetting, ok := os.LookupEnv("QUIET_HOURS")
	if !ok {
		quietSetting = defaultQuietHours
	}
	quiet, err := parseQuietHours(quietSetting)
	if err != nil {
		log.Fatalf("QUIET_HOURS: %v", err)
	}

	btAdapter := bluetooth.DefaultAdapter
	go interruptOnOsSignals(btAdapter, osSignals)
	go scanWeights(btAdapter, quiet, incomingWeights)
	go processWeights(incomingWeights, finalWeightDetected)

	dispatch(finalWeightDetected,
		DryRunListener{},
		postgres,
		NewTelegramListener(mustEnv("TELEGRAM_BOT_TOKEN"), mustEnv("TELEGRAM_CHAT_ID")),
	)
	fmt.Println("Channel closed, stopping weight detection.")
}
