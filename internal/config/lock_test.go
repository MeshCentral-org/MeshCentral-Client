package config

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/zalando/go-keyring"
)

func lockTest(t *testing.T) Profile {
	LockAgain()
	memory := lockMemory
	lockMemory = 64
	lockPath := keyringLockPath
	keyringLockPath = filepath.Join(t.TempDir(), "lock")
	t.Cleanup(func() {
		lockMemory = memory
		keyringLockPath = lockPath
		AskAppPassword = nil
		LockAgain()
	})
	return savedProfile(t)
}

// The app password encrypts every secret, other config files' too, and
// removing it puts them back.
func TestAppPassword(t *testing.T) {
	p := lockTest(t)
	other := Profile{Name: "other", Server: "other.example.com", Username: "bob"} // of another config file
	other.SetPassword("pw2")
	all := map[string]string{p.account(""): "pw1", p.account("/2fa"): "cookie1", p.account("/sso"): "~t:u tp", p.account("/key"): "key1", other.account(""): "pw2"}

	if err := SetAppPassword("", ""); err == nil {
		t.Error("took an empty password")
	}
	if on, err := HasAppPassword(); on || err != nil || Locked() {
		t.Errorf("before one is set: %v, %v, locked %v", on, err, Locked())
	}
	if err := SetAppPassword("", "correct horse"); err != nil {
		t.Fatal(err)
	}
	for a, plain := range all {
		if v := raw(t, a); !strings.HasPrefix(v, sealedPrefix) || strings.Contains(v, plain) {
			t.Errorf("%q kept as %q", a, v)
		}
		if v, err := getSecret(a); v != plain || err != nil {
			t.Errorf("%q reads %q, %v", a, v, err)
		}
	}
	if strings.Contains(raw(t, lockAccount), "correct horse") {
		t.Error("the password is in the keyring")
	}

	// Another process, without the password.
	LockAgain()
	if _, err := p.GetPassword(); !errors.Is(err, ErrLocked) || !Locked() {
		t.Errorf("locked, reading returned %v", err)
	}
	if err := p.SetPassword("x"); !errors.Is(err, ErrLocked) {
		t.Errorf("locked, writing returned %v", err)
	}
	if err := UpdateProfile(p.Name, Profile{Name: "new", Server: p.Server, Username: p.Username}, "", false); !errors.Is(err, ErrLocked) {
		t.Errorf("locked, renaming returned %v", err)
	}
	if err := Unlock("wrong password"); !errors.Is(err, ErrWrongPassword) || !Locked() {
		t.Errorf("a wrong password returned %v", err)
	}
	AskAppPassword = func() error { return Unlock("correct horse") }
	if got, _ := GetProfile(p.Name); got.Password != "pw1" || got.LoginKey != "key1" {
		t.Errorf("after asking, %+v", got)
	}
	AskAppPassword = nil

	// A new password opens the same secrets, the old one no longer does.
	if err := SetAppPassword("wrong password", "battery staple"); !errors.Is(err, ErrWrongPassword) {
		t.Errorf("changing from a wrong password returned %v", err)
	}
	if err := SetAppPassword("correct horse", "battery staple"); err != nil {
		t.Fatal(err)
	}
	LockAgain()
	if Unlock("correct horse") == nil || Unlock("battery staple") != nil {
		t.Error("the change of password didn't take")
	}
	if err := UpdateProfile(p.Name, Profile{Name: "new", Server: p.Server, Username: p.Username, LoginKey: "key1"}, "", false); err != nil {
		t.Fatal(err)
	}
	delete(all, p.account(""))
	p.Name = "new"
	if pw, err := p.GetPassword(); pw != "pw1" || err != nil || !strings.HasPrefix(raw(t, p.account("")), sealedPrefix) {
		t.Errorf("after a rename, %q, %v", pw, err)
	}

	// A secret copied to another profile's entry would go to its server.
	keyring.Set(keyringService, other.account(""), raw(t, p.account("")))
	if pw, err := other.GetPassword(); err == nil {
		t.Errorf("another profile's secret read as %q", pw)
	}
	other.SetPassword("pw2")

	if err := RemoveAppPassword("wrong password"); !errors.Is(err, ErrWrongPassword) {
		t.Errorf("removing with a wrong password returned %v", err)
	}
	if err := RemoveAppPassword("battery staple"); err != nil {
		t.Fatal(err)
	}
	for a, plain := range map[string]string{p.account(""): "pw1", p.account("/2fa"): "cookie1", p.account("/sso"): "~t:u tp", p.account("/key"): "key1", other.account(""): "pw2"} {
		if v := raw(t, a); v != plain {
			t.Errorf("removed, %q is %q", a, v)
		}
	}
}

