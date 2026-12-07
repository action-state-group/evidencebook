package evidencebook_test

import (
	"os"
	"regexp"
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/action-state-group/evidencebook"
)

// The Goose mailbox keeps a Python copy of MaxReplyBytes. The check lives here,
// not in the Goose job, so a go.mod bump that moves the limit runs it too.
func TestGooseMailboxReplyLimit(t *testing.T) {
	text, err := os.ReadFile("python/examples/goose/nostr_mailbox.py")
	require.NoError(t, err)
	m := regexp.MustCompile(`(?m)^MAX_REPLY_BYTES = (\d+) << (\d+)$`).FindSubmatch(text)
	require.NotNil(t, m, "nostr_mailbox.py no longer defines MAX_REPLY_BYTES as N << M")
	n, err := strconv.Atoi(string(m[1]))
	require.NoError(t, err)
	shift, err := strconv.Atoi(string(m[2]))
	require.NoError(t, err)
	assert.EqualValues(t, evidencebook.MaxReplyBytes, n<<shift)
}
