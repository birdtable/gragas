//go:build race

package plugin

// shippedCompile is the time TestNoLimitRefusesAShippedPlugin gives a compile
// under the race detector, which makes the compiler many times slower: the row
// holds no shipped module to the product's TimeLimit here.
const shippedCompile = shippedLimit
