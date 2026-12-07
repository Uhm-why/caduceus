package mailbox

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"sync/atomic"
	"time"
)

var _ Mailbox = (*Maildir)(nil)

// Maildir implements Mailbox using a standard Maildir filesystem layout
// (tmp/, new/, cur/) to provide crash-safe, atomic message persistence.
type Maildir struct {
	rootDir       string
	tmpDir        string
	newDir        string
	curDir        string
	quarantineDir string
	mu            sync.Mutex
	counter       atomic.Uint64

	pid int
}

// New initializes a Maildir directory structure at path with tmp, new, and cur
// subdirectories (mode 0700), returning an active *Maildir instance.
func New(path string) (*Maildir, error) {
	if path == "" {
		return nil, errors.New("mailbox path cannot be empty")
	}

	absPath, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}

	tmpDir := filepath.Join(absPath, "tmp")
	newDir := filepath.Join(absPath, "new")
	curDir := filepath.Join(absPath, "cur")
	quarantineDir := filepath.Join(absPath, "quarantine")

	err = os.MkdirAll(tmpDir, 0700)
	if err != nil {
		return nil, err
	}

	err = os.MkdirAll(newDir, 0700)
	if err != nil {
		return nil, err
	}

	err = os.MkdirAll(curDir, 0700)
	if err != nil {
		return nil, err
	}

	err = os.MkdirAll(quarantineDir, 0700)
	if err != nil {
		return nil, err
	}

	return &Maildir{
		rootDir:       absPath,
		tmpDir:        tmpDir,
		newDir:        newDir,
		curDir:        curDir,
		quarantineDir: quarantineDir,
		mu:            sync.Mutex{},
		counter:       atomic.Uint64{},
		pid:           os.Getpid(),
	}, nil
}

// generateFilename constructs a collision-free filename using timestamp nanoseconds,
// the current process ID, and a monotonic atomic sequence number.
func (md *Maildir) generateFilename() string {
	seq := md.counter.Add(1)
	return fmt.Sprintf("%d_%d_%d.json", time.Now().UTC().UnixNano(), md.pid, seq)
}

// Enqueue serializes msg to JSON, writes it into tmp/ with fsync durability,
// and moves it to new/ via an atomic filesystem rename.
func (md *Maildir) Enqueue(msg Message) error {
	msgBytes, err := json.Marshal(msg)
	if err != nil {
		return err
	}

	name := md.generateFilename()

	tmpPath := filepath.Join(md.tmpDir, name)
	newPath := filepath.Join(md.newDir, name)

	tmpFile, err := os.OpenFile(tmpPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}

	_, err = tmpFile.Write(msgBytes)
	if err != nil {
		_ = tmpFile.Close()
		os.Remove(tmpPath)
		return err
	}

	err = tmpFile.Sync()
	if err != nil {
		_ = tmpFile.Close()
		os.Remove(tmpPath)
		return err
	}

	err = tmpFile.Close()
	if err != nil {
		return err
	}

	err = os.Rename(tmpPath, newPath)
	if err != nil {
		return err
	}

	return nil

}

// Drain reads, unmarshals, and removes all pending messages from new/, returning
// them sorted by filename timestamp order.
func (md *Maildir) Drain() ([]Message, error) {
	md.mu.Lock()
	defer md.mu.Unlock()

	entries, err := os.ReadDir(md.newDir)
	if err != nil {
		return nil, err
	}
	entryList := make([]string, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".json" {
			continue
		}
		entryList = append(entryList, entry.Name())
	}
	slices.Sort(entryList)

	messageList := make([]Message, 0, len(entryList))

	for _, message := range entryList {
		messagePath := filepath.Join(md.newDir, message)
		messageData, err := os.ReadFile(messagePath)
		if err != nil {
			return nil, err
		}

		var msg Message

		err = json.Unmarshal(messageData, &msg)
		if err != nil {
			quarantinePath := filepath.Join(md.quarantineDir, message)
			err := os.Rename(messagePath, quarantinePath)
			if err != nil {
				log.Printf("error while moving file to quarantine: %v", err)
			}
			log.Printf("quarantined corrupt message %s: %v", message, err)
			continue
		}

		curPath := filepath.Join(md.curDir, message)
		if err := os.Rename(messagePath, curPath); err != nil {
			log.Printf("error promoting message to cur: %v", err)
			continue
		}

		messageList = append(messageList, msg)
	}

	return messageList, nil
}
