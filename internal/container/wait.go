package container

import (
	"time"

	"github.com/popey/lincubate/internal/log"
)

// WaitReady polls until exec works in the container (up to maxRetries, 1s apart).
func WaitReady(client LXDClient, name string, maxRetries int, quiet bool) bool {
	for i := 0; i < maxRetries; i++ {
		_, exitCode, err := ExecSimple(client, name, []string{"true"})
		if err == nil && exitCode == 0 {
			return true
		}
		time.Sleep(1 * time.Second)
	}
	if !quiet {
		log.Err("Container %s did not become ready after %d retries", name, maxRetries)
	}
	return false
}

// WaitCloudInit waits for cloud-init to finish if it exists in the container.
func WaitCloudInit(client LXDClient, name string) {
	// Check if cloud-init exists
	_, exitCode, err := ExecSimple(client, name, []string{"which", "cloud-init"})
	if err != nil || exitCode != 0 {
		return
	}
	log.Info("Waiting for cloud-init...")
	// Ignore errors — cloud-init may fail but we continue
	ExecSimple(client, name, []string{"cloud-init", "status", "--wait"})
}

// WaitNetwork polls for network connectivity.
func WaitNetwork(client LXDClient, name string) {
	log.Info("Waiting for network...")
	for i := 0; i < 15; i++ {
		// Try curl first
		_, exitCode, _ := ExecSimple(client, name, []string{"bash", "-c", "curl -sf https://example.com > /dev/null 2>&1 || wget -q -O /dev/null https://example.com 2>/dev/null || ping -c1 -W2 example.com > /dev/null 2>&1"})
		if exitCode == 0 {
			return
		}
		time.Sleep(1 * time.Second)
	}
	log.Warn("Network not available after 15 retries — continuing anyway")
}

// WaitFull does the full wait sequence: basic ready + cloud-init + network.
func WaitFull(client LXDClient, name string) error {
	if !WaitReady(client, name, 30, false) {
		return errContainerNotReady(name)
	}
	WaitCloudInit(client, name)
	WaitNetwork(client, name)
	return nil
}

// WaitQuiet does a quiet wait with fewer retries, no cloud-init/network.
func WaitQuiet(client LXDClient, name string) bool {
	return WaitReady(client, name, 10, true)
}

type containerNotReadyError struct {
	name string
}

func (e *containerNotReadyError) Error() string {
	return "container " + e.name + " did not become ready"
}

func errContainerNotReady(name string) error {
	return &containerNotReadyError{name: name}
}
