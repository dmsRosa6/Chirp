package auth

import (
	"fmt"
	"strings"

	"github.com/dmsRosa6/Chirp/logging"
	"golang.org/x/crypto/bcrypt"
)

type Authenticator struct {
	skipAuth bool
	filename string
	users    map[string]StoredUser
	log      *logging.Logger
	dummy    StoredUser //Just to run becrypt and dont let quick responses be catched as a not found user
}

func New(skipAuth bool, filename string, log *logging.Logger) *Authenticator {

	filename = strings.Trim(filename, " ")

	users, err := LoadUsers(filename)

	if err != nil {
		msg := fmt.Sprintf("error loading users. err=%s", err)
		log.Error(msg)
	}
	dummy, err := bcrypt.GenerateFromPassword([]byte("dummy"), bcrypt.DefaultCost)

	if err != nil {
		return nil
	}

	return &Authenticator{
		skipAuth: skipAuth,
		filename: filename,
		users:    users,
		log:      log,
		dummy:    StoredUser{string(dummy)},
	}
}

func (a *Authenticator) Required() bool { return !a.skipAuth }

func (a *Authenticator) Check(user, password string) bool {

	if !a.Required() {
		return true
	}

	u, ok := a.users[user]
	hash := []byte(u.HashedPwd)

	if !ok {
		hash = []byte(a.dummy.HashedPwd) // do the same work anyway
	}

	err := bcrypt.CompareHashAndPassword(hash, []byte(password))

	// ok must stay: unknown users are compared against the dummy hash.
	return ok && err == nil
}
