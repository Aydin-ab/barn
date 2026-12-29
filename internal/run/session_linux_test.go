package run

import (
	"fmt"
	"os"
	"strconv"
	"strings"
)

// sessionOf is pid's session, from /proc/<pid>/stat: the fourth field after the command name in parentheses.
func sessionOf(pid int) (int, error) {
	b, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
	if err != nil {
		return 0, err
	}
	s := string(b)
	fields := strings.Fields(s[strings.LastIndexByte(s, ')')+1:])
	if len(fields) < 4 {
		return 0, fmt.Errorf("short %s", s)
	}
	return strconv.Atoi(fields[3])
}
