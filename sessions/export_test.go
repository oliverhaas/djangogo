package sessions

// ErrInvalidKey is the error of a key with characters that generated keys do
// not have.
var ErrInvalidKey = errInvalidKey

// FileStorePath returns the name of the file of a key, as Django's tests call
// _key_to_file.
var FileStorePath = (*FileStore).path

// SignCookiePayload returns a cookie value of the store that carries payload
// as it is, with a valid signature, as Django's tests sign data with the
// TimestampSigner of the session.
var SignCookiePayload = (*SignedCookieStore).signPayload
