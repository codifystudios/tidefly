package runtime

import (
	"io"
	"time"
)

// Hangup ends the shell of a console. No runtime does so when the connection
// closes, the shell would stay in the container: Ctrl-C gives up what runs in
// it, Ctrl-D then leaves it.
func Hangup(shell io.Writer) {
	if _, err := shell.Write([]byte{0x03}); err != nil {
		return
	}
	// The shell drops what was typed before it is done with the interrupt.
	time.Sleep(100 * time.Millisecond)
	_, _ = shell.Write([]byte{0x04})
}
