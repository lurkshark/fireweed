package buildcache

import (
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"syscall"

	"github.com/lurkshark/fireweed/packages/project/model"
)

func AcquireBuildCache(root string, policy model.BuildCachePolicy) (map[string]string, func() error, error) {
	if !validKey(policy.Key) {
		return nil, nil, settingError("build.cache.key", "must be a single safe directory name")
	}
	if !validVariable(policy.Variable) {
		return nil, nil, settingError("build.cache.variable", "must be a valid, unreserved environment variable name")
	}
	store, err := openStore(root, true)
	if err != nil {
		return nil, nil, err
	}
	defer store.dir.Close()

	name := directoryName(policy.Key)
	path := filepath.Join(store.dir.Name(), name)
	entry, err := store.openEntry(name)
	if errors.Is(err, os.ErrNotExist) {
		// Check the containing filesystem before creating a new cache.
		if err := checkFreeSpace(store.dir, policy.MinFreeBytes); err != nil {
			return nil, nil, cacheError(path, err)
		}
		entry, err = store.createEntry(path, policy.Key)
	}
	if err != nil {
		return nil, nil, cacheError(path, err)
	}
	if err := prepareLease(entry, policy.MinFreeBytes); err != nil {
		entry.dir.Close()
		return nil, nil, cacheError(path, err)
	}
	release := sync.OnceValue(func() error {
		if err := entry.dir.Close(); err != nil {
			return cacheError(path, fmt.Errorf("release build cache: %w", err))
		}
		return nil
	})
	return map[string]string{policy.Variable: path}, release, nil
}

func (store *cacheStore) createEntry(path, key string) (cacheDirectory, error) {
	if err := os.Mkdir(path, 0700); err != nil {
		return cacheDirectory{}, fmt.Errorf("create cache directory: %w", err)
	}
	dir, info, err := openDirectory(path)
	if err != nil {
		return cacheDirectory{}, errors.Join(err, os.Remove(path))
	}
	entry := cacheDirectory{dir: dir, info: info, key: key}
	if err := store.writeOwner(entry); err != nil {
		dir.Close()
		return cacheDirectory{}, errors.Join(err, os.Remove(path))
	}
	return entry, nil
}

func prepareLease(entry cacheDirectory, floor uint64) error {
	if err := lock(entry.dir, syscall.LOCK_SH); err != nil {
		return fmt.Errorf("acquire build cache lease: %w", err)
	}
	if err := checkFreeSpace(entry.dir, floor); err != nil {
		return err
	}
	probe, err := os.CreateTemp(entry.dir.Name(), ".fireweed-write-*")
	if err != nil {
		return fmt.Errorf("cache directory is not writable: %w", err)
	}
	return errors.Join(probe.Close(), os.Remove(probe.Name()))
}

func checkFreeSpace(dir *os.File, floor uint64) error {
	if floor == 0 {
		return nil
	}
	var stat syscall.Statfs_t
	if err := syscall.Fstatfs(int(dir.Fd()), &stat); err != nil {
		return fmt.Errorf("check available cache space: %w", err)
	}
	blockSize := uint64(stat.Bsize)
	if blockSize == 0 {
		return errors.New("cannot determine available cache space")
	}
	// Compare in blocks to avoid overflowing a byte count.
	if uint64(stat.Bavail) <= (floor-1)/blockSize {
		return fmt.Errorf("available cache space is below the %d-byte floor, free space or lower build.cache.min_free_bytes", floor)
	}
	return nil
}

func BuildCacheUsage(root string) ([]model.BuildCacheEntry, error) {
	return cacheInventory(root, false)
}

func PlanBuildCacheCleanup(root string) ([]model.BuildCacheEntry, error) {
	return cacheInventory(root, true)
}

