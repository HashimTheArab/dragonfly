package effect

// Freezing describes a client effect whose server-side behaviour is not implemented.
var Freezing freezing

type freezing struct{}

// Metadata returns the effect's name and icon.
func (freezing) Metadata() Metadata {
	return Metadata{Name: "freezing", Icon: "freezing_effect"}
}
