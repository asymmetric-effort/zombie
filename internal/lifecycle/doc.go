// Package lifecycle implements host lifecycle management for the Zombie
// cluster, including host removal with ordered drain sequences, host
// availability toggling, and blue-green upgrade rollouts. These features
// are orchestrated by zombie apply (Epic 12) but the logic lives here.
package lifecycle
