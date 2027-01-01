# 2048 for a terminal. It has no save file and no undo: the board, the score and
# the dice live only in this process's memory.
import os, random, sys, termios, time, tty

STARTED = time.strftime("%H:%M:%S")
KEYS = {"h": 0, "k": 1, "l": 2, "j": 3}  # left, up, right, down


class Game:
    def __init__(self):
        self.board, self.score, self.moves = [[0] * 4 for _ in range(4)], 0, 0
        self.add()
        self.add()

    def add(self):
        free = [(r, c) for r in range(4) for c in range(4) if not self.board[r][c]]
        r, c = random.choice(free)
        self.board[r][c] = 4 if random.random() < 0.1 else 2

    def push(self, way):
        rows = {0: self.board, 2: [row[::-1] for row in self.board],
                1: [list(c) for c in zip(*self.board)], 3: [list(c)[::-1] for c in zip(*self.board)]}[way]
        out, gain = [], 0
        for row in rows:
            tiles, done = [n for n in row if n], []
            while tiles:
                n = tiles.pop(0)
                if tiles and tiles[0] == n:
                    tiles.pop(0)
                    n *= 2
                    gain += n
                done.append(n)
            out.append(done + [0] * (4 - len(done)))
        if way in (2, 3):
            out = [row[::-1] for row in out]
        if way in (1, 3):
            out = [list(c) for c in zip(*out)]
        return out, gain

    def over(self):
        return all(self.push(way)[0] == self.board for way in range(4))

    def play(self, way):
        board, gain = self.push(way)
        if board == self.board:
            return False
        self.board, self.score, self.moves = board, self.score + gain, self.moves + 1
        self.add()
        return True

    def screen(self, keys=0):
        lines = [f"score {self.score}   moves {self.moves}   keys {keys}", f"pid {os.getpid()}   started {STARTED}", ""]
        for row in self.board:
            lines += ["".join(f"{n or '.':>7}" for n in row), ""]
        return lines + ["GAME OVER" if self.over() else "h left   j down   k up   l right"]


def main():
    if len(sys.argv) > 1:
        random.seed(sys.argv[1])  # only the tests choose the dice
    game, keys = Game(), 0
    old = termios.tcgetattr(0) if os.isatty(0) else None
    if old:
        tty.setcbreak(0)
    try:
        while True:
            sys.stdout.write("\x1b[H\x1b[2J" + "\n".join(game.screen(keys)))
            sys.stdout.flush()
            key = sys.stdin.read(1)
            if not key:
                return
            keys += 1
            if key in KEYS:
                game.play(KEYS[key])
    finally:
        if old:
            termios.tcsetattr(0, termios.TCSADRAIN, old)


if __name__ == "__main__":
    main()
