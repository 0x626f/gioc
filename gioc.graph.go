package gioc

import "slices"

type state uint8

const (
	unvisited state = iota
	visiting
	visited
)

// walker configures walk. Nodes are tracked by identity, not by token, so
// distinct nodes that share a token are walked separately.
type walker[T interface {
	comparable
	Tokenized
}] struct {
	// neighbors returns the nodes current depends on.
	neighbors func(current T) ([]T, error)

	// visited, when set, runs once per node after all of its neighbors.
	visited func(current T) error

	// cycle builds the error for a cycle given as tokens, first equal to last.
	cycle func(tokens []Token) error
}

// walk visits every node reachable from roots depth first and reports the
// first cycle it finds.
func walk[T interface {
	comparable
	Tokenized
}](roots []T, config walker[T]) error {
	states := make(map[T]state)
	var path []T

	var visit func(current T) error
	visit = func(current T) error {
		switch states[current] {
		case visited:
			return nil
		case visiting:
			cycle := slices.Concat(path[slices.Index(path, current):], []T{current})
			tokens := make([]Token, len(cycle))
			for index, node := range cycle {
				tokens[index] = node.Token()
			}
			return config.cycle(tokens)
		}

		states[current] = visiting
		path = append(path, current)

		neighbors, err := config.neighbors(current)
		if err != nil {
			return err
		}
		for _, neighbor := range neighbors {
			if err := visit(neighbor); err != nil {
				return err
			}
		}

		path = path[:len(path)-1]
		states[current] = visited

		if config.visited != nil {
			return config.visited(current)
		}
		return nil
	}

	for _, root := range roots {
		if err := visit(root); err != nil {
			return err
		}
	}
	return nil
}
