package mail

import "github.com/oliverhaas/djangogo/internal/mimetypes"

// GuessType returns the MIME type of a file from its name, without
// parameters, as Python's mimetypes.guess_type does, or "" when the
// extension is unknown. The type of "notes.txt.gz" is "text/plain".
func GuessType(filename string) string {
	t, _ := mimetypes.GuessType(filename)
	return t
}
