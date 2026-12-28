package config

import (
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"

	"github.com/spf13/viper"
	"github.com/zalando/go-keyring"
)

// Profile is a struct that holds the profile information
type Profile struct {
	Name     string
	Server   string
	Username string
	Password string `json:"-"` // Don't serialize password
	SSO      bool   // log in through the web UI's single sign-on, see GetLoginToken
	// LoginKey is the server's URL login key (loginKey in its domain config),
	// empty without one. It's kept in the keyring like the password.
	LoginKey string `json:"-"`
	// Description is a short free-form note shown next to the name.
	Description string `json:",omitempty"`
	// SecretsErr is why the password or login key couldn't be read, nil if
	// there just is none.
	SecretsErr error `json:"-" mapstructure:"-"`
}

// secretKinds are the secrets a profile can have: password, 2FA cookie, SSO
// login token and login key.
var secretKinds = []string{"", "/2fa", "/sso", "/key"}

// account is where p's secret of kind (see secretKinds) is kept in the
// keyring: with the user and server it belongs to, so a profile of the same
// name in another config file, pointing at another server, doesn't get it.
func (p *Profile) account(kind string) string {
	return p.Name + " (" + p.Username + "@" + p.Server + ")" + kind
}

// GetPassword retrieves password from system keyring
func (p *Profile) GetPassword() (string, error) {
	return keyring.Get(keyringService, p.account(""))
}

// SetPassword stores password in system keyring
func (p *Profile) SetPassword(password string) error {
	return keyring.Set(keyringService, p.account(""), password)
}

// DeletePassword removes password from system keyring
func (p *Profile) DeletePassword() error {
	return keyring.Delete(keyringService, p.account(""))
}

// The 2FA cookie is MeshCentral's "remember this device" cookie, kept in the
// keyring next to the password so later logins skip the token prompt.
func (p *Profile) GetTwoFactorCookie() (string, error) {
	return keyring.Get(keyringService, p.account("/2fa"))
}

func (p *Profile) SetTwoFactorCookie(cookie string) error {
	return keyring.Set(keyringService, p.account("/2fa"), cookie)
}

func (p *Profile) DeleteTwoFactorCookie() error {
	return keyring.Delete(keyringService, p.account("/2fa"))
}

// SSO profiles log in with a MeshCentral login token minted from a browser
// session, stored as "<token user> <token password>" (neither has spaces).
func (p *Profile) GetLoginToken() (user, pass string, err error) {
	t, err := keyring.Get(keyringService, p.account("/sso"))
	if err != nil {
		return "", "", err
	}
	user, pass, _ = strings.Cut(t, " ")
	return user, pass, nil
}

func (p *Profile) SetLoginToken(user, pass string) error {
	return keyring.Set(keyringService, p.account("/sso"), user+" "+pass)
}

func (p *Profile) DeleteLoginToken() error {
	return keyring.Delete(keyringService, p.account("/sso"))
}

// SetLoginKey stores the server's URL login key, "" removes it.
func (p *Profile) SetLoginKey(key string) error {
	if key != "" {
		return keyring.Set(keyringService, p.account("/key"), key)
	}
	if err := keyring.Delete(keyringService, p.account("/key")); !errors.Is(err, keyring.ErrNotFound) {
		return err
	}
	return nil
}

// loadSecrets fills in the password and login key from the keyring.
func (p *Profile) loadSecrets() {
	for _, s := range []struct {
		kind string
		to   *string
	}{{"", &p.Password}, {"/key", &p.LoginKey}} {
		if v, err := keyring.Get(keyringService, p.account(s.kind)); err == nil {
			*s.to = v
		} else if !errors.Is(err, keyring.ErrNotFound) {
			p.SecretsErr = err
		}
	}
}

// keyringVersion 2 keeps secrets by profile, user and server, 1 by profile
// name alone.
const keyringVersion = 2

// entryName matches profile names that read as a current entry's, see account. Migrating those would hand another profile's secrets to the
// server the config file gives this one.
var entryName = regexp.MustCompile(` \(.*@.*\)`)

