package validate_test

import "github.com/birdtable/gragas/internal/model"

// Handbook is a method of kit.Session this package does not draw through.
func (s *session) Handbook(string) (model.Handbook, bool, error) { return model.Handbook{}, false, nil }
