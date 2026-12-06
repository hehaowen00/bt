// Package resume implements the Program Resume Protocol (OSC 7577): with the
// token the terminal gives it, a program tells the terminal how to start it
// again if the terminal restarts while it runs, after a reboot say. See
// RESEARCH.md, "Program resume, OSC 7577".
package resume

import (
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"os"
	"strings"
	"time"
)

// The most argv elements a terminal must accept.
const maxArgs = 64

var token = os.Getenv("OSC7577_TOKEN")

// Report asks the terminal to run this program again with args, in the
// current folder. A later report replaces it. Nothing is sent when the
// terminal gave no token.
func Report(args ...string) {
	if token == "" || len(args)+1 > maxArgs {
		return
	}

	exe, err := os.Executable()
	if err != nil {
		return
	}

	argv := []string{encode(exe)}

	for _, a := range args {
		argv = append(argv, encode(a))
	}

	body := header() + ":argv=" + strings.Join(argv, ",")

	dir, err := os.Getwd()
	if err == nil {
		body += ":cwd=" + encode(dir)
	}

	send(sequence(body, token))
}

// Clear tells the terminal the user ended the program, so it is not run again.
// A program ended by a hang-up or a kill does not clear: that is when the
// terminal is going, and resuming is for.
func Clear() {
	if token == "" {
		return
	}

	send(sequence(header()+":clear=1", token))
}

func header() string {
	return fmt.Sprintf("pid=%d:time=%d", os.Getpid(), time.Now().Unix())
}

func encode(s string) string {
	return base64.StdEncoding.EncodeToString([]byte(s))
}

func sequence(body, token string) string {
	mac := sha256.Sum256([]byte(body + ":" + token))
	return fmt.Sprintf("\x1b]7577;%s:mac=%x\x1b\\", body, mac)
}

// send writes to the controlling terminal, whatever the standard streams are
// pointed at.
func send(seq string) {
	tty, err := os.OpenFile("/dev/tty", os.O_WRONLY, 0)
	if err != nil {
		return
	}

	defer tty.Close()

	_, _ = tty.WriteString(seq)
}
