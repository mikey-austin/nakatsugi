package main

import (
	"os"
	"os/exec"
	"testing"
)

func TestConfigTest(t *testing.T) {
	cases := []struct {
		conf string
		exitCode int
	}{
		{"blah blah", 1},
		{`
myvar = test.com

interval 39 # seconds
timeout 210 # millis
socket "/tmp/my.sock"

# A normal table over multiple lines
table <mytable> { \
    x.org, \
    $myvar, \
}

# A disabled table
table <dtable> disable { $myvar }
`, 0},
	}

	for i, c := range cases {
		cmd := exec.Command("./nakatsugi", "-n", "-f", "/dev/stdin")
		cmd.Stderr = os.Stderr
		cmd.Stdout = os.Stdout
		pipe, _ := cmd.StdinPipe()

		cmd.Start()
		pipe.Write([]byte(c.conf))
		pipe.Close()
		cmd.Wait()

		exitCode := cmd.ProcessState.ExitCode()
		if exitCode != c.exitCode {
			t.Errorf("TestConfigTest[%d]: expected %d exit code, got %d",
				i, c.exitCode, exitCode)
		}
	}
}
