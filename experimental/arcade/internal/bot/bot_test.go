package bot_test

import (
	"strconv"
	"testing"

	"github.com/bpradana/utgard/experimental/arcade/internal/blocks"
	"github.com/bpradana/utgard/experimental/arcade/internal/bot"
)

func TestEveryGameCanBeWon(t *testing.T) {
	t.Parallel()

	const groups, seeds = 8, 25

	for group := range uint64(groups) {
		t.Run(strconv.FormatUint(group, 10), func(t *testing.T) {
			t.Parallel()

			for offset := range uint64(seeds) {
				checkSeed(t, group*seeds+offset)
			}
		})
	}
}

func checkSeed(t *testing.T, seed uint64) {
	t.Helper()

	if lines, moves := finish(seed); lines < 40 || moves > 1500 {
		t.Errorf("seed %d: %d lines with %d moves", seed, lines, moves)
	}
}

func finish(seed uint64) (uint32, int) {
	game := blocks.New(seed)
	played := 0

	for game.Lines < 40 {
		for _, move := range bot.Plan(game.Board, append([]uint8{game.Piece.Kind}, game.Next()...)) {
			played++

			if !game.Play(move) {
				return game.Lines, played
			}
		}
	}

	return game.Lines, played
}