// migrateKeyring moves the secrets kept by profile name alone to their
// profile's user and server, once. Only for the default config file, the
// one they were saved from: a file passed with -C could otherwise claim them
// for a profile of the same name on another server.
func migrateKeyring() {
	if viper.GetInt("keyring") >= keyringVersion || filepath.Clean(viper.ConfigFileUsed()) != filepath.Clean(DefaultConfigPath) {
		return
	}
	var profiles []Profile
	viper.UnmarshalKey("profiles", &profiles)
	for _, p := range profiles {
		if entryName.MatchString(p.Name) {
			continue
		}
		for _, kind := range []string{"", "/2fa", "/sso"} {
			v, err := keyring.Get(keyringService, p.Name+kind)
			if errors.Is(err, keyring.ErrNotFound) {
				continue
			} else if err != nil {
				return // the keyring is locked or missing, try again next time
			}
			if _, err := keyring.Get(keyringService, p.account(kind)); errors.Is(err, keyring.ErrNotFound) {
				if keyring.Set(keyringService, p.account(kind), v) != nil {
					return
				}
			}
			keyring.Delete(keyringService, p.Name+kind)
		}
	}
	viper.Set("keyring", keyringVersion)
	viper.WriteConfig()
}

// ListProfiles returns the profiles without their secrets.
func ListProfiles() []Profile {
	var profiles []Profile
	viper.UnmarshalKey("profiles", &profiles)
	return profiles
}

func GetDefaultProfile() Profile {
	p, _ := GetProfile(viper.GetString("default_profile"))
	return p
}

// GetProfile returns the profile called name, with its password and login key.
func GetProfile(name string) (Profile, bool) {
	var profiles []Profile
	viper.UnmarshalKey("profiles", &profiles)

	for _, p := range profiles {
		if p.Name == name {
			p.loadSecrets()
			return p, true
		}
	}

	return Profile{}, false
}

func GetDefaultProfileName() string {
	return viper.GetString("default_profile")
}

func SetDefaultProfile(name string, commit bool) error {
	// get profiles from config
	var profiles []Profile
	viper.UnmarshalKey("profiles", &profiles)

	// make sure profile exists
	for _, p := range profiles {
		if p.Name == name {
			viper.Set("default_profile", name)
			if commit {
				viper.WriteConfig()
			}
			return nil
		}
	}
	return &ProfileNotFoundError{name}
}

// AddProfile saves p as a new profile, its password and login key in the keyring.
func AddProfile(p Profile, password string, isDefault bool) (*Profile, error) {
	var profiles []Profile
	viper.UnmarshalKey("profiles", &profiles)
	if slices.ContainsFunc(profiles, func(x Profile) bool { return x.Name == p.Name }) {
		return nil, fmt.Errorf("a profile called %s already exists", p.Name)
	}

	newProfile := Profile{
		Name:        p.Name,
		Server:      p.Server,
		Username:    p.Username,
		SSO:         p.SSO,
		Description: p.Description,
	}

	if password != "" {
		if err := newProfile.SetPassword(password); err != nil {
			return nil, err
		}
	}
	if p.LoginKey != "" {
		if err := newProfile.SetLoginKey(p.LoginKey); err != nil {
			return nil, err
		}
	}

	profiles = append(profiles, newProfile)

	if isDefault {
		viper.Set("default_profile", p.Name)
	}

	viper.Set("profiles", profiles)
	if err := viper.WriteConfig(); err != nil {
		return nil, err
	}

	newProfile.Password, newProfile.LoginKey = password, p.LoginKey // Set for return value
	return &newProfile, nil
}

