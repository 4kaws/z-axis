package main

import (
	"fmt"
	"os"
	"strings"
)

func main() {
	data, err := os.ReadFile("book.txt")
	if err != nil {
		panic(err)
	}
	words := strings.Fields(strings.ToLower(string(data)))

	fmt.Println(len(words), "words")
}
