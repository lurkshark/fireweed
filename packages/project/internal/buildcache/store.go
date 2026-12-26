package buildcache

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/lurkshark/fireweed/packages/project/internal/source"
)

const ownerFile = ".fireweed-owner"

var errUnowned = errors.New("directory is missing a valid Fireweed cache ownership marker")

type cacheStore struct {
	dir    *os.File
	info   os.FileInfo
	parent os.FileInfo
}

type cacheDirectory struct {
	dir  *os.File
	info os.FileInfo
	key  string
}

func cacheError(location string, err error) error {
	return source.FileError("P01", location, err)
}

// A short store lock serializes publication, inventory and removal. Each live
// caller also holds a shared lock on its cache directory until it releases it.
// Both locks are released by the OS when their file descriptors close.
func openStore(root string, create bool) (*cacheStore, error) {
	output, err := source.Git(root, "rev-parse", "--path-format=absolute", "--git-common-dir")
	if err != nil {
		return nil, cacheError(root, fmt.Errorf("locate Git common directory for the build cache: %w", err))
	}
	common, err := filepath.EvalSymlinks(strings.TrimSuffix(output, "\n"))
	if err != nil {
		return nil, cacheError(root, fmt.Errorf("resolve Git common directory for the build cache: %w", err))
	}
	parentPath := filepath.Join(common, "fireweed")
	base := filepath.Join(parentPath, "cache")
	if create {
		if err := makeDirectory(parentPath); err != nil {
			return nil, cacheError(base, err)
		}
	}
	parent, err := directoryInfo(parentPath)
	if err == nil && create {
		err = makeDirectory(base)
	}
	if errors.Is(err, os.ErrNotExist) && !create {
		return nil, nil
	}
	if err != nil {
		return nil, cacheError(base, err)
	}
	dir, info, err := openDirectory(base)
	if errors.Is(err, os.ErrNotExist) && !create {
		return nil, nil
	}
	if err != nil {
		return nil, cacheError(base, err)
	}
	store := &cacheStore{dir: dir, info: info, parent: parent}
	if err := lock(dir, syscall.LOCK_EX); err != nil {
		dir.Close()
		return nil, cacheError(base, fmt.Errorf("lock cache store: %w", err))
	}
	if err := store.checkLocation(); err != nil {
		dir.Close()
		return nil, cacheError(base, err)
	}
	return store, nil
}

func makeDirectory(path string) error {
	err := os.Mkdir(path, 0700)
	if errors.Is(err, os.ErrExist) {
		return nil
	}
	return err
}

func directoryInfo(path string) (os.FileInfo, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return nil, fmt.Errorf("unsafe symbolic link at %s", path)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("%s must be a directory", path)
	}
	return info, nil
}

func openDirectory(path string) (*os.File, os.FileInfo, error) {
	dir, err := os.OpenFile(path, os.O_RDONLY|syscall.O_DIRECTORY|syscall.O_NOFOLLOW, 0)
	if err != nil {
		if errors.Is(err, syscall.ELOOP) || errors.Is(err, syscall.ENOTDIR) {
			err = fmt.Errorf("unsafe cache directory or symbolic link: %w", err)
		}
		return nil, nil, err
	}
	info, err := dir.Stat()
	if err != nil {
		dir.Close()
		return nil, nil, err
	}
	return dir, info, nil
}

func sameDirectory(path string, expected os.FileInfo) error {
	info, err := directoryInfo(path)
	if err != nil {
		return err
	}
	if !os.SameFile(info, expected) {
		return fmt.Errorf("cache directory changed at %s", path)
	}
	return nil
}

func (store *cacheStore) checkLocation() error {
	if err := sameDirectory(filepath.Dir(store.dir.Name()), store.parent); err != nil {
		return err
	}
	return sameDirectory(store.dir.Name(), store.info)
}

func lock(dir *os.File, mode int) error {
	for {
		err := syscall.Flock(int(dir.Fd()), mode)
		if !errors.Is(err, syscall.EINTR) {
			return err
		}
	}
}

// Escape uppercase letters so distinct keys stay distinct on case-insensitive
// filesystems. A plus sign cannot occur in a configured key.
func directoryName(key string) string {
	var name strings.Builder
	for _, char := range key {
		if char >= 'A' && char <= 'Z' {
			name.WriteByte('+')
			char += 'a' - 'A'
		}
		name.WriteRune(char)
	}
	return name.String()
}

func ownerRecord(key string, store, entry os.FileInfo) string {
	// Binding the marker to both directories rejects a copied marker or an
	// entry moved in from a different store.
	repo := store.Sys().(*syscall.Stat_t)
	cache := entry.Sys().(*syscall.Stat_t)
	return fmt.Sprintf("%s\nfireweed cache v1\n%d:%d\n%d:%d\n", key, repo.Dev, repo.Ino, cache.Dev, cache.Ino)
}

func (store *cacheStore) checkOwner(entry cacheDirectory) (string, error) {
	if err := store.checkLocation(); err != nil {
		return "", err
	}
	if err := sameDirectory(entry.dir.Name(), entry.info); err != nil {
		return "", err
	}
	file, err := os.OpenFile(filepath.Join(entry.dir.Name(), ownerFile),
		os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if errors.Is(err, os.ErrNotExist) || errors.Is(err, syscall.ELOOP) {
		return "", errUnowned
	}
	if err != nil {
		return "", err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() {
		return "", errUnowned
	}
	record, err := io.ReadAll(io.LimitReader(file, 1024))
	if err != nil {
		return "", err
	}
	key, _, _ := strings.Cut(string(record), "\n")
	if !validKey(key) || directoryName(key) != filepath.Base(entry.dir.Name()) ||
		string(record) != ownerRecord(key, store.info, entry.info) {
		return "", errUnowned
	}
	return key, nil
}

func (store *cacheStore) openEntry(name string) (cacheDirectory, error) {
	path := filepath.Join(store.dir.Name(), name)
	dir, info, err := openDirectory(path)
	if err != nil {
		return cacheDirectory{}, err
	}
	entry := cacheDirectory{dir: dir, info: info}
	entry.key, err = store.checkOwner(entry)
	if err != nil {
		dir.Close()
		return cacheDirectory{}, err
	}
	return entry, nil
}

func (store *cacheStore) writeOwner(entry cacheDirectory) error {
	marker := filepath.Join(entry.dir.Name(), ownerFile)
	file, err := os.OpenFile(marker, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	_, writeErr := file.WriteString(ownerRecord(entry.key, store.info, entry.info))
	if err := errors.Join(writeErr, file.Close()); err != nil {
		return errors.Join(err, os.Remove(marker))
	}
	return nil
}