// Another process can remove the app password or set a new one meanwhile,
// what this one saves then has to stay readable.
func TestAppPasswordChangedElsewhere(t *testing.T) {
	p := lockTest(t)
	if err := SetAppPassword("", "correct horse"); err != nil {
		t.Fatal(err)
	}
	e, _ := readLock()
	key := unlockedKeys(e.ID)
	RemoveAppPassword("correct horse")
	setUnlocked(e.ID, key) // as a process still running with it
	if err := p.SetPassword("pw3"); err != nil || raw(t, p.account("")) != "pw3" {
		t.Errorf("saved %q, %v", raw(t, p.account("")), err)
	}
	SetAppPassword("", "battery staple")
	setUnlocked(e.ID, key)
	if err := p.SetPassword("pw4"); !errors.Is(err, ErrLocked) || !Locked() {
		t.Errorf("saved with the old key: %v", err)
	}
}

// A forgotten password takes the logins with it, not the profiles.
func TestForgetLogins(t *testing.T) {
	p := lockTest(t)
	SetAppPassword("", "correct horse")
	LockAgain()
	if err := ForgetLogins(); err != nil {
		t.Fatal(err)
	}
	if got, ok := GetProfile(p.Name); !ok || got.Password != "" || Locked() {
		t.Errorf("left %+v, locked %v", got, Locked())
	}
	if err := p.SetPassword("pw5"); err != nil || raw(t, p.account("")) != "pw5" {
		t.Errorf("saving after it: %v", err)
	}
	// A damaged entry asks too, rather than logging in without a password.
	for _, v := range []string{"{", `{"KDF":"argon2id"}`, `{"KDF":"argon2id","Time":4000000000,"Threads":4}`, `{"KDF":"argon2id","Time":3,"Threads":4,"Memory":4000000000}`} {
		keyring.Set(keyringService, lockAccount, v)
		if !Locked() || Unlock("correct horse") == nil {
			t.Errorf("a damaged entry %s passed for none", v)
		}
	}
}

// An old copy of the keyring with the old app password opens nothing saved
// after a change, and putting the old entry back doesn't bring it back.
func TestChangeRevokesOldPassword(t *testing.T) {
	p := lockTest(t)
	SetAppPassword("", "old password")
	stolen := raw(t, lockAccount)
	if err := SetAppPassword("old password", "new password"); err != nil {
		t.Fatal(err)
	}
	p.SetPassword("pw2")
	if e, _ := readLock(); e.Previous != nil {
		t.Error("the old data key is still kept")
	}
	keyring.Set(keyringService, lockAccount, stolen)
	LockAgain()
	if err := Unlock("old password"); err != nil {
		t.Fatal(err)
	}
	for _, kind := range secretKinds {
		if v, err := getSecret(p.account(kind)); err == nil {
			t.Errorf("%q still opens: %q", kind, v)
		}
	}
}

// One left in the clear isn't used without the app password either, so mcc
// asks for it and encrypts the login.
func TestLeftoverNeedsPassword(t *testing.T) {
	p := lockTest(t)
	SetAppPassword("", "correct horse")
	keyring.Set(keyringService, p.account(""), "pw1")
	LockAgain()
	if v, err := getSecret(p.account("")); !errors.Is(err, ErrLocked) {
		t.Errorf("read %q, %v while locked", v, err)
	}
}

// Setting or changing the app password can stop halfway, the next unlock
// finishes it. Nothing is lost or stays in the clear.
func TestInterruptedSeal(t *testing.T) {
	p := lockTest(t)
	want := map[string]string{"": "pw1", "/2fa": "cookie1", "/sso": "~t:u tp", "/key": "key1"}
	check := func(when string) {
		t.Helper()
		LockAgain()
		if err := Unlock("correct horse"); err != nil {
			t.Fatal(when, err)
		}
		for kind, plain := range want { // readable before it's finished too
			if v, err := getSecret(p.account(kind)); v != plain {
				t.Errorf("%s, %q reads %q, %v", when, kind, v, err)
			}
		}
		if err := SealLeftovers(); err != nil {
			t.Fatal(when, err)
		}
		e, _ := readLock()
		if e.Previous != nil {
			t.Errorf("%s, the old data key is still kept", when)
		}
		for kind, plain := range want {
			v := raw(t, p.account(kind))
			if got, _ := unseal(unlockedKeys(e.ID).key, p.account(kind), v); got != plain {
				t.Errorf("%s, %q kept as %.30q", when, kind, v)
			}
		}
	}
	first := &dataKeys{key: make([]byte, 32)}
	newLock(first, "correct horse").save()
	keyring.Set(keyringService, p.account("/2fa"), seal(first.key, p.account("/2fa"), "cookie1")) // got this far
	check("setting")

	e, _ := readLock()
	old := unlockedKeys(e.ID)
	next := &dataKeys{key: []byte(strings.Repeat("k", 32)), previous: old.key}
	newLock(next, "correct horse").save()
	keyring.Set(keyringService, p.account(""), seal(next.key, p.account(""), "pw1"))
	check("changing")

	keyring.Set(keyringService, p.account(""), "pw1")
	check("saved by an older version")
}

