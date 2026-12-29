package init

// Input is the typed input port for the init plugin.
type Input struct {
	Run bool // start init at once, without waiting for the form
}
