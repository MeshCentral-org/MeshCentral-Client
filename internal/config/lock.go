package config

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime/debug"
	"slices"
	"strings"
	"sync"

	"github.com/adrg/xdg"
	"github.com/zalando/go-keyring"
	"golang.org/x/crypto/argon2"
)

// The app password is optional and encrypts the secrets in the keyring, which
// is open to every program of the user's while they're logged in. A random
// data key encrypts them, and is itself kept in the keyring encrypted with a
// key derived from the password. The password isn't stored: the right one is
// the one that opens the data key.
//
// Everything is symmetric (AES-256-GCM, Argon2id), without the public keys a
// quantum computer breaks. What's left to attack is guessing the password on
// a copy of the keyring, which Argon2id makes slow and costly in memory.

const (
	// lockAccount is the data key's keyring entry, there while an app password is set.
	lockAccount = "/lock"
	// sealedPrefix marks an encrypted secret.
	sealedPrefix = "mcc-sealed:"
	lockKDF      = "argon2id"
)

// What a guess at the password costs: the memory in KiB, and passes over it
// by so many threads. About 0.2 s on a desktop. Kept with the data key, so
// they can be raised later.
var (
	lockMemory  uint32 = 256 << 10 // a variable for tests
	lockTime    uint32 = 3
	lockThreads uint8  = 4
)

var (
	ErrLocked = errors.New("the saved logins are locked with the app password")
	// ErrDamaged is of one secret, the others can be fine.
	ErrDamaged = errors.New("a saved login is damaged, or was changed outside the app")
	// ErrUnfinished comes with the new app password in place: the old one no
	// longer works.
	ErrUnfinished    = errors.New("the new app password is set, but not every saved login is encrypted with it yet. That finishes at the next unlock")
	ErrWrongPassword = errors.New("wrong app password")
	// ErrLockMissing is for encrypted secrets without the data key's entry.
	// Saving others in the clear would quietly end the protection.
	ErrLockMissing = errors.New("the saved logins are encrypted, but the app password's keyring entry is gone. If you did not remove it, another program did. They can only be deleted now, in the app or with mcc password --forget")
)

// AskAppPassword is called when a secret is needed while they're locked, to
// ask for the password and Unlock. Without it that's ErrLocked.
var AskAppPassword func() error

// lockEntry is the data key as kept in the keyring. Each change of password
// makes a new one with another ID, so an old password with an old copy of the
// entry doesn't open what's saved since.
type lockEntry struct {
	ID           string
	KDF          string
	Memory, Time uint32
	Threads      uint8
	Salt, Key    []byte
	// Previous is the data key before a change, encrypted with the new one,
	// until every secret is encrypted again.
	Previous []byte `json:",omitempty"`
}

// dataKeys are the data key and the one before it, nil but in between.
type dataKeys struct{ key, previous []byte }

// unlocked are the data keys once the password was given, until the app ends.
var unlocked struct {
	sync.Mutex
	id   string
	keys *dataKeys
}

func setUnlocked(id string, keys *dataKeys) {
	unlocked.Lock()
	defer unlocked.Unlock()
	unlocked.id, unlocked.keys = id, keys
}

func unlockedKeys(id string) *dataKeys {
	unlocked.Lock()
	defer unlocked.Unlock()
	if unlocked.id != id {
		return nil
	}
	return unlocked.keys
}

// keyringSet is a variable for tests, to have it fail.
var keyringSet = keyring.Set

// keyringLockPath is locked while secrets are written, a variable for tests.
var keyringLockPath = filepath.Join(xdg.RuntimeDir, "mcc-keyring.lock")

// exclusively runs f while no other process does, the app and mcc can both
// be writing. Without a place for the lock file it runs f anyway.
func exclusively(f func() error) error {
	if file, err := os.OpenFile(keyringLockPath, os.O_CREATE|os.O_RDWR, 0o600); err == nil {
		defer file.Close() // unlocks it
		flock(file)
	}
	return f()
}