func cacheInventory(root string, inactiveOnly bool) ([]model.BuildCacheEntry, error) {
	entries := make([]model.BuildCacheEntry, 0)
	store, err := openStore(root, false)
	if err != nil || store == nil {
		return entries, err
	}
	defer store.dir.Close()
	dirs, err := store.dir.ReadDir(-1)
	if err != nil {
		return nil, cacheError(store.dir.Name(), err)
	}
	for _, dir := range dirs {
		if !dir.IsDir() {
			continue
		}
		entry, err := store.openEntry(dir.Name())
		if errors.Is(err, errUnowned) || errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, cacheError(filepath.Join(store.dir.Name(), dir.Name()), err)
		}
		info, err := inspectEntry(entry)
		entry.dir.Close()
		if err != nil {
			return nil, cacheError(entry.dir.Name(), err)
		}
		if !inactiveOnly || !info.Active {
			entries = append(entries, info)
		}
	}
	slices.SortFunc(entries, func(a, b model.BuildCacheEntry) int {
		return cmp.Compare(a.Key, b.Key)
	})
	return entries, nil
}

func inspectEntry(entry cacheDirectory) (model.BuildCacheEntry, error) {
	active, err := tryExclusive(entry.dir)
	if err != nil {
		return model.BuildCacheEntry{}, err
	}
	info, err := measureEntry(entry)
	info.Active = active
	return info, err
}

// tryExclusive reports whether a lease prevents taking the exclusive lock.
func tryExclusive(dir *os.File) (active bool, err error) {
	err = lock(dir, syscall.LOCK_EX|syscall.LOCK_NB)
	if errors.Is(err, syscall.EWOULDBLOCK) {
		return true, nil
	}
	if err != nil {
		return false, fmt.Errorf("check build cache leases: %w", err)
	}
	return false, nil
}

func measureEntry(entry cacheDirectory) (model.BuildCacheEntry, error) {
	path := entry.dir.Name()
	marker := filepath.Join(path, ownerFile)
	result := model.BuildCacheEntry{Key: entry.key, Path: path}
	err := filepath.WalkDir(path, func(name string, entry fs.DirEntry, err error) error {
		if errors.Is(err, os.ErrNotExist) && name != path {
			return nil // Cache writers can replace or remove files during inventory.
		}
		if err != nil {
			return err
		}
		if name == marker || !entry.Type().IsRegular() {
			return nil
		}
		info, err := entry.Info()
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		result.Bytes += info.Size()
		return nil
	})
	return result, err
}

func CleanBuildCache(root string, keys []string) ([]model.BuildCacheEntry, error) {
	removed := make([]model.BuildCacheEntry, 0)
	for _, key := range keys {
		if !validKey(key) {
			return removed, cacheError("build cache key", errors.New("use a single safe cache key"))
		}
	}
	if len(keys) == 0 {
		return removed, nil
	}
	store, err := openStore(root, false)
	if err != nil || store == nil {
		return removed, err
	}
	defer store.dir.Close()
	for _, key := range keys {
		name := directoryName(key)
		info, didRemove, err := store.removeEntry(name)
		if err != nil {
			return removed, cacheError(filepath.Join(store.dir.Name(), name), err)
		}
		if didRemove {
			removed = append(removed, info)
		}
	}
	return removed, nil
}

func (store *cacheStore) removeEntry(name string) (model.BuildCacheEntry, bool, error) {
	entry, err := store.openEntry(name)
	if errors.Is(err, os.ErrNotExist) {
		return model.BuildCacheEntry{}, false, nil
	}
	if err != nil {
		return model.BuildCacheEntry{}, false, err
	}
	defer entry.dir.Close()
	active, err := tryExclusive(entry.dir)
	if err != nil || active {
		return model.BuildCacheEntry{}, false, err
	}
	info, err := measureEntry(entry)
	if err != nil {
		return info, false, err
	}
	if _, err := store.checkOwner(entry); err != nil {
		return info, false, err
	}
	err = store.removeContents(entry)
	return info, err == nil, err
}

func (store *cacheStore) removeContents(entry cacheDirectory) error {
	path := entry.dir.Name()
	files, err := entry.dir.ReadDir(-1)
	if err != nil {
		return err
	}
	// Leave the marker in place if deleting cache contents fails, so the
	// remaining entry can be recognized and retried.
	for _, file := range files {
		if file.Name() != ownerFile {
			if err := os.RemoveAll(filepath.Join(path, file.Name())); err != nil {
				return err
			}
		}
	}
	if err := os.Remove(filepath.Join(path, ownerFile)); err != nil {
		return err
	}
	if err := os.Remove(path); err != nil {
		if sameDirectory(path, entry.info) == nil {
			return errors.Join(err, store.writeOwner(entry))
		}
		return err
	}
	return nil
}
