package core

type Check interface{}

type CheckHttpBase struct {
	Check
	path     string
	hostname string
	https    bool
}

type HttpBasedCheck interface {
	Path() string
	Hostname() string
	IsHttps() bool
}

func (c *CheckHttpBase) Path() string     { return c.path }
func (c *CheckHttpBase) Hostname() string { return c.hostname }
func (c *CheckHttpBase) IsHttps() bool    { return c.https }

type CheckHttpCode struct {
	CheckHttpBase
	code int32
}

func (c *CheckHttpCode) Code() int32 { return c.code }

type CheckHttpDigest struct {
	CheckHttpBase
	digest []byte
}

func (c *CheckHttpDigest) Digest() []byte { return c.digest }