// Without the data key's entry, logins aren't quietly saved in the clear.
func TestLockEntryRemoved(t *testing.T) {
	p := lockTest(t)
	SetAppPassword("", "correct horse")
	keyring.Delete(keyringService, lockAccount)
	LockAgain()
	if on, err := HasAppPassword(); on || !errors.Is(err, ErrLockMissing) {
		t.Errorf("set %v, %v", on, err)
	}
	if got, _ := GetProfile(p.Name); got.Password != "" || !errors.Is(got.SecretsErr, ErrLockMissing) {
		t.Errorf("read %+v", got)
	}
	if err := p.SetPassword("pw2"); !errors.Is(err, ErrLockMissing) {
		t.Errorf("saving returned %v", err)
	}
	if err := SetAppPassword("", "another one"); !errors.Is(err, ErrLockMissing) {
		t.Errorf("setting another returned %v", err)
	}
	if err := ForgetLogins(); err != nil || p.SetPassword("pw2") != nil {
		t.Errorf("after deleting them: %v", err)
	}
}

// Secrets have lengths of whole blocks, a password's own would help guess it.
func TestSealHidesLength(t *testing.T) {
	key := make([]byte, 32)
	for _, s := range []string{"", "a", "a\x00", "a\x80\x00", strings.Repeat("x", 63), strings.Repeat("x", 64), strings.Repeat("x", 200)} {
		v := seal(key, "a", s)
		if got, err := unseal(key, "a", v); got != s || err != nil {
			t.Errorf("%q came back as %q, %v", s, got, err)
		}
		if _, err := unseal(key, "b", v); err == nil {
			t.Errorf("%q opened as another account's", s)
		}
	}
	if len(seal(key, "a", "short")) != len(seal(key, "a", "a much longer password, by far")) {
		t.Error("the length shows")
	}
}

// failSet has the nth keyring write from now fail, and those after it if
// forever.
func failSet(t *testing.T, n int, forever bool) {
	keyringSet = func(service, account, v string) error {
		if n--; n == 0 || forever && n < 0 {
			return errors.New("keyring gone")
		}
		return keyring.Set(service, account, v)
	}
	t.Cleanup(func() { keyringSet = keyring.Set })
}

// A change that fails halfway says the new password is the one to use, one
// taken for refused would end in "Forgot password".
func TestUnfinishedChange(t *testing.T) {
	work := lockTest(t)
	SetAppPassword("", "old password")
	failSet(t, 3, true)
	if err := SetAppPassword("old password", "new password"); !errors.Is(err, ErrUnfinished) {
		t.Errorf("failed with %v", err)
	}
	keyringSet = keyring.Set
	LockAgain()
	if err := Unlock("new password"); err != nil {
		t.Error(err)
	}
	if err := SealLeftovers(); err != nil {
		t.Error(err)
	}
	if p, _ := GetProfile(work.Name); p.Password != "pw1" || p.LoginKey != "key1" {
		t.Errorf("left with %+v", p)
	}
}

// Setting the first one can still be taken back.
func TestFailedSet(t *testing.T) {
	p := lockTest(t)
	failSet(t, 3, false)
	if err := SetAppPassword("", "correct horse"); err == nil || errors.Is(err, ErrUnfinished) {
		t.Errorf("failed with %v", err)
	}
	if on, _ := HasAppPassword(); on || raw(t, p.account("")) != "pw1" {
		t.Errorf("app password %v, login kept as %q", on, raw(t, p.account("")))
	}
}

// A failed removal leaves the app password on, and nothing in the clear.
func TestFailedRemove(t *testing.T) {
	p := lockTest(t)
	SetAppPassword("", "correct horse")
	failSet(t, 3, false)
	if err := RemoveAppPassword("correct horse"); err == nil {
		t.Error("removed")
	}
	for _, kind := range secretKinds {
		if v := raw(t, p.account(kind)); !strings.HasPrefix(v, sealedPrefix) {
			t.Errorf("%q left as %q", kind, v)
		}
	}
}

// Another process encrypting or decrypting the secret has read it already and
// writes it back, so deleting waits for it.
func TestDeleteWaits(t *testing.T) {
	p := lockTest(t)
	done := make(chan error, 1)
	exclusively(func() error {
		go func() { done <- p.DeletePassword() }()
		select {
		case <-done:
			t.Fatal("deleted meanwhile")
		case <-time.After(100 * time.Millisecond):
		}
		return nil
	})
	if err := <-done; err != nil {
		t.Error(err)
	}
	if _, err := keyring.Get(keyringService, p.account("")); !errors.Is(err, keyring.ErrNotFound) {
		t.Errorf("came back: %v", err)
	}
}

// A 2FA cookie that can't be read doesn't hold up a rename, a password does.
func TestRenameDamaged(t *testing.T) {
	p := lockTest(t)
	SetAppPassword("", "correct horse")
	keyring.Set(keyringService, p.account("/2fa"), sealedPrefix+"AAAA")
	renamed := Profile{Name: "office", Server: p.Server, Username: p.Username, LoginKey: "key1"}
	if err := UpdateProfile(p.Name, renamed, "", false); err != nil {
		t.Fatal(err)
	}
	if got, _ := GetProfile("office"); got.Password != "pw1" {
		t.Errorf("renamed to %+v", got)
	}
	keyring.Set(keyringService, renamed.account(""), sealedPrefix+"AAAA")
	if err := UpdateProfile("office", p, "", false); !errors.Is(err, ErrDamaged) {
		t.Errorf("lost the password with %v", err)
	}
}
