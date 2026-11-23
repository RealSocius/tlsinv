package describe

// processHints explain process names that do not say what they are. The
// oracle reports the kernel's comm, for apt's transports the method.
var processHints = map[string]string{
	"https": "apt https transport",
	"http":  "apt http transport",
}

func Process(processName string) string {
	if hint, ok := processHints[processName]; ok {
		return processName + " (" + hint + ")"
	}

	return processName
}
