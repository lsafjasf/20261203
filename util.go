package main

import (
	"crypto/rand"
	"encoding/hex"
	"time"
)

func nowUTC() time.Time {
	return time.Now().UTC()
}

func randomID(prefix string, size int) string {
	buf := make([]byte, size)
	if _, err := rand.Read(buf); err != nil {
		return prefix + hex.EncodeToString([]byte(time.Now().UTC().Format("20060102150405")))
	}
	return prefix + hex.EncodeToString(buf)
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