func gcm(key []byte) cipher.AEAD {
	b, err := aes.NewCipher(key)
	if err != nil {
		panic(err) // only for a wrong key length
	}
	g, err := cipher.NewGCMWithRandomNonce(b)
	if err != nil {
		panic(err)
	}
	return g
}

// readLock is keyring.ErrNotFound without an app password.
func readLock() (e lockEntry, err error) {
	v, err := keyring.Get(keyringService, lockAccount)
	if err != nil {
		return e, err
	}
	if err := json.Unmarshal([]byte(v), &e); err != nil {
		return e, fmt.Errorf("the app password's keyring entry is damaged: %w", err)
	}
	if e.KDF != lockKDF {
		return e, errors.New("the app password was set by a newer version of the app")
	}
	if e.Time < 1 || e.Time > 16 || e.Threads < 1 || e.Memory > 1<<20 { // argon2 would panic, or take forever or over 1 GiB
		return e, errors.New("the app password's keyring entry is damaged")
	}
	return e, nil
}

// newLock is an entry for keys, opened by password.
func newLock(keys *dataKeys, password string) lockEntry {
	e := lockEntry{ID: rand.Text(), KDF: lockKDF, Memory: lockMemory, Time: lockTime, Threads: lockThreads, Salt: make([]byte, 16)}
	rand.Read(e.Salt)
	e.Key = gcm(e.passwordKey(password)).Seal(nil, nil, keys.key, []byte(e.ID))
	if keys.previous != nil {
		e.Previous = gcm(keys.key).Seal(nil, nil, keys.previous, []byte("previous "+e.ID))
	}
	return e
}

func (e lockEntry) save() error {
	b, err := json.Marshal(e)
	if err != nil {
		return err
	}
	return keyringSet(keyringService, lockAccount, string(b))
}

func (e lockEntry) passwordKey(password string) []byte {
	defer debug.FreeOSMemory() // the app would hold on to it for minutes
	return argon2.IDKey([]byte(password), e.Salt, e.Time, e.Memory, e.Threads, 32)
}

func (e lockEntry) open(password string) (*dataKeys, error) {
	key, err := gcm(e.passwordKey(password)).Open(nil, nil, e.Key, []byte(e.ID))
	if err != nil {
		return nil, ErrWrongPassword
	}
	keys := &dataKeys{key: key}
	if e.Previous != nil {
		if keys.previous, err = gcm(key).Open(nil, nil, e.Previous, []byte("previous "+e.ID)); err != nil {
			return nil, errors.New("the app password's keyring entry is damaged")
		}
	}
	return keys, nil
}

// HasAppPassword says whether an app password is set.
func HasAppPassword() (bool, error) {
	_, err := readLock()
	if errors.Is(err, keyring.ErrNotFound) {
		return false, checkNotSealed()
	}
	return err == nil, err
}

// Locked says whether the secrets need the app password first. It can become
// so again while running, when another process sets one.
func Locked() bool {
	if _, err := keyring.Get(keyringService, lockAccount); err != nil {
		return false
	}
	e, err := readLock()
	return err != nil || unlockedKeys(e.ID) == nil // Unlock says what's wrong
}

// Unlock opens the secrets for this process. SealLeftovers should follow.
func Unlock(password string) error {
	e, err := readLock()
	if err != nil {
		return err
	}
	keys, err := e.open(password)
	if err != nil {
		return err
	}
	setUnlocked(e.ID, keys)
	return nil
}

// SealLeftovers encrypts the secrets that aren't, or not with the current
// data key: setting, changing or removing the app password was interrupted,
// or a version of the app from before it saved them.
func SealLeftovers() error {
	return exclusively(func() error {
		e, err := readLock()
		if errors.Is(err, keyring.ErrNotFound) {
			return nil
		} else if err != nil {
			return err
		}
		keys := unlockedKeys(e.ID)
		if keys == nil {
			return ErrLocked
		}
		return e.sealAll(keys)
	})
}

