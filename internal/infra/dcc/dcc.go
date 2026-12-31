package dcc

import (
	"context"
	"fmt"
	"hash/fnv"
	"log"
	"maps"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/hangtiancheng/be261028/internal/infra/redisx"
	"github.com/hangtiancheng/be261028/internal/types"
)

// Keys managed by the dynamic config center.
const (
	KeyDowngradeSwitch = "downgradeSwitch"
	KeyCutRange        = "cutRange"
	KeySCBlacklist     = "scBlacklist"
	KeyCacheSwitch     = "cacheSwitch"
)

// DefaultValues defines the startup defaults for dynamic config.
var DefaultValues = map[string]string{
	KeyDowngradeSwitch: "0",
	KeyCutRange:        "100",
	KeySCBlacklist:     "s02c02",
	KeyCacheSwitch:     "0",
}

// DCC stores dynamic settings in memory and applies updates received over Redis pub/sub.
type DCC struct {
	mu       sync.RWMutex
	values   map[string]string
	defaults map[string]string
	topic    string
}

// New builds a DCC with the given topic, seeding defaults then applying overrides.
func New(topic string, overrides map[string]string) *DCC {
	values := make(map[string]string, len(DefaultValues))
	for k, v := range DefaultValues {
		values[k] = v
	}
	for k, v := range overrides {
		values[k] = v
	}
	if topic == "" {
		topic = "be261028_dynamic_config_center"
	}
	return &DCC{values: values, defaults: maps.Clone(values), topic: topic}
}

// Topic returns the pub/sub topic name.
func (d *DCC) Topic() string { return d.topic }

// Get returns the current value for key (empty when unset).
func (d *DCC) Get(key string) string {
	d.mu.RLock()
	defer d.mu.RUnlock()
	return d.values[key]
}

// Update sets a config value in memory.
func (d *DCC) Update(key, value string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.values[key] = value
}

// IsDowngradeSwitch reports whether the group-buy flow is suspended.
func (d *DCC) IsDowngradeSwitch() bool { return d.Get(KeyDowngradeSwitch) == "1" }

// IsCacheOpenSwitch reports whether activity reads use Redis caching.
func (d *DCC) IsCacheOpenSwitch() bool { return d.Get(KeyCacheSwitch) == "0" }

// IsCutRange compares a stable FNV-1a user bucket against the admission percentage.
// A value of 0 admits nobody, and 100 admits everyone.
func (d *DCC) IsCutRange(userID string) bool {
	cutRange := d.Get(KeyCutRange)
	n, err := strconv.Atoi(strings.TrimSpace(cutRange))
	if err != nil {
		// Fail open like the default (100) when the value is not a number.
		n = 100
	}
	hash := fnv.New32a()
	_, _ = hash.Write([]byte(userID))
	return int(hash.Sum32()%100) < n
}

// IsSCBlackIntercept checks the source and channel against the configured blacklist.
func (d *DCC) IsSCBlackIntercept(source, channel string) bool {
	blacklist := d.Get(KeySCBlacklist)
	if blacklist == "" {
		return false
	}
	target := source + channel
	for _, item := range strings.Split(blacklist, types.Split) {
		if item == target {
			return true
		}
	}
	return false
}

// Valid restricts both incoming writes and persisted overrides.
func Valid(key, value string) bool {
	switch key {
	case KeyDowngradeSwitch, KeyCacheSwitch:
		return value == "0" || value == "1"
	case KeyCutRange:
		n, err := strconv.Atoi(value)
		return err == nil && n >= 0 && n <= 100 && strconv.Itoa(n) == value
	case KeySCBlacklist:
		if value == "" {
			return true
		}
		if len(value) > 4096 {
			return false
		}
		for item := range strings.SplitSeq(value, ",") {
			if !types.ValidID(item, 16) {
				return false
			}
		}
		return true
	}
	return false
}

// Publish commits the override and sends an invalidation in the same Redis transaction.
func (d *DCC) Publish(ctx context.Context, r *redisx.RedisService, key, value string) error {
	if !Valid(key, value) {
		return fmt.Errorf("invalid dynamic setting %q", key)
	}
	pipe := r.Client().TxPipeline()
	pipe.HSet(ctx, d.topic+":values", key, value)
	pipe.Publish(ctx, d.topic, key)
	_, err := pipe.Exec(ctx)
	return err
}

func (d *DCC) Snapshot(ctx context.Context, r *redisx.RedisService) (map[string]string, error) {
	overrides, err := r.Client().HGetAll(ctx, d.topic+":values").Result()
	if err != nil {
		return nil, err
	}
	values := maps.Clone(d.defaults)
	for key, value := range overrides {
		if !Valid(key, value) {
			return nil, fmt.Errorf("invalid dynamic setting %q", key)
		}
		values[key] = value
	}
	return values, nil
}

// Refresh replaces the entire snapshot so removed overrides revert to defaults.
func (d *DCC) Refresh(ctx context.Context, r *redisx.RedisService) error {
	values, err := d.Snapshot(ctx, r)
	if err != nil {
		return err
	}
	d.mu.Lock()
	d.values = values
	d.mu.Unlock()
	return nil
}

// Subscribe reconciles missed invalidations after reconnects and startup races.
func (d *DCC) Subscribe(ctx context.Context, r *redisx.RedisService) {
	pubsub := r.Client().Subscribe(ctx, d.topic)
	defer pubsub.Close()
	ch := pubsub.Channel()
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	for {
		if err := d.Refresh(ctx, r); err != nil {
			log.Printf("[dcc] refresh: %v", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		case _, ok := <-ch:
			if !ok {
				return
			}
		}
	}
}
