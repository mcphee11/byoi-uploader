package cmd

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

type Rotator struct {
	mu          sync.Mutex
	filename    string
	maxBytes    int64
	currentSize int64
	file        *os.File
}

func NewRotator(filename string, maxMB int64) (*Rotator, error) {
	r := &Rotator{
		filename: filename,
		maxBytes: maxMB * 1024 * 1024,
	}
	if err := r.openFile(); err != nil {
		return nil, err
	}
	return r, nil
}

func (r *Rotator) openFile() error {
	file, err := os.OpenFile(r.filename, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0666)
	if err != nil {
		return err
	}
	info, err := file.Stat()
	if err != nil {
		_ = file.Close()
		return err
	}
	r.file = file
	r.currentSize = info.Size()
	return nil
}

func (r *Rotator) Write(p []byte) (n int, err error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	// Rotate if adding this chunk exceeds the size threshold
	if r.currentSize+int64(len(p)) >= r.maxBytes {
		if err := r.rotate(); err != nil {
			fmt.Fprintf(os.Stderr, "log rotation failed: %v\n", err)
		}
	}

	n, err = r.file.Write(p)
	r.currentSize += int64(n)
	return n, err
}

func (r *Rotator) rotate() error {
	_ = r.file.Close()

	// Find the next available incremental index
	nextIndex := 1
	ext := filepath.Ext(r.filename)
	base := strings.TrimSuffix(r.filename, ext)

	for {
		// Formats as "logging.1.log", "logging.2.log", etc.
		backupName := fmt.Sprintf("%s.%d%s", base, nextIndex, ext)

		// If the file does not exist, we found our next backup slot
		if _, err := os.Stat(backupName); os.IsNotExist(err) {
			if err := os.Rename(r.filename, backupName); err != nil {
				return err
			}
			break
		}
		nextIndex++
	}

	// Open a new active file
	return r.openFile()
}

func (r *Rotator) Close() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.file != nil {
		return r.file.Close()
	}
	return nil
}
