package main

import (
	"context"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const keepLocalBackups = 7 * 24 * time.Hour

// runBackups writes a consistent snapshot of the database into dir once a day.
// The backup sidecar copies them out of the volume to the host.
func runBackups(ctx context.Context, dir string) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		log.Printf("backup: %v", err)
		return
	}
	for {
		name := filepath.Join(dir, "kalender-"+time.Now().In(stockholm).Format("2006-01-02_1504")+".db")
		tmp := name + ".tmp"
		os.Remove(tmp)
		if err := db.backupTo(ctx, tmp); err != nil {
			log.Printf("backup: %v", err)
		} else if err := os.Rename(tmp, name); err != nil {
			log.Printf("backup: %v", err)
		}
		pruneBackups(dir)

		select {
		case <-ctx.Done():
			return
		case <-time.After(24 * time.Hour):
		}
	}
}

func pruneBackups(dir string) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	cutoff := time.Now().Add(-keepLocalBackups)
	for _, e := range entries {
		if !strings.HasPrefix(e.Name(), "kalender-") {
			continue
		}
		if info, err := e.Info(); err == nil && info.ModTime().Before(cutoff) {
			os.Remove(filepath.Join(dir, e.Name()))
		}
	}
}
