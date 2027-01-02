// Package bot plays the puzzle well enough to clear 40 lines. Tests and the example use it.
package bot

import (
	"errors"
	"math"
	"slices"

	"github.com/bpradana/utgard/experimental/arcade/internal/blocks"
)

const (
	maxRotations = 3
	maxShift     = 6
	shifts       = 2*maxShift + 1

	// Common weights for this kind of puzzle.
	heightWeight = -0.51
	linesWeight  = 0.76
	holesWeight  = -0.36
	bumpsWeight  = -0.18
)

// Plan returns moves for new pieces on a board. It places one piece after the other where the board looks best, with
// at most 10 moves for each.
func Plan(board blocks.Board, kinds []uint8) []blocks.Move {
	var plan []blocks.Move

	for _, kind := range kinds {
		moves, next, ok := best(board, kind)
		if !ok {
			break
		}

		plan = append(plan, moves...)
		board = next
	}

	return plan
}

func best(board blocks.Board, kind uint8) ([]blocks.Move, blocks.Board, bool) {
	var (
		found  []blocks.Move
		result blocks.Board
	)

	highest := math.Inf(-1)

	for option := range (maxRotations + 1) * shifts {
		moves := candidate(option/shifts, option%shifts-maxShift)

		next, lines, ok := try(board, kind, moves)
		if !ok {
			continue
		}

		score := rate(next, lines)
		if score > highest {
			highest, found, result = score, moves, next
		}
	}

	return found, result, found != nil
}

func candidate(rotation, shift int) []blocks.Move {
	direction := blocks.Right
	if shift < 0 {
		direction, shift = blocks.Left, -shift
	}

	moves := slices.Repeat([]blocks.Move{blocks.Rotate}, rotation)
	moves = append(moves, slices.Repeat([]blocks.Move{direction}, shift)...)

	return append(moves, blocks.Drop)
}

// try fails when the piece has no room or lands before the last move.
func try(board blocks.Board, kind uint8, moves []blocks.Move) (blocks.Board, int, bool) {
	piece := blocks.Spawn(kind)
	if !board.Fits(piece) {
		return board, 0, false
	}

	for _, move := range moves[:len(moves)-1] {
		if board.Apply(&piece, move) {
			return board, 0, false
		}
	}

	board.Apply(&piece, blocks.Drop)
	lines := board.Land(piece)

	return board, lines, true
}

func rate(board blocks.Board, lines int) float64 {
	total, holes, bumps, previous := 0, 0, 0, -1

	for x := range blocks.Width {
		height, filled := measure(board, x)
		total += height
		holes += height - filled

		if previous >= 0 {
			bumps += max(height-previous, previous-height)
		}

		previous = height
	}

	return heightWeight*float64(total) + linesWeight*float64(lines) + holesWeight*float64(holes) +
		bumpsWeight*float64(bumps)
}

// measure returns the height of a column and the number of its filled cells.
func measure(board blocks.Board, x int) (int, int) {
	height, filled := 0, 0

	for y, row := range board {
		if row&(1<<x) != 0 {
			height = max(height, blocks.Height-y)
			filled++
		}
	}

	return height, filled
}

var errAnswer = errors.New("unexpected board or piece")

// FromAnswer plans from the public answer of the arcade: the rows of the board and the names of the current and the
// next pieces. The current piece must be new, which is true after every plan.
func FromAnswer(rows, names []string) ([]blocks.Move, error) {
	if len(rows) != blocks.Height {
		return nil, errAnswer
	}

	kinds := make([]uint8, len(names))

	for position, name := range names {
		kind := slices.IndexFunc(blocks.Shapes(), func(shape blocks.Shape) bool { return shape.Name == name })
		if kind < 0 {
			return nil, errAnswer
		}

		kinds[position] = uint8(kind) //nolint:gosec // Below 7.
	}

	return Plan(parse(rows), kinds), nil
}

func parse(rows []string) blocks.Board {
	var board blocks.Board

	for y, row := range rows {
		for x, char := range row {
			if char == '#' {
				board[y] |= 1 << x
			}
		}
	}

	return board
}
