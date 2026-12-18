package token

// Diagnostic retains the source location and category of a parser error.
type Diagnostic struct {
	Pos     Position
	Code    string
	Message string
}

func (d *Diagnostic) Error() string { return d.Message }
