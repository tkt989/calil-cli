// Package quota keeps a conservative local rolling-hour API quota.
package quota

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"time"
)

const Limit = 1000

type Entry struct {
	Time int64 `json:"unix_millis"`
	Count int `json:"count"`
}

type Limiter struct {
	dir string
	now func() time.Time
}

func New(key string) (*Limiter, error) {
	cache, err := os.UserCacheDir()
	if err != nil {
		return nil, errors.New("could not locate the cache directory")
	}
	return NewAt(key, filepath.Join(cache, "library-cli-go")), nil
}

func NewAt(key, root string) *Limiter {
	hash := sha256.Sum256([]byte(key))
	return &Limiter{dir: filepath.Join(root, hex.EncodeToString(hash[:])), now: time.Now}
}

func (l *Limiter) Consume(ctx context.Context, endpoint string, n int) error {
	if n < 1 || n > Limit || (endpoint != "check" && endpoint != "library") {
		return errors.New("invalid request count or API endpoint")
	}
	if err := os.MkdirAll(l.dir, 0700); err != nil {
		return errors.New("could not create the rate limit directory")
	}
	// mkdir is exclusive across processes. A crash may leave the lock behind;
	// fail closed rather than risk dropping or double-spending quota history.
	lock := filepath.Join(l.dir, endpoint+".lock")
	timeout := time.NewTimer(5*time.Second)
	defer timeout.Stop()
	for {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		err := os.Mkdir(lock, 0700)
		if err == nil {
			break
		}
		if !os.IsExist(err) {
			return errors.New("could not acquire the rate limit lock")
		}
		timer := time.NewTimer(50*time.Millisecond)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timeout.C:
			timer.Stop()
			return errors.New("the rate limit lock is still held. Check whether other CLI processes have exited")
		case <-timer.C:
		}
	}
	defer os.Remove(lock)

	path := filepath.Join(l.dir, endpoint+".json")
	var entries []Entry
	data, err := os.ReadFile(path)
	switch {
	case err == nil:
		if json.Unmarshal(data, &entries) != nil || entries == nil {
			return errors.New("the rate limit history is corrupted")
		}
	case os.IsNotExist(err):
	default:
		return errors.New("could not read the rate limit history")
	}
	now := l.now()
	cutoff := now.Add(-time.Hour).UnixMilli()
	active := make([]Entry, 0, len(entries)+1)
	used := 0
	for _, entry := range entries {
		if entry.Count < 1 || entry.Count > Limit || entry.Time <= 0 {
			return errors.New("the rate limit history contains an invalid entry")
		}
		if entry.Time > cutoff {
			active = append(active, entry)
			used += entry.Count
			if used > Limit {
				return errors.New("the rate limit history exceeds the allowed limit")
			}
		}
	}
	if used+n > Limit {
		return errors.New("local hourly API rate limit reached")
	}
	active = append(active, Entry{Time: now.UnixMilli(), Count: n})
	payload, err := json.Marshal(active)
	if err != nil {
		return errors.New("could not encode the rate limit history")
	}
	tmp, err := os.CreateTemp(l.dir, ".quota-*")
	if err != nil {
		return errors.New("could not create the rate limit history file")
	}
	defer os.Remove(tmp.Name())
	_, writeErr := tmp.Write(payload)
	syncErr := tmp.Sync()
	closeErr := tmp.Close()
	if writeErr != nil || syncErr != nil || closeErr != nil {
		return errors.New("could not save the rate limit history")
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		return errors.New("could not update the rate limit history")
	}
	return nil
}
