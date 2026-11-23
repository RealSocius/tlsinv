package servers

// FormState is where a form stands after a message.
type FormState int

const (
	FormOpen FormState = iota
	FormClosed
	FormSaved
)
