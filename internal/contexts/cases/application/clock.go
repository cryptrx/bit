package application

import "time"

// systemClock — gerçek zaman.
type systemClock struct{}

// Now — şimdiki zaman (UTC).
func (systemClock) Now() time.Time { return time.Now().UTC() }

// NewClock — varsayılan saat.
func NewClock() Clock { return systemClock{} }
