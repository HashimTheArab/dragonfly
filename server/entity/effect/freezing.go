package effect

// Freezing describes a client effect whose server-side behaviour is not implemented.
// It has no registered ID, because gophertunnel does not define one yet.
var Freezing freezing

type freezing struct{}

// Metadata returns the effect's name and icon.
func (freezing) Metadata() Metadata {
	return Metadata{Name: "freezing", Icon: "freezing_effect"}
}