// sealAll encrypts every secret with keys' current one, then drops the
// previous.
func (e lockEntry) sealAll(keys *dataKeys) error {
	accounts, err := secretAccounts()
	if err != nil {
		return err
	}
	for _, a := range accounts {
		v, err := keyring.Get(keyringService, a)
		if errors.Is(err, keyring.ErrNotFound) {
			continue
		}
		if err == nil && strings.HasPrefix(v, sealedPrefix) {
			if _, err := unseal(keys.key, a, v); err == nil || keys.previous == nil {
				continue // done, or of a deleted data key
			}
			if v, err = unseal(keys.previous, a, v); err != nil {
				continue
			}
		}
		if err == nil {
			err = keyringSet(keyringService, a, seal(keys.key, a, v))
		}
		if err != nil {
			return fmt.Errorf("unable to encrypt the saved logins: %w", err)
		}
	}
	if e.Previous != nil {
		e.Previous = nil
		if err := e.save(); err != nil {
			return err
		}
	}
	setUnlocked(e.ID, &dataKeys{key: keys.key})
	return nil
}

// LockAgain forgets the data key, the app password is needed again.
func LockAgain() { setUnlocked("", nil) }

// SetAppPassword sets the app password, or changes it from current. Any but
// an empty one will do, see PasswordStrength.
func SetAppPassword(current, password string) error {
	if password == "" {
		return errors.New("the app password is empty")
	}
	return exclusively(func() error {
		keys := &dataKeys{key: make([]byte, 32)}
		rand.Read(keys.key)
		e, err := readLock()
		isNew := errors.Is(err, keyring.ErrNotFound)
		switch {
		case isNew:
			if err := checkNotSealed(); err != nil {
				return err
			}
		case err != nil:
			return err
		default:
			old, err := e.open(current)
			if err != nil {
				return err
			}
			if old.previous != nil { // an interrupted change, there's room for one
				if err := e.sealAll(old); err != nil {
					return err
				}
			}
			keys.previous = old.key
		}
		// The data key first, so what's encrypted can always be read again.
		e = newLock(keys, password)
		if err := e.save(); err != nil {
			return err
		}
		setUnlocked(e.ID, keys)
		if err = e.sealAll(keys); err == nil {
			return nil
		}
		if isNew && unsealAll(keys) == nil && keyring.Delete(keyringService, lockAccount) == nil {
			LockAgain()
			return err
		}
		return fmt.Errorf("%w: %w", ErrUnfinished, err)
	})
}

// RemoveAppPassword puts the secrets back as they were without one.
func RemoveAppPassword(current string) error {
	return exclusively(func() error {
		e, err := readLock()
		if err != nil {
			return err
		}
		keys, err := e.open(current)
		if err != nil {
			return err
		}
		err = unsealAll(keys)
		if err == nil {
			err = keyring.Delete(keyringService, lockAccount)
		}
		if err != nil { // the app password stays, so does the encryption
			e.sealAll(keys)
			return fmt.Errorf("unable to decrypt the saved logins: %w", err)
		}
		LockAgain()
		return nil
	})
}

// ForgetLogins deletes every secret and the app password, for when it's
// forgotten. The profiles stay.
func ForgetLogins() error {
	return exclusively(func() error {
		if err := keyring.DeleteAll(keyringService); err != nil {
			return err
		}
		LockAgain()
		return nil
	})
}

// checkNotSealed is ErrLockMissing if there are encrypted secrets, for when
// there's no app password.
func checkNotSealed() error {
	accounts, err := secretAccounts()
	if err != nil {
		return nil // the keyring says so itself when used
	}
	for _, a := range accounts {
		if v, _ := keyring.Get(keyringService, a); strings.HasPrefix(v, sealedPrefix) {
			return ErrLockMissing
		}
	}
	return nil
}

