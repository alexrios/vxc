package gocache

// FileBuildID returns the build ID that a compiled archive or export file carries in its header.
func FileBuildID(path string) (string, error) { return readBuildID(path) }
