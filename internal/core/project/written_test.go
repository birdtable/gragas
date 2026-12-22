package project_test

// written is a renderer's bytes, for a model that renders.
func written(data []byte, err error) []byte {
	if err != nil {
		panic(err)
	}
	return data
}
