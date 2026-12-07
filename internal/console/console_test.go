package console

import "testing"

func TestPaste(t *testing.T) {
	tests := []struct {
		name, lang, code, want string
	}{
		{"python session", "python",
			">>> xs = [0, 10, 20, 40]\n>>> list(reversed(xs))\n[40, 20, 10, 0]",
			"xs = [0, 10, 20, 40]\nlist(reversed(xs))\n# [40, 20, 10, 0]"},
		{"python block with continuation", "python",
			">>> for i in range(2):\n...     print(i)\n...\n0\n1\n>>> done = True",
			"for i in range(2):\n    print(i)\n\n# 0\n# 1\ndone = True"},
		{"python traceback", "python",
			">>> int('x')\nTraceback (most recent call last):\nValueError: invalid literal",
			"int('x')\n# Traceback (most recent call last):\n# ValueError: invalid literal"},
		{"ipython", "python",
			"In [1]: def f(x):\n   ...:     return x * 2\n   ...:\n\nIn [2]: f(3)\nOut[2]: 6",
			"def f(x):\n    return x * 2\n\nf(3)\n# Out[2]: 6"},
		{"plain python is left alone", "python", "xs = [1, 2]\nxs.reverse()", ""},
		{"python prompt with unknown language", "", ">>> 1 + 1\n2", "1 + 1\n# 2"},
		{"irb", "ruby",
			"irb(main):001:0> [1, 2].reverse\n=> [2, 1]\nirb(main):002> :ok",
			"[1, 2].reverse\n# => [2, 1]\n:ok"},
		{"pry", "ruby", "[1] pry(main)> 2 + 2\n=> 4", "2 + 2\n# => 4"},
		{"node", "javascript",
			"> [1, 2, 3].reverse()\n[ 3, 2, 1 ]\n> const f = () => {\n... return 1 }",
			"[1, 2, 3].reverse()\n// [ 3, 2, 1 ]\nconst f = () => {\nreturn 1 }"},
		{"a quote in markdown style is not node outside JS", "python", "> not a prompt\nx = 1", ""},
		{"shell", "bash",
			"$ ls -la\ntotal 0\nuser@host:~/src$ echo hi\nhi",
			"ls -la\n# total 0\necho hi\n# hi"},
		{"dollar outside a shell file stays", "python", "$ pip install requests", ""},
		{"powershell", "powershell", "PS C:\\> Get-Date\n\nMonday", "Get-Date\n\n# Monday"},
		{"mysql", "sql",
			"mysql> SELECT 1\n    -> + 1;\n+-------+\n| 1 + 1 |",
			"SELECT 1\n+ 1;\n-- +-------+\n-- | 1 + 1 |"},
		{"psql", "sql", "postgres=# SELECT now();\n now", "SELECT now();\n--  now"},
		{"ghci", "haskell", "ghci> map (+1) [1,2]\n[2,3]\nPrelude> 1", "map (+1) [1,2]\n-- [2,3]\n1"},
		{"haskell code is not a prompt", "haskell", "Maybe>>= f", ""},
		{"r", "r", "> x <- c(1, 2)\n> rev(x)\n[1] 2 1", "x <- c(1, 2)\nrev(x)\n# [1] 2 1"},
		{"iex", "elixir", "iex(1)> Enum.reverse([1, 2])\n[2, 1]", "Enum.reverse([1, 2])\n# [2, 1]"},
		{"kotlin uses its own comments", "kotlin", ">>> listOf(1, 2).reversed()\nres0: [2, 1]", "listOf(1, 2).reversed()\n// res0: [2, 1]"},
		{"leading blank lines", "python", "\n\n>>> 1\n1\n\n", "1\n# 1"},
		{"windows line endings", "python", ">>> 1\r\n1\r\n", "1\n# 1"},
		{"output only", "python", "[40, 20, 10, 0]", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Paste(tt.code, tt.lang); got != tt.want {
				t.Errorf("Paste(%q, %q)\n got: %q\nwant: %q", tt.code, tt.lang, got, tt.want)
			}
		})
	}
}
