package config

import (
	"testing"
	"time"
)

// The built-in today is the current date, YYYY-MM-DD, for {today} in
// folio.yml and {{today}} in the content (#223).
func TestVarsToday(t *testing.T) {
	before := time.Now().Format(time.DateOnly)
	got, err := Selection{Config: &Config{}, Format: Format{File: "{today}"}}.FileStem()
	if err != nil {
		t.Fatal(err)
	}
	if after := time.Now().Format(time.DateOnly); got != before && got != after {
		t.Errorf("today = %q, want %q", got, after)
	}
}
