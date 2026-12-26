package conf

type (
	// Option defines the method to customize the config options.
	Option func(opt *options)

	options struct {
		env bool
	}
)

// UseEnv expands $NAME and ${NAME} references outside configuration comments.
// Use $$ for a literal dollar. Referencing an unset variable returns an error.
func UseEnv() Option {
	return func(opt *options) {
		opt.env = true
	}
}
