package tray

import (
	"net/http"
	"time"
)

func sleep() <-chan time.Time { return time.After(100 * time.Millisecond) }

func httpClient() *http.Client { return &http.Client{} }
