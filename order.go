package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
)

var beerByNumber = map[string]*Beer{}

func init() {
	for i := range beers {
		beerByNumber[beers[i].Number] = &beers[i]
	}
}

func defaultOrder() []string {
	nums := make([]string, len(beers))
	for i, b := range beers {
		nums[i] = b.Number
	}
	return nums
}

// orderStore maps door (index+1) to beer product number.
type orderStore struct {
	mu   sync.RWMutex
	path string
	nums []string
}

func openOrder(dir string) (*orderStore, error) {
	o := &orderStore{path: filepath.Join(dir, "order.json"), nums: defaultOrder()}
	b, err := os.ReadFile(o.path)
	if errors.Is(err, fs.ErrNotExist) {
		return o, nil
	}
	if err != nil {
		return nil, err
	}
	var nums []string
	if err := json.Unmarshal(b, &nums); err != nil {
		return nil, err
	}
	if err := validateOrder(nums); err != nil {
		return nil, fmt.Errorf("%s: %w", o.path, err)
	}
	o.nums = nums
	return o, nil
}

func validateOrder(nums []string) error {
	if len(nums) != len(beers) {
		return fmt.Errorf("ordningen måste innehålla exakt %d öl", len(beers))
	}
	seen := map[string]bool{}
	for _, n := range nums {
		if beerByNumber[n] == nil {
			return fmt.Errorf("okänt öl: %s", n)
		}
		if seen[n] {
			return fmt.Errorf("ölet %s finns med två gånger", n)
		}
		seen[n] = true
	}
	return nil
}

func (o *orderStore) list() []string {
	o.mu.RLock()
	defer o.mu.RUnlock()
	return append([]string(nil), o.nums...)
}

func (o *orderStore) numberForDay(day int) string {
	o.mu.RLock()
	defer o.mu.RUnlock()
	return o.nums[day-1]
}

func (o *orderStore) set(nums []string) error {
	if err := validateOrder(nums); err != nil {
		return err
	}
	b, err := json.MarshalIndent(nums, "", "  ")
	if err != nil {
		return err
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	if err := writeAtomic(o.path, b); err != nil {
		return err
	}
	o.nums = append([]string(nil), nums...)
	return nil
}

func writeAtomic(path string, b []byte) error {
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