// UpdateProfile replaces profile oldName with p. An empty password keeps the
// stored one, an empty login key removes it. Secrets follow a rename, but not
// to another server or username: they belong to that account, and whoever can
// edit a profile could have them sent to a server of their own. The default
// profile follows a rename.
func UpdateProfile(oldName string, p Profile, password string, isDefault bool) error {
	profiles := ListProfiles()
	i := slices.IndexFunc(profiles, func(x Profile) bool { return x.Name == oldName })
	if i < 0 {
		return &ProfileNotFoundError{oldName}
	}
	old := profiles[i]
	moved := p.account("") != old.account("") // kept under another keyring entry
	sameAccount := p.Server == old.Server && p.Username == old.Username

	// The new entries, then the config, then the old entries go: a failure
	// on the way loses nothing.
	if password != "" {
		if err := p.SetPassword(password); err != nil {
			return err
		}
	}
	if moved && sameAccount {
		for _, kind := range secretKinds {
			if kind == "/key" || kind == "" && password != "" || kind != "" && p.SSO != old.SSO {
				continue
			}
			v, err := keyring.Get(keyringService, old.account(kind))
			if errors.Is(err, keyring.ErrNotFound) {
				continue
			}
			if err == nil {
				err = keyring.Set(keyringService, p.account(kind), v)
			}
			if err != nil {
				return fmt.Errorf("unable to move the saved login: %w", err)
			}
		}
	}
	if p.LoginKey != "" {
		if err := p.SetLoginKey(p.LoginKey); err != nil {
			return err
		}
	}

	if isDefault || viper.GetString("default_profile") == oldName {
		viper.Set("default_profile", p.Name)
	}
	profiles[i] = Profile{Name: p.Name, Server: p.Server, Username: p.Username, SSO: p.SSO, Description: p.Description}
	viper.Set("profiles", profiles)
	if err := viper.WriteConfig(); err != nil {
		return err
	}

	// Windows' keyring may ignore case, the old entries would be the new ones.
	sameEntries := runtime.GOOS == "windows" && strings.EqualFold(p.account(""), old.account(""))
	switch {
	case moved && !sameEntries:
		return old.deleteSecrets(secretKinds...)
	case p.SSO != old.SSO:
		if err := old.deleteSecrets("/2fa", "/sso"); err != nil {
			return err
		}
	}
	if p.LoginKey == "" {
		return p.deleteSecrets("/key")
	}
	return nil
}

func (p *Profile) deleteSecrets(kinds ...string) error {
	var errs []error
	for _, kind := range kinds {
		if err := keyring.Delete(keyringService, p.account(kind)); err != nil && !errors.Is(err, keyring.ErrNotFound) {
			errs = append(errs, err)
		}
	}
	if len(errs) > 0 {
		return fmt.Errorf("saved logins of profile %s may be left in the keyring: %w", p.Name, errs[0])
	}
	return nil
}

// RemoveProfile removes the profile and its secrets.
func RemoveProfile(name string) error {
	profiles := ListProfiles()
	i := slices.IndexFunc(profiles, func(x Profile) bool { return x.Name == name })
	if i < 0 {
		return &ProfileNotFoundError{name}
	}
	p := profiles[i]
	viper.Set("profiles", slices.Delete(profiles, i, i+1))
	err := viper.WriteConfig()
	if e := p.deleteSecrets(secretKinds...); e != nil && err == nil {
		return fmt.Errorf("the profile is removed, but %w", e)
	}
	return err
}

// MigratePasswords moves passwords an old version left in the config file to
// the keyring.
func MigratePasswords() error {
	var profiles []map[string]any
	viper.UnmarshalKey("profiles", &profiles)
	modified := false
	for _, p := range profiles {
		pwd, _ := p["password"].(string)
		if pwd == "" {
			continue
		}
		name, _ := p["name"].(string)
		server, _ := p["server"].(string)
		username, _ := p["username"].(string)
		prof := Profile{Name: name, Server: server, Username: username}
		if err := prof.SetPassword(pwd); err != nil {
			return err
		}
		delete(p, "password")
		modified = true
	}
	if !modified {
		return nil
	}
	viper.Set("profiles", profiles)
	return viper.WriteConfig()
}

// profile not found error definition
type ProfileNotFoundError struct {
	Name string
}

func (e *ProfileNotFoundError) Error() string {
	return "Profile not found: " + e.Name
}
