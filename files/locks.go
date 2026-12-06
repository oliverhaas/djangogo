package files

// LockFlags selects the lock that Lock takes, Django's
// django.core.files.locks flags.
type LockFlags int

const (
	// LockSH is a shared lock, which other shared locks may hold too,
	// Django's LOCK_SH.
	LockSH LockFlags = 1 << iota
	// LockEX is an exclusive lock, Django's LOCK_EX.
	LockEX
	// LockNB makes Lock report false at once where it would wait for
	// another holder; or it with LockSH or LockEX. Django's LOCK_NB.
	LockNB
)
