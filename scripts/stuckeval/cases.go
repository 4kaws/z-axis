package main

// The cases: code someone has written so far, the cursor (‸ marks it and
// is removed), the question they'd type when stuck, and what a fitting
// answer contains. Good is decided before any run: it describes code that
// solves the missing step for this code, not just any code on the topic
// (for a recursive Fibonacci, a cache, not a rewrite as a loop).
type evalCase struct {
	Name     string
	Lang     string
	Question string
	Code     string
	Good     string // a regular expression over a result's code
}

var cases = []evalCase{
	// Python -----------------------------------------------------------------
	{
		Name: "py-fib-fast", Lang: "python", Question: "I'm stuck making my fibonacci fast",
		Code: `import sys

def fib(n):
    if n < 2:
        return n
    return fib(n - 1) + fib(n - 2)‸


if __name__ == "__main__":
    print(fib(int(sys.argv[1])))
`,
		Good: `lru_cache|@cache\b|@memoize|memo\[|memo\.get|in memo|cache\[|in cache`,
	},
	{
		Name: "py-pandas-dedupe", Lang: "python", Question: "remove the duplicates but keep the newest one",
		Code: `import pandas as pd

def load_orders(path):
    orders = pd.read_csv(path, parse_dates=["created_at"])
    orders = orders.dropna(subset=["customer_id"])
    ‸
    return orders
`,
		Good: `drop_duplicates\([^)]*keep\s*=`,
	},
	{
		Name: "py-requests-retry", Lang: "python", Question: "how do I retry when it fails",
		Code: `import requests

API = "https://api.example.com"

def get_invoice(invoice_id):
    resp = requests.get(f"{API}/invoices/{invoice_id}", timeout=10)‸
    resp.raise_for_status()
    return resp.json()
`,
		Good: `HTTPAdapter|Retry\(|@retry|tenacity|backoff`,
	},
	{
		Name: "py-argparse-subcommands", Lang: "python", Question: "add a second command like git does",
		Code: `import argparse

def main():
    parser = argparse.ArgumentParser(prog="notes")
    parser.add_argument("text", help="the note to save")
    parser.add_argument("--tag", action="append")
    ‸
    args = parser.parse_args()
    save(args.text, args.tag)
`,
		Good: `add_subparsers`,
	},
	{
		Name: "py-asyncio-gather", Lang: "python", Question: "make these run at the same time",
		Code: `import asyncio
import aiohttp

async def fetch(session, url):
    async with session.get(url) as resp:
        return await resp.text()

async def main(urls):
    async with aiohttp.ClientSession() as session:
        pages = []
        for url in urls:
            pages.append(await fetch(session, url))‸
        return pages
`,
		Good: `asyncio\.gather|create_task|TaskGroup|as_completed`,
	},
	{
		Name: "py-json-datetime", Lang: "python", Question: "it says Object of type datetime is not JSON serializable",
		Code: `import json
from datetime import datetime

def save_event(path, name):
    event = {"name": name, "at": datetime.now()}
    with open(path, "w") as f:
        json.dump(event, f)‸
`,
		Good: `default\s*=|JSONEncoder|isoformat`,
	},
	{
		Name: "py-sqlite-many", Lang: "python", Question: "this is really slow for 100k rows",
		Code: `import sqlite3

def store(rows):
    conn = sqlite3.connect("readings.db")
    cur = conn.cursor()
    for row in rows:
        cur.execute("INSERT INTO readings VALUES (?, ?, ?)", row)‸
        conn.commit()
    conn.close()
`,
		Good: `executemany`,
	},
	{
		Name: "py-flask-json", Lang: "python", Question: "how do I read the data the client sent",
		Code: `from flask import Flask, jsonify

app = Flask(__name__)

@app.route("/api/notes", methods=["POST"])
def create_note():
    ‸
    return jsonify({"ok": True}), 201
`,
		Good: `request\.get_json|request\.json\b`,
	},

	// JavaScript and TypeScript ---------------------------------------------
	{
		Name: "js-fetch-timeout", Lang: "javascript", Question: "give up if it takes too long",
		Code: `async function getProfile(userId) {
  const res = await fetch(` + "`/api/users/${userId}`" + `);‸
  if (!res.ok) throw new Error(res.statusText);
  return res.json();
}
`,
		Good: `AbortController|AbortSignal\.timeout|Promise\.race`,
	},
	{
		Name: "js-debounce", Lang: "javascript", Question: "stop it firing on every keystroke",
		Code: `const box = document.querySelector("#search");

box.addEventListener("input", (e) => {
  searchProducts(e.target.value);‸
});
`,
		Good: `clearTimeout|debounce`,
	},
	{
		Name: "jsx-react-load", Lang: "javascript", Question: "load the data when the component shows up",
		Code: `import React, { useState } from "react";

export default function OrderList() {
  const [orders, setOrders] = useState([]);
  ‸
  return <ul>{orders.map((o) => <li key={o.id}>{o.title}</li>)}</ul>;
}
`,
		Good: `useEffect\(`,
	},
	{
		Name: "js-node-big-file", Lang: "javascript", Question: "the file is 5GB and it crashes",
		Code: `const fs = require("fs");

function countErrors(logPath) {
  const text = fs.readFileSync(logPath, "utf8");‸
  return text.split("\n").filter((l) => l.includes("ERROR")).length;
}
`,
		Good: `createReadStream|readline\.createInterface|for await`,
	},
	{
		Name: "js-express-cors", Lang: "javascript", Question: "the browser blocks my requests from another port",
		Code: `const express = require("express");
const app = express();

app.use(express.json());
‸
app.get("/api/items", (req, res) => res.json(items));
app.listen(3000);
`,
		Good: `cors\(|Access-Control-Allow-Origin`,
	},
	{
		Name: "ts-sort-two-keys", Lang: "typescript", Question: "sort them by age and then by name",
		Code: `interface Person {
  name: string;
  age: number;
}

function roster(people: Person[]): Person[] {
  ‸
  return people;
}
`,
		Good: `sort\([\s\S]*(\|\||localeCompare)`,
	},

	// Go ---------------------------------------------------------------------
	{
		Name: "go-http-timeout", Lang: "go", Question: "it hangs forever sometimes",
		Code: `package feeds

import (
	"io"
	"net/http"
)

func download(url string) ([]byte, error) {
	resp, err := http.Get(url)‸
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	return io.ReadAll(resp.Body)
}
`,
		Good: `Timeout:|context\.WithTimeout|SetDeadline`,
	},
	{
		Name: "go-bounded-workers", Lang: "go", Question: "do these in parallel but at most 5 at once",
		Code: `package crawl

func crawlAll(urls []string) []Page {
	var pages []Page
	for _, u := range urls {
		pages = append(pages, crawl(u))‸
	}
	return pages
}
`,
		Good: `make\(chan [^,]+, *\w+\)|SetLimit|semaphore|for i := 0; i < \w+; i\+\+ \{\s*(wg\.Add|go )`,
	},
	{
		Name: "go-json-strict", Lang: "go", Question: "fail if the JSON has fields I don't know about",
		Code: `package config

import (
	"encoding/json"
	"os"
)

type Config struct {
	Port int    ` + "`json:\"port\"`" + `
	Host string ` + "`json:\"host\"`" + `
}

func Load(path string) (Config, error) {
	var c Config
	data, err := os.ReadFile(path)
	if err != nil {
		return c, err
	}
	err = json.Unmarshal(data, &c)‸
	return c, err
}
`,
		Good: `DisallowUnknownFields`,
	},
	{
		Name: "go-read-lines", Lang: "go", Question: "read it line by line instead of all at once",
		Code: `package stats

import (
	"os"
	"strings"
)

func countLines(path string) (int, error) {
	data, err := os.ReadFile(path)‸
	if err != nil {
		return 0, err
	}
	return len(strings.Split(string(data), "\n")), nil
}
`,
		Good: `bufio\.NewScanner|bufio\.NewReader|ReadString\(`,
	},
	{
		Name: "go-sort-structs", Lang: "go", Question: "sort them newest first",
		Code: `package blog

import "time"

type Post struct {
	Title     string
	Published time.Time
}

func latest(posts []Post) []Post {
	‸
	return posts
}
`,
		Good: `sort\.Slice|slices\.SortFunc|sort\.Sort\(`,
	},

	// Java, Rust, C# ---------------------------------------------------------
	{
		Name: "java-read-file", Lang: "java", Question: "is there a simpler way to read the whole file",
		Code: `import java.io.FileReader;
import java.io.IOException;

public class Loader {
    static String load(String path) throws IOException {
        StringBuilder sb = new StringBuilder();
        try (FileReader r = new FileReader(path)) {
            int c;
            while ((c = r.read()) != -1) sb.append((char) c);‸
        }
        return sb.toString();
    }
}
`,
		Good: `Files\.(readString|readAllLines|readAllBytes|lines)`,
	},
	{
		Name: "java-count-words", Lang: "java", Question: "count the words in a shorter way",
		Code: `import java.util.HashMap;
import java.util.Map;

public class Counter {
    static Map<String, Integer> count(String[] words) {
        Map<String, Integer> counts = new HashMap<>();
        for (String w : words) {
            if (counts.containsKey(w)) {‸
                counts.put(w, counts.get(w) + 1);
            } else {
                counts.put(w, 1);
            }
        }
        return counts;
    }
}
`,
		Good: `\.merge\(|getOrDefault|groupingBy|\.counting\(\)`,
	},
	{
		Name: "rust-read-lines", Lang: "rust", Question: "go through it line by line without loading it all",
		Code: `use std::fs;

fn count_errors(path: &str) -> usize {
    let text = fs::read_to_string(path).unwrap();‸
    text.lines().filter(|l| l.contains("ERROR")).count()
}
`,
		Good: `BufReader`,
	},
	{
		Name: "rust-word-count", Lang: "rust", Question: "count how often each word appears",
		Code: `use std::collections::HashMap;

fn tally(text: &str) -> HashMap<String, usize> {
    let mut counts = HashMap::new();
    for word in text.split_whitespace() {
        ‸
    }
    counts
}
`,
		Good: `entry\([^)]*\)\s*\.or_(insert|default)`,
	},
	{
		Name: "cs-ui-freeze", Lang: "csharp", Question: "the window freezes while it downloads",
		Code: `using System.Net.Http;
using System.Windows.Forms;

public partial class MainForm : Form
{
    private readonly HttpClient client = new HttpClient();

    private void downloadButton_Click(object sender, EventArgs e)
    {
        var html = client.GetStringAsync(urlBox.Text).Result;‸
        resultBox.Text = html;
    }
}
`,
		Good: `async\s+void|await\s`,
	},
}
