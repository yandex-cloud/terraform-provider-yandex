package config

import "fmt"

// MergeProviderAttributes assembles the flat provider schema and rejects duplicate attribute names.
func MergeProviderAttributes[T any](groups ...map[string]T) (map[string]T, error) {
	attributes := make(map[string]T)
	for _, group := range groups {
		for name, attribute := range group {
			if _, exists := attributes[name]; exists {
				return nil, fmt.Errorf("duplicate provider attribute %q", name)
			}
			attributes[name] = attribute
		}
	}
	return attributes, nil
}
