package sdk

// Resource represents a terraform-managed resource identified by its address,
// type, logical name, module path, and provider.
type Resource struct {
	Address      string
	Type         string
	Name         string
	Module       string
	ProviderName string
	Tainted      bool
	// Deposed is the key of a deposed object left at Address; empty for the current object.
	Deposed string
	// Values are the strings among the attributes in state, without the sensitive ones.
	Values []ResourceValue `json:"-"`
}

// ResourceValue is a string inside an attribute of a resource.
type ResourceValue struct {
	Path   string // such as tags.env or rules[0].cidr
	Folded string // the value in lower case, for a search that ignores case
}

// InstanceKey returns the identity of the object this resource describes.
func (r Resource) InstanceKey() InstanceKey {
	return InstanceKey{Address: r.Address, Deposed: r.Deposed}
}

// ResourceDetail is what State shows about one resource.
type ResourceDetail struct {
	// Text is indented JSON, with "(sensitive)" for the hidden values.
	Text string
	// Sensitive names the top-level attributes that hold a sensitive value, sorted.
	Sensitive []string
	// Reveal returns Text with the value of one name of Sensitive. It is a function so
	// that printing a ResourceDetail prints no hidden value.
	Reveal func(name string) string
}
