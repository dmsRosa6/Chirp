package auth

type Authenticator interface {
	Check(user, password string) bool
}

type AcceptAll struct{}

func (AcceptAll) Check(user, password string) bool { return true }
