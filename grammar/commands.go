package grammar

// Commands used on the repl
type Command int8

const (
	Chirp Command = iota
	Login
	Ping

	//This are reserved after login
	Create
	Exists
	Pub
	Sub
	Unsub
)
