package model

// Host is one host of one server, with what it calls and what calls it.
type Host struct {
	Server, IP, Name string
	Out, In          []Edge
}
