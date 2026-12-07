package codelang

import "testing"

// Blocks as they appear on a page that shows one algorithm in several
// languages, plus the other things pages put in <pre>.
const (
	pyBubble = `def bubbleSort(arr):
    n = len(arr)
    for i in range(n):
        for j in range(0, n-i-1):
            if arr[j] > arr[j+1]:
                arr[j], arr[j+1] = arr[j+1], arr[j]`
	cppBubble = `#include <bits/stdc++.h>
using namespace std;

void bubbleSort(int arr[], int n)
{
    for (int i = 0; i < n - 1; i++)
        for (int j = 0; j < n - i - 1; j++)
            if (arr[j] > arr[j + 1])
                swap(arr[j], arr[j + 1]);
}`
	javaBubble = `// Optimized implementation of Bubble sort
class GFG {
    static void bubbleSort(int arr[], int n)
    {
        int i, j, temp;
        for (i = 0; i < n - 1; i++) {
            System.out.println(arr[i]);
        }
    }
}`
	jsBubble = `function bubbleSort(arr) {
  for (let i = 0; i < arr.length; i++) {
    console.log(arr[i]);
  }
}`
	goRead = `package main

import (
	"bufio"
	"fmt"
)

func main() {
	scanner := bufio.NewScanner(f)
	fmt.Println(scanner.Text())
}`
	pseudo = `bubbleSort(array)
  for i <- 1 to indexOfLastUnsortedElement-1
    if leftElement > rightElement
      swap leftElement and rightElement
end bubbleSort`
	output = `[11, 12, 22, 25, 34, 64, 90]`
	shell  = `pip install numpy`
	markup = `<div class="code-scroll" style="max-width:100%">x</div>`
	short  = `xs[::-1]`
	repl   = `>>> xs = [0, 10, 20, 40]
>>> xs[::-1]
[40, 20, 10, 0]`
)

func TestFits(t *testing.T) {
	cases := []struct {
		name   string
		code   string
		target string
		want   bool
	}{
		{"python in python", pyBubble, "python", true},
		{"c++ in python", cppBubble, "python", false},
		{"java in python", javaBubble, "python", false},
		{"javascript in python", jsBubble, "python", false},
		{"pseudocode in python", pseudo, "python", false},
		{"output in python", output, "python", false},
		{"a shell command in python", shell, "python", false},
		{"html in python", markup, "python", false},
		{"a short python line", short, "python", true},
		{"a python REPL session", repl, "python", true},
		{"c++ in cpp", cppBubble, "cpp", true},
		{"python in cpp", pyBubble, "cpp", false},
		{"java in javascript", javaBubble, "javascript", false},
		{"javascript in typescript", jsBubble, "typescript", true},
		{"go in go", goRead, "go", true},
		{"go in rust", goRead, "rust", false},
		{"anything when the language is unknown", cppBubble, "", true},
		{"a language without signs keeps its blocks", cppBubble, "elisp", true},
		{"output is never code", output, "", false},
		{"labelled output text", "Sorted array: \n 11 12 22 25 34 64 90", "python", false},
		{"an import line", "import os", "python", true},
	}
	for _, c := range cases {
		if got := Fits(c.code, c.target, ""); got != c.want {
			t.Errorf("%s: Fits = %v, want %v (scores %v)", c.name, got, c.want, Scores(c.code))
		}
	}
}

func TestUnwrap(t *testing.T) {
	broken := "<div class=\"code-scroll\" style=\"overflow-x:auto;\">def f(a, b):\n    return a < b</div>"
	if got := Unwrap(broken, "python"); got != "def f(a, b):\n    return a < b" {
		t.Errorf("Unwrap = %q", got)
	}
	if got := Unwrap(broken, "html"); got != broken {
		t.Error("in HTML the div is the code")
	}
	if got := Unwrap("<div>a</span>", "python"); got != "<div>a</span>" {
		t.Error("only a matching pair is a wrapper")
	}
}

func TestLabels(t *testing.T) {
	for raw, want := range map[string]string{
		"py": "python", "python3": "python", "pycon": "python", "c++": "cpp", "js": "javascript",
		"console": "bash", "output": "output", "none": "", "default": "", "en": "", "": "",
	} {
		if got := Label(raw); got != want {
			t.Errorf("Label(%q) = %q, want %q", raw, got, want)
		}
	}
	// A page's own label wins over the signs.
	if !Fits(short, "python", "python") || Fits(pyBubble, "python", "cpp") || Fits(short, "python", "output") {
		t.Error("labels should decide")
	}
	if !Fits(jsBubble, "typescript", "javascript") {
		t.Error("javascript belongs in a typescript file")
	}
}