// secretAccounts are the keyring entries that hold secrets, those of other
// config files' profiles too. The keyring's list misses some names on macOS
// (non-ASCII ones), so this config's profiles are added to it.
func secretAccounts() ([]string, error) {
	accounts, err := keyring.ListUsers(keyringService)
	if err != nil && !errors.Is(err, keyring.ErrNotFound) {
		return nil, fmt.Errorf("unable to list the saved logins: %w", err)
	}
	for _, p := range ListProfiles() {
		for _, kind := range secretKinds {
			accounts = append(accounts, p.account(kind))
		}
	}
	slices.Sort(accounts)
	return slices.DeleteFunc(slices.Compact(accounts), func(a string) bool { return a == lockAccount }), nil
}

// unsealAll decrypts every secret.
func unsealAll(keys *dataKeys) error {
	accounts, err := secretAccounts()
	if err != nil {
		return err
	}
	for _, a := range accounts {
		v, err := keyring.Get(keyringService, a)
		if errors.Is(err, keyring.ErrNotFound) {
			continue
		} else if err != nil {
			return err
		}
		if !strings.HasPrefix(v, sealedPrefix) {
			continue
		}
		plain, err := keys.unseal(a, v)
		if err == nil {
			err = keyringSet(keyringService, a, plain)
		} else { // damaged, or of a deleted data key: never readable again
			err = keyring.Delete(keyringService, a)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// sealedBlock is what secrets are padded to, their length would narrow down
// a password.
const sealedBlock = 64

// seal encrypts account's secret. It only opens as that account's, one
// copied to another profile's entry would go to that profile's server.
func seal(key []byte, account, secret string) string {
	b := append([]byte(secret), 0x80) // ends it, zeros follow
	b = append(b, make([]byte, (sealedBlock-len(b)%sealedBlock)%sealedBlock)...)
	return sealedPrefix + base64.StdEncoding.EncodeToString(gcm(key).Seal(nil, nil, b, []byte(account)))
}

func unseal(key []byte, account, v string) (string, error) {
	b, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(v, sealedPrefix))
	if err == nil {
		b, err = gcm(key).Open(nil, nil, b, []byte(account))
	}
	if err != nil {
		return "", ErrDamaged
	}
	return string(bytes.TrimSuffix(bytes.TrimRight(b, "\x00"), []byte{0x80})), nil
}

func (k *dataKeys) unseal(account, v string) (string, error) {
	plain, err := unseal(k.key, account, v)
	if err != nil && k.previous != nil {
		return unseal(k.previous, account, v)
	}
	return plain, err
}

// currentKeys are nil without an app password. Read from the keyring each
// time, another process may have set, changed or removed it. ask asks for the
// password if it's needed.
func currentKeys(ask bool) (*dataKeys, error) {
	e, err := readLock()
	if errors.Is(err, keyring.ErrNotFound) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	if keys := unlockedKeys(e.ID); keys != nil {
		return keys, nil
	}
	if ask && AskAppPassword != nil {
		if err := AskAppPassword(); err != nil {
			return nil, err
		}
		return currentKeys(false)
	}
	return nil, ErrLocked
}

func getSecret(account string) (string, error) {
	v, err := keyring.Get(keyringService, account)
	if err != nil {
		return "", err
	}
	// Also for one that isn't encrypted: with an app password it should be, and
	// is once unlocked.
	keys, err := currentKeys(true)
	if err != nil {
		return "", err
	}
	if !strings.HasPrefix(v, sealedPrefix) {
		return v, nil
	}
	if keys == nil {
		return "", ErrLockMissing
	}
	return keys.unseal(account, v)
}

func setSecret(account, secret string) error {
	if _, err := currentKeys(true); err != nil { // not while others wait
		return err
	}
	return exclusively(func() error {
		keys, err := currentKeys(false)
		if err != nil {
			return err
		}
		if keys != nil {
			secret = seal(keys.key, account, secret)
		} else if err := checkNotSealed(); err != nil {
			return err
		}
		return keyringSet(keyringService, account, secret)
	})
}

// deleteSecret waits for other processes too: one that has just read the
// secret to encrypt or decrypt it would put it back.
func deleteSecret(account string) error {
	return exclusively(func() error { return keyring.Delete(keyringService, account) })
}
